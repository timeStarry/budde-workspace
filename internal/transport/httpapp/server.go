package httpapp

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"

	"github.com/timeStarry/budde-workspace/internal/app/auth"
	"github.com/timeStarry/budde-workspace/internal/app/editor"
	"github.com/timeStarry/budde-workspace/internal/app/egress"
	"github.com/timeStarry/budde-workspace/internal/app/lifecycle"
	"github.com/timeStarry/budde-workspace/internal/app/mcp"
	"github.com/timeStarry/budde-workspace/internal/app/portability"
	secretapp "github.com/timeStarry/budde-workspace/internal/app/secret"
	syncsvc "github.com/timeStarry/budde-workspace/internal/app/sync"
	"github.com/timeStarry/budde-workspace/internal/app/workspace"
	"github.com/timeStarry/budde-workspace/internal/config"
	"github.com/timeStarry/budde-workspace/internal/infra/realtime"
	"github.com/timeStarry/budde-workspace/internal/infra/security"
)

// AuthService defines the single-owner authentication operations consumed by the Workspace HTTP transport.
type AuthService interface {
	KeyRing() *security.KeyRing
	Status(ctx context.Context) (bool, error)
	Setup(ctx context.Context, req auth.SetupRequest, userAgent, clientIP string) (auth.SessionInfo, error)
	Login(ctx context.Context, req auth.LoginRequest, userAgent, clientIP string) (auth.SessionInfo, error)
	LoginOwnerOIDC(ctx context.Context, sub, email, userAgent, clientIP string) (auth.SessionInfo, error)
	AuthenticateSession(ctx context.Context, rawToken string) (auth.SessionInfo, error)
	VerifyCSRF(sessionID, token string) bool
	Logout(ctx context.Context, sessionID, userID, userAgent, clientIP string) error
	GetActivityHeatmap(ctx context.Context, days int, tzOffsetMinutes int) (auth.ActivityHeatmapResponse, error)
}

// Dependencies bundles M1-M4 services injected into the Workspace HTTP server.
type Dependencies struct {
	Config         config.Config
	Logger         *slog.Logger
	Auth           AuthService
	Keys           *security.KeyRing
	OIDCHTTPClient *http.Client
	Spaces         *workspace.SpaceService
	Nodes          *workspace.NodeService
	Media          *editor.MediaService
	Artifacts      *editor.ArtifactService
	Canvas         *editor.CanvasService
	Lifecycle      *lifecycle.Service
	Shares         *egress.ShareService
	Publish        *egress.PublishService
	Secrets        *secretapp.Service
	Sync           *syncsvc.Service
	Exports        *portability.ExportService
	Imports        *portability.ImportService
	MCP            *mcp.Service
	MCPHandler     http.Handler
	Broker         *realtime.Broker
	WebDist        string
}

// Server serves the Workspace REST API, MCP endpoint, SSE stream, and optional built SPA static files.
type Server struct {
	cfg            config.Config
	cookieCfg      config.CookieSecurityConfig
	appOrigin      string
	trustedProxies []netip.Prefix
	logger         *slog.Logger
	auth           AuthService
	keys           *security.KeyRing
	oidc           *auth.OIDCRelyingParty
	spaces         *workspace.SpaceService
	nodes          *workspace.NodeService
	media          *editor.MediaService
	artifacts      *editor.ArtifactService
	canvas         *editor.CanvasService
	lifecycle      *lifecycle.Service
	shares         *egress.ShareService
	publish        *egress.PublishService
	secrets        *secretapp.Service
	sync           *syncsvc.Service
	exports        *portability.ExportService
	imports        *portability.ImportService
	mcp            *mcp.Service
	broker         *realtime.Broker
	webDist        string
}

