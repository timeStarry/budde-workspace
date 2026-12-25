package httpapp

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"

	"github.com/timeStarry/budde-workspace/internal/app/auth"
	"github.com/timeStarry/budde-workspace/internal/app/editor"
	"github.com/timeStarry/budde-workspace/internal/app/workspace"
	"github.com/timeStarry/budde-workspace/internal/config"
	"github.com/timeStarry/budde-workspace/internal/infra/realtime"
)

// Dependencies bundles M1 services injected into the Workspace HTTP server.
type Dependencies struct {
	Config    config.Config
	Logger    *slog.Logger
	Auth      *auth.Service
	Spaces    *workspace.SpaceService
	Nodes     *workspace.NodeService
	Media     *editor.MediaService
	Artifacts *editor.ArtifactService
	Broker    *realtime.Broker
	WebDist   string
}

// Server serves the M1 Workspace REST API, SSE stream, and optional built SPA static files.
type Server struct {
	cfg            config.Config
	cookieCfg      config.CookieSecurityConfig
	appOrigin      string
	trustedProxies []netip.Prefix
	logger         *slog.Logger
	auth           *auth.Service
	spaces         *workspace.SpaceService
	nodes          *workspace.NodeService
	media          *editor.MediaService
	artifacts      *editor.ArtifactService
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
	s := &Server{
		cfg:            deps.Config,
		cookieCfg:      config.ResolveCookieSecurity(deps.Config.AppPublicOrigin),
		appOrigin:      strings.TrimRight(strings.TrimSpace(deps.Config.AppPublicOrigin), "/"),
		trustedProxies: proxies,
		logger:         logger,
		auth:           deps.Auth,
		spaces:         deps.Spaces,
		nodes:          deps.Nodes,
		media:          deps.Media,
		artifacts:      deps.Artifacts,
		broker:         deps.Broker,
		webDist:        strings.TrimSpace(deps.WebDist),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})

	// Auth
	mux.HandleFunc("GET /api/v1/auth/status", s.handleAuthStatus)
	mux.HandleFunc("POST /api/v1/auth/setup", s.handleAuthSetup)
	mux.HandleFunc("POST /api/v1/auth/login", s.handleAuthLogin)
	mux.HandleFunc("POST /api/v1/auth/logout", s.requireAuth(s.handleAuthLogout))
	mux.HandleFunc("GET /api/v1/auth/session", s.requireAuth(s.handleAuthSession))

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

	if s.webDist != "" {
		mux.Handle("/", s.spaHandler())
	}

	return s.requestIDMiddleware(
		s.trustedProxyMiddleware(
			s.recoveryMiddleware(
				s.bodyLimitMiddleware(mux),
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
		clean := strings.TrimPrefix(filepath.Clean(filepath.FromSlash(r.URL.Path)), string(filepath.Separator))
		candidate := filepath.Join(absRoot, clean)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			http.ServeFile(w, r, candidate)
			return
		}
		indexPath := filepath.Join(absRoot, "index.html")
		if _, err := os.Stat(indexPath); err != nil {
			http.NotFound(w, r)
			return
		}
		http.ServeFile(w, r, indexPath)
	})
}