// NewHandler builds a full M1 Workspace HTTP handler.
func NewHandler(deps Dependencies) http.Handler {
	logger := deps.Logger
	if logger == nil {
		logger = slog.Default()
	}
	var proxies []netip.Prefix
	for _, raw := range deps.Config.TrustedProxyCIDRs {
		if pfx, err := netip.ParsePrefix(raw); err == nil {
			proxies = append(proxies, pfx)
		}
	}
	keys := deps.Keys
	if keys == nil && deps.Auth != nil {
		keys = deps.Auth.KeyRing()
	}
	if keys == nil {
		keys, _ = security.LoadKeyRing(config.ProfileA, "", "")
	}
	var oidcRP *auth.OIDCRelyingParty
	if deps.Config.OIDCEnabled() {
		oidcRP = auth.NewOIDCRelyingParty(auth.OIDCConfig{
			IssuerURL:    deps.Config.OIDCIssuerURL,
			ClientID:     deps.Config.OIDCClientID,
			ClientSecret: deps.Config.OIDCClientSecret,
			RedirectURL:  deps.Config.EffectiveOIDCRedirectURL(),
			AllowedSub:   deps.Config.OIDCAllowedSub,
			AllowedEmail: deps.Config.OIDCAllowedEmail,
			HTTPClient:   deps.OIDCHTTPClient,
		})
	}
	s := &Server{
		cfg:            deps.Config,
		cookieCfg:      config.ResolveCookieSecurity(deps.Config.AppPublicOrigin),
		appOrigin:      strings.TrimRight(strings.TrimSpace(deps.Config.AppPublicOrigin), "/"),
		trustedProxies: proxies,
		logger:         logger,
		auth:           deps.Auth,
		keys:           keys,
		oidc:           oidcRP,
		spaces:         deps.Spaces,
		nodes:          deps.Nodes,
		media:          deps.Media,
		artifacts:      deps.Artifacts,
		canvas:         deps.Canvas,
		lifecycle:      deps.Lifecycle,
		shares:         deps.Shares,
		publish:        deps.Publish,
		secrets:        deps.Secrets,
		sync:           deps.Sync,
		exports:        deps.Exports,
		imports:        deps.Imports,
		mcp:            deps.MCP,
		broker:         deps.Broker,
		webDist:        strings.TrimSpace(deps.WebDist),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "status": "ok"})
	})

	// Auth
	mux.HandleFunc("GET /api/v1/auth/status", s.handleAuthStatus)
	mux.HandleFunc("POST /api/v1/auth/setup", s.handleAuthSetup)
	mux.HandleFunc("POST /api/v1/auth/login", s.handleAuthLogin)
	mux.HandleFunc("GET /api/v1/auth/oidc/start", s.handleAuthOIDCStart)
	mux.HandleFunc("GET /api/v1/auth/oidc/callback", s.handleAuthOIDCCallback)
	mux.HandleFunc("POST /api/v1/auth/logout", s.requireAuth(s.handleAuthLogout))
	mux.HandleFunc("GET /api/v1/auth/session", s.requireAuth(s.handleAuthSession))
	mux.HandleFunc("GET /api/v1/auth/activity-heatmap", s.requireAuth(s.handleAuthActivityHeatmap))

	// Spaces
	mux.HandleFunc("GET /api/v1/spaces", s.requireAuth(s.handleListSpaces))
	mux.HandleFunc("POST /api/v1/spaces", s.requireAuth(s.handleCreateSpace))
	mux.HandleFunc("PATCH /api/v1/spaces/{space_id}", s.requireAuth(s.handleUpdateSpace))
	mux.HandleFunc("PATCH /api/v1/spaces/{space_id}/egress-policy", s.requireAuth(s.handleUpdateEgressPolicy))
	mux.HandleFunc("POST /api/v1/spaces/{space_id}/archive", s.requireAuth(s.handleArchiveSpace))
	mux.HandleFunc("POST /api/v1/spaces/{space_id}/unarchive", s.requireAuth(s.handleUnarchiveSpace))
	mux.HandleFunc("GET /api/v1/spaces/{space_id}/delete-preflight", s.requireAuth(s.handleSpaceDeletePreflight))
	mux.HandleFunc("DELETE /api/v1/spaces/{space_id}", s.requireAuth(s.handleSoftDeleteSpace))
	mux.HandleFunc("POST /api/v1/spaces/{space_id}/restore", s.requireAuth(s.handleRestoreSpace))
	mux.HandleFunc("DELETE /api/v1/spaces/{space_id}/purge", s.requireAuth(s.handlePurgeSpace))

	// Recursive Tree & Nodes
	mux.HandleFunc("GET /api/v1/spaces/{space_id}/tree", s.requireAuth(s.handleGetTree))
	mux.HandleFunc("GET /api/v1/spaces/{space_id}/trash", s.requireAuth(s.handleListTrash))
	mux.HandleFunc("POST /api/v1/spaces/{space_id}/nodes", s.requireAuth(s.handleCreateNode))
	mux.HandleFunc("GET /api/v1/nodes/{node_id}", s.requireAuth(s.handleGetNode))
	mux.HandleFunc("PUT /api/v1/nodes/{node_id}", s.requireAuth(s.handleUpdateNode))
	mux.HandleFunc("PATCH /api/v1/nodes/{node_id}/metadata", s.requireAuth(s.handleUpdateNodeMetadata))
	mux.HandleFunc("DELETE /api/v1/nodes/{node_id}", s.requireAuth(s.handleDeleteNode))
	mux.HandleFunc("POST /api/v1/nodes/{node_id}/restore", s.requireAuth(s.handleRestoreNode))
	mux.HandleFunc("DELETE /api/v1/nodes/{node_id}/purge", s.requireAuth(s.handlePurgeNode))
	mux.HandleFunc("POST /api/v1/nodes/{node_id}/move/preflight", s.requireAuth(s.handleMovePreflight))
	mux.HandleFunc("POST /api/v1/nodes/{node_id}/move", s.requireAuth(s.handleMoveNode))

	// Sealed Notes (E2EE) — strictly Owner Cookie control plane
	mux.HandleFunc("POST /api/v1/nodes/{node_id}/seal", s.requireOwnerCookie(s.handleSealNode))
	mux.HandleFunc("PUT /api/v1/nodes/{node_id}/sealed-content", s.requireOwnerCookie(s.handleUpdateSealedNode))
	mux.HandleFunc("POST /api/v1/nodes/{node_id}/unseal", s.requireOwnerCookie(s.handleUnsealNode))

	// Space Secret Vault — strictly Owner Cookie control plane
	if s.secrets != nil {
		mux.HandleFunc("GET /api/v1/spaces/{space_id}/secrets", s.requireOwnerCookie(s.handleListSecrets))
		mux.HandleFunc("POST /api/v1/spaces/{space_id}/secrets", s.requireOwnerCookie(s.handleCreateSecret))
		mux.HandleFunc("POST /api/v1/spaces/{space_id}/secrets/by-slug/{slug}/reveal", s.requireOwnerCookie(s.handleRevealSecretBySlug))
		mux.HandleFunc("PATCH /api/v1/secrets/{secret_id}", s.requireOwnerCookie(s.handleUpdateSecret))
		mux.HandleFunc("DELETE /api/v1/secrets/{secret_id}", s.requireOwnerCookie(s.handleDeleteSecret))
		mux.HandleFunc("POST /api/v1/secrets/{secret_id}/reveal", s.requireOwnerCookie(s.handleRevealSecret))
	}

	// Revisions, Links & Search
	mux.HandleFunc("GET /api/v1/nodes/{node_id}/revisions", s.requireAuth(s.handleListRevisions))
	mux.HandleFunc("GET /api/v1/nodes/{node_id}/revisions/diff", s.requireAuth(s.handleDiffRevisions))
	mux.HandleFunc("GET /api/v1/nodes/{node_id}/revisions/{revision}", s.requireAuth(s.handleGetRevision))
	mux.HandleFunc("POST /api/v1/nodes/{node_id}/revert", s.requireAuth(s.handleRevertNode))
	mux.HandleFunc("GET /api/v1/nodes/{node_id}/links", s.requireAuth(s.handleGetNodeLinks))
	mux.HandleFunc("GET /api/v1/search", s.requireAuth(s.handleSearch))

	// Media CAS
	mux.HandleFunc("POST /api/v1/spaces/{space_id}/media/preflight", s.requireAuth(s.handleMediaPreflight))
	mux.HandleFunc("POST /api/v1/spaces/{space_id}/media", s.requireAuth(s.handleMediaUpload))
	mux.HandleFunc("GET /api/v1/spaces/{space_id}/media/by-hash/{sha256}", s.requireAuth(s.handleMediaGetByHash))
	mux.HandleFunc("GET /api/v1/spaces/{space_id}/media/{blob_id}", s.requireAuth(s.handleMediaGetByID))

	// HTML Artifacts
	mux.HandleFunc("POST /api/v1/spaces/{space_id}/artifacts", s.requireAuth(s.handleCreateArtifact))
	mux.HandleFunc("PUT /api/v1/nodes/{node_id}/artifact", s.requireAuth(s.handleUpdateArtifact))
	mux.HandleFunc("POST /api/v1/nodes/{node_id}/artifact-session", s.requireAuth(s.handleArtifactSession))
	mux.HandleFunc("GET /api/v1/nodes/{node_id}/artifact/files", s.requireAuth(s.handleListArtifactFiles))
	mux.HandleFunc("GET /api/v1/nodes/{node_id}/artifact/files/content", s.requireAuth(s.handleArtifactFileContent))
	mux.HandleFunc("GET /api/v1/nodes/{node_id}/artifact/download", s.requireAuth(s.handleDownloadArtifact))
	mux.HandleFunc("PATCH /api/v1/nodes/{node_id}/artifact/security", s.requireAuth(s.handleUpdateArtifactSecurity))

	// SSE Realtime
	mux.HandleFunc("GET /api/v1/events/stream", s.requireAuth(s.handleEventStream))

	// Canvas Whiteboard & Semantic Diagrams
	mux.HandleFunc("POST /api/v1/spaces/{space_id}/canvases", s.requireAuth(s.handleCreateCanvas))
	mux.HandleFunc("GET /api/v1/nodes/{node_id}/canvas", s.requireAuth(s.handleGetCanvas))
	mux.HandleFunc("PUT /api/v1/nodes/{node_id}/canvas", s.requireAuth(s.handleSaveCanvas))
	mux.HandleFunc("POST /api/v1/nodes/{node_id}/canvas/semantic", s.requireAuth(s.handleApplySemanticCanvas))

	// Unified Document Types (available regardless of Kanban workflow toggle)
	if s.lifecycle != nil {
		mux.HandleFunc("GET /api/v1/spaces/{space_id}/doc-types", s.requireAuth(s.handleListDocTypes))
		mux.HandleFunc("POST /api/v1/spaces/{space_id}/doc-types", s.requireOwnerCookie(s.handleCreateDocType))
		mux.HandleFunc("PATCH /api/v1/spaces/{space_id}/doc-types/{type_id}", s.requireOwnerCookie(s.handleUpdateDocType))
		mux.HandleFunc("DELETE /api/v1/spaces/{space_id}/doc-types/{type_id}", s.requireOwnerCookie(s.handleDeleteDocType))
	}

	// M2: Orthogonal Lifecycle (PRD-03) — control-plane config/batch routes require owner cookie
	if s.lifecycle != nil {
		mux.HandleFunc("GET /api/v1/spaces/{space_id}/lifecycle/config", s.requireAuth(s.handleGetLifecycleConfig))
		mux.HandleFunc("POST /api/v1/spaces/{space_id}/lifecycle/types", s.requireOwnerCookie(s.handleCreateItemType))
		mux.HandleFunc("PATCH /api/v1/spaces/{space_id}/lifecycle/types/{type_id}", s.requireOwnerCookie(s.handleUpdateItemType))
		mux.HandleFunc("GET /api/v1/spaces/{space_id}/lifecycle/types/{type_id}/usage", s.requireOwnerCookie(s.handleGetTypeUsage))
		mux.HandleFunc("DELETE /api/v1/spaces/{space_id}/lifecycle/types/{type_id}", s.requireOwnerCookie(s.handleDeleteItemType))
		mux.HandleFunc("POST /api/v1/spaces/{space_id}/lifecycle/types/{type_id}/stages", s.requireOwnerCookie(s.handleCreateStage))
		mux.HandleFunc("POST /api/v1/spaces/{space_id}/lifecycle/stages", s.requireOwnerCookie(s.handleCreateStage))
		mux.HandleFunc("PATCH /api/v1/spaces/{space_id}/lifecycle/stages/{stage_id}", s.requireOwnerCookie(s.handleUpdateStage))
		mux.HandleFunc("GET /api/v1/spaces/{space_id}/lifecycle/stages/{stage_id}/usage", s.requireOwnerCookie(s.handleGetStageUsage))
		mux.HandleFunc("DELETE /api/v1/spaces/{space_id}/lifecycle/stages/{stage_id}", s.requireOwnerCookie(s.handleDeleteStage))

		mux.HandleFunc("POST /api/v1/spaces/{space_id}/lifecycle/capture", s.requireAuth(s.handleLifecycleCapture))
		mux.HandleFunc("GET /api/v1/spaces/{space_id}/lifecycle/items", s.requireAuth(s.handleListLifecycleItems))
		mux.HandleFunc("POST /api/v1/spaces/{space_id}/lifecycle/batches/archive-done", s.requireOwnerCookie(s.handleBatchArchiveDone))
		mux.HandleFunc("POST /api/v1/spaces/{space_id}/lifecycle/batches/{batch_id}/undo", s.requireOwnerCookie(s.handleUndoBatch))
		mux.HandleFunc("POST /api/v1/spaces/{space_id}/lifecycle/batches/triage", s.requireOwnerCookie(s.handleBatchTriage))

		mux.HandleFunc("GET /api/v1/nodes/{node_id}/lifecycle", s.requireAuth(s.handleGetNodeLifecycle))
		mux.HandleFunc("POST /api/v1/nodes/{node_id}/lifecycle", s.requireAuth(s.handleEnrollNodeLifecycle))
		mux.HandleFunc("PATCH /api/v1/nodes/{node_id}/lifecycle", s.requireAuth(s.handleUpdateNodeLifecycle))
		mux.HandleFunc("DELETE /api/v1/nodes/{node_id}/lifecycle", s.requireAuth(s.handleDetachNodeLifecycle))
		mux.HandleFunc("POST /api/v1/nodes/{node_id}/lifecycle/review-checkin", s.requireAuth(s.handleReviewCheckin))
		mux.HandleFunc("POST /api/v1/nodes/{node_id}/lifecycle/restore", s.requireAuth(s.handleRestoreFromArchive))
		mux.HandleFunc("GET /api/v1/nodes/{node_id}/lifecycle/events", s.requireAuth(s.handleListNodeLifecycleEvents))
	}

	// M2: MCP Tokens, Audit, Agent Inbox, Proposals & Inline Comments (PRD-04)
	if s.mcp != nil {
		mux.HandleFunc("GET /api/v1/mcp/tokens", s.requireOwnerCookie(s.handleListMCPTokens))
		mux.HandleFunc("POST /api/v1/mcp/tokens", s.requireOwnerCookie(s.handleCreateMCPToken))
		mux.HandleFunc("POST /api/v1/mcp/tokens/{token_id}/rotate", s.requireOwnerCookie(s.handleRotateMCPToken))
		mux.HandleFunc("POST /api/v1/mcp/tokens/{token_id}/revoke", s.requireOwnerCookie(s.handleRevokeMCPToken))
		mux.HandleFunc("DELETE /api/v1/mcp/tokens/{token_id}", s.requireOwnerCookie(s.handleRevokeMCPToken))
		mux.HandleFunc("PATCH /api/v1/mcp/tokens/{token_id}/profile", s.requireOwnerCookie(s.handleUpdateMCPTokenProfile))
		mux.HandleFunc("POST /api/v1/mcp/tokens/{token_id}/avatar", s.requireOwnerCookie(s.handleUploadMCPTokenAvatar))
		mux.HandleFunc("DELETE /api/v1/mcp/tokens/{token_id}/avatar", s.requireOwnerCookie(s.handleDeleteMCPTokenAvatar))
		mux.HandleFunc("GET /api/v1/mcp/tokens/{token_id}/avatar", s.requireAuth(s.handleGetMCPTokenAvatar))
		mux.HandleFunc("GET /api/v1/mcp/audit-logs", s.requireOwnerCookie(s.handleListMCPAuditLogs))

		mux.HandleFunc("GET /api/v1/agent-inbox", s.requireAuth(s.handleListAgentInbox))
		mux.HandleFunc("POST /api/v1/agent-inbox/read-all", s.requireAuth(s.handleMarkAllActivitiesRead))
		mux.HandleFunc("POST /api/v1/agent-inbox/activities/{activity_id}/read", s.requireAuth(s.handleMarkActivityRead))
		mux.HandleFunc("POST /api/v1/agent-inbox/activities/{activity_id}/accept", s.requireAuth(s.handleAcceptActivity))

		mux.HandleFunc("GET /api/v1/agent-proposals/{proposal_id}", s.requireAuth(s.handleGetProposal))
		mux.HandleFunc("GET /api/v1/agent-proposals/{proposal_id}/preview", s.requireAuth(s.handlePreviewProposal))
		mux.HandleFunc("POST /api/v1/agent-proposals/{proposal_id}/approve", s.requireAuth(s.handleApproveProposal))
		mux.HandleFunc("POST /api/v1/agent-proposals/{proposal_id}/reject", s.requireAuth(s.handleRejectProposal))

		mux.HandleFunc("GET /api/v1/nodes/{node_id}/comments", s.requireAuth(s.handleListNodeComments))
		mux.HandleFunc("POST /api/v1/nodes/{node_id}/comments", s.requireAuth(s.handleCreateNodeComment))
		mux.HandleFunc("POST /api/v1/comments/{comment_id}/resolve", s.requireAuth(s.handleResolveComment))

		mux.HandleFunc("POST /api/v1/egress-approvals/{approval_id}/approve", s.requireOwnerCookie(s.handleApproveEgressApproval))
		mux.HandleFunc("POST /api/v1/egress-approvals/{approval_id}/reject", s.requireOwnerCookie(s.handleRejectEgressApproval))

		// Scoped MCP Bearer Agent Binary Artifact API (strictly App listener only, never Share/Sandbox)
		mux.HandleFunc("GET /api/v1/agent/auth/check", s.requireMCPBearer(s.handleAgentAuthCheck))
		mux.HandleFunc("HEAD /api/v1/agent/auth/check", s.requireMCPBearer(s.handleAgentAuthCheck))
		mux.HandleFunc("POST /api/v1/agent/spaces/{space_id}/artifacts", s.requireMCPBearer(s.handleAgentCreateArtifact))
		mux.HandleFunc("PUT /api/v1/agent/nodes/{node_id}/artifact", s.requireMCPBearer(s.handleAgentUpdateArtifact))
	}

	// M3: Controlled Egress (Shares & PublishTargets) — strictly owner-only control plane
	if s.shares != nil {
		mux.HandleFunc("GET /api/v1/shares", s.requireOwnerCookie(s.handleListShares))
		mux.HandleFunc("GET /api/v1/nodes/{node_id}/shares", s.requireOwnerCookie(s.handleListNodeShares))
		mux.HandleFunc("POST /api/v1/nodes/{node_id}/shares", s.requireOwnerCookie(s.handleCreateShare))
		mux.HandleFunc("PATCH /api/v1/shares/{share_id}", s.requireOwnerCookie(s.handleUpdateShare))
		mux.HandleFunc("POST /api/v1/shares/{share_id}/revoke", s.requireOwnerCookie(s.handleRevokeShare))
		mux.HandleFunc("POST /api/v1/shares/{share_id}/restore", s.requireOwnerCookie(s.handleRestoreShare))
	}
	if s.publish != nil {
		mux.HandleFunc("GET /api/v1/publish-targets", s.requireOwnerCookie(s.handleListPublishTargets))
		mux.HandleFunc("POST /api/v1/publish-targets", s.requireOwnerCookie(s.handleCreatePublishTarget))
		mux.HandleFunc("PATCH /api/v1/publish-targets/{target_id}", s.requireOwnerCookie(s.handleUpdatePublishTarget))
		mux.HandleFunc("DELETE /api/v1/publish-targets/{target_id}", s.requireOwnerCookie(s.handleDeletePublishTarget))
		mux.HandleFunc("POST /api/v1/publish-targets/{target_id}/ping", s.requireOwnerCookie(s.handlePingPublishTarget))
		mux.HandleFunc("GET /api/v1/nodes/{node_id}/publications", s.requireOwnerCookie(s.handleListNodePublications))
		mux.HandleFunc("POST /api/v1/nodes/{node_id}/publications", s.requireOwnerCookie(s.handleTriggerPublish))
		mux.HandleFunc("POST /api/v1/publications/{publication_id}/cancel", s.requireOwnerCookie(s.handleCancelPublish))
		mux.HandleFunc("GET /api/v1/publications/{publication_id}/logs", s.requireOwnerCookie(s.handleListPublishLogs))
	}

	// M4: Storage/Sync SPI & Portable Bundle Import/Export (strictly owner-only)
	if s.sync != nil {
		mux.HandleFunc("GET /api/v1/sync/health", s.requireOwnerCookie(s.handleSyncHealth))
		mux.HandleFunc("GET /api/v1/sync/endpoints", s.requireOwnerCookie(s.handleListStorageEndpoints))
		mux.HandleFunc("POST /api/v1/sync/endpoints", s.requireOwnerCookie(s.handleCreateStorageEndpoint))
		mux.HandleFunc("PATCH /api/v1/sync/endpoints/{endpoint_id}", s.requireOwnerCookie(s.handleUpdateStorageEndpoint))
		mux.HandleFunc("DELETE /api/v1/sync/endpoints/{endpoint_id}", s.requireOwnerCookie(s.handleDeleteStorageEndpoint))
		mux.HandleFunc("POST /api/v1/sync/endpoints/{endpoint_id}/test", s.requireOwnerCookie(s.handleTestStorageEndpoint))
		mux.HandleFunc("GET /api/v1/sync/targets", s.requireOwnerCookie(s.handleListSyncTargets))
		mux.HandleFunc("POST /api/v1/sync/targets", s.requireOwnerCookie(s.handleCreateSyncTarget))
		mux.HandleFunc("PATCH /api/v1/sync/targets/{target_id}", s.requireOwnerCookie(s.handleUpdateSyncTarget))
		mux.HandleFunc("DELETE /api/v1/sync/targets/{target_id}", s.requireOwnerCookie(s.handleDeleteSyncTarget))
		mux.HandleFunc("POST /api/v1/sync/targets/{target_id}/test", s.requireOwnerCookie(s.handleTestSyncTarget))
		mux.HandleFunc("POST /api/v1/sync/targets/{target_id}/run", s.requireOwnerCookie(s.handleRunSyncTarget))
		mux.HandleFunc("POST /api/v1/sync/targets/{target_id}/pause", s.requireOwnerCookie(s.handlePauseSyncTarget))
		mux.HandleFunc("POST /api/v1/sync/targets/{target_id}/resume", s.requireOwnerCookie(s.handleResumeSyncTarget))
		mux.HandleFunc("GET /api/v1/sync/targets/{target_id}/runs", s.requireOwnerCookie(s.handleListSyncRuns))
		mux.HandleFunc("GET /api/v1/sync/targets/{target_id}/errors", s.requireOwnerCookie(s.handleListSyncErrors))
	}
	if s.exports != nil {
		mux.HandleFunc("GET /api/v1/export/jobs", s.requireOwnerCookie(s.handleListExportJobs))
		mux.HandleFunc("POST /api/v1/export/jobs", s.requireOwnerCookie(s.handleCreateExportJob))
		mux.HandleFunc("GET /api/v1/export/jobs/{job_id}", s.requireOwnerCookie(s.handleGetExportJob))
		mux.HandleFunc("GET /api/v1/export/jobs/{job_id}/download", s.requireOwnerCookie(s.handleDownloadExportJob))
	}
	if s.imports != nil {
		mux.HandleFunc("POST /api/v1/import/dry-run", s.requireOwnerCookie(s.handleImportDryRun))
		mux.HandleFunc("POST /api/v1/import/commit", s.requireOwnerCookie(s.handleImportCommit))
		mux.HandleFunc("GET /api/v1/import/batches", s.requireOwnerCookie(s.handleListImportBatches))
		mux.HandleFunc("POST /api/v1/import/batches/{batch_id}/rollback/preflight", s.requireOwnerCookie(s.handleImportRollbackPreflight))
		mux.HandleFunc("POST /api/v1/import/batches/{batch_id}/rollback", s.requireOwnerCookie(s.handleImportRollback))
	}

	// Streamable HTTP MCP Endpoint & OAuth 2.1 Discovery/Registration/Authorization (EXCLUSIVELY on Workspace listener)
	if s.mcp != nil {
		mux.HandleFunc("GET /.well-known/oauth-protected-resource", s.handleOAuthProtectedResource)
		mux.HandleFunc("OPTIONS /.well-known/oauth-protected-resource", s.handleOAuthProtectedResource)
		mux.HandleFunc("GET /.well-known/oauth-protected-resource/mcp", s.handleOAuthProtectedResource)
		mux.HandleFunc("OPTIONS /.well-known/oauth-protected-resource/mcp", s.handleOAuthProtectedResource)
		mux.HandleFunc("GET /.well-known/oauth-authorization-server", s.handleOAuthAuthServerMetadata)
		mux.HandleFunc("OPTIONS /.well-known/oauth-authorization-server", s.handleOAuthAuthServerMetadata)
		mux.HandleFunc("POST /oauth/register", s.handleOAuthRegister)
		mux.HandleFunc("OPTIONS /oauth/register", s.handleOAuthRegister)
		mux.HandleFunc("GET /oauth/authorize", s.handleOAuthAuthorizeRedirect)
		mux.HandleFunc("POST /oauth/token", s.handleOAuthToken)
		mux.HandleFunc("OPTIONS /oauth/token", s.handleOAuthToken)
		mux.HandleFunc("GET /api/v1/oauth/consent-context", s.requireOwnerCookie(s.handleOAuthConsentContext))
		mux.HandleFunc("POST /api/v1/oauth/authorize/decision", s.requireOwnerCookie(s.handleOAuthAuthorizeDecision))
	}
	if deps.MCPHandler != nil {
		mux.Handle("/mcp", deps.MCPHandler)
	}

	if s.webDist != "" {
		mux.Handle("/", s.spaHandler())
	}

	return s.requestIDMiddleware(
		s.trustedProxyMiddleware(
			s.securityHeadersMiddleware(
				s.recoveryMiddleware(
					s.bodyLimitMiddleware(mux),
				),
			),
		),
	)
}

func (s *Server) spaHandler() http.Handler {
	absRoot, _ := filepath.Abs(s.webDist)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeErrorCode(w, r, "ERR_NOT_FOUND", "endpoint not found")
			return
		}
		if strings.ContainsRune(r.URL.Path, 0) || strings.ContainsRune(r.URL.Path, '\\') {
			http.NotFound(w, r)
			return
		}
		clean := strings.TrimPrefix(filepath.Clean(filepath.FromSlash(r.URL.Path)), string(filepath.Separator))
		candidate := filepath.Join(absRoot, clean)
		if rel, err := filepath.Rel(absRoot, candidate); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			http.NotFound(w, r)
			return
		}
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			if strings.HasPrefix(r.URL.Path, "/assets/") || strings.HasPrefix(r.URL.Path, "/excalidraw-assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			} else if r.URL.Path == "/theme-init.js" {
				w.Header().Set("Cache-Control", "public, max-age=3600")
			}
			http.ServeFile(w, r, candidate)
			return
		}
		// Never serve index.html for missing static asset/font paths.
		if strings.HasPrefix(r.URL.Path, "/assets/") || strings.HasPrefix(r.URL.Path, "/excalidraw-assets/") {
			http.NotFound(w, r)
			return
		}
		indexPath := filepath.Join(absRoot, "index.html")
		if _, err := os.Stat(indexPath); err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFile(w, r, indexPath)
	})
}
