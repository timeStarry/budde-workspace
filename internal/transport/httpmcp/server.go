package httpmcp

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/timeStarry/budde-workspace/internal/app/mcp"
	"github.com/timeStarry/budde-workspace/internal/domain/errs"
	"github.com/timeStarry/budde-workspace/internal/infra/metrics"
)

const ProtocolVersion = "2025-03-26"

// Handler implements the Streamable HTTP MCP transport at /mcp (POST/GET/DELETE).
// It MUST be mounted exclusively on the Workspace listener (:8080), never on httpsandbox (:8082).
type Handler struct {
	svc            *mcp.Service
	allowedOrigin  string
	allowedHosts   map[string]bool
	trustedProxies []netip.Prefix
	metrics        *metrics.Registry

	sseMu   sync.Mutex
	sseSubs map[string]map[chan string]struct{} // token_id -> active SSE channels
}

// SetTrustedProxies configures trusted reverse-proxy CIDRs for X-Forwarded-For client IP extraction.
func (h *Handler) SetTrustedProxies(cidrs []string) {
	var parsed []netip.Prefix
	for _, raw := range cidrs {
		if pfx, err := netip.ParsePrefix(strings.TrimSpace(raw)); err == nil {
			parsed = append(parsed, pfx)
		}
	}
	h.trustedProxies = parsed
}

// SetMetrics attaches the Prometheus metrics registry for MCP tools/call instrumentation.
func (h *Handler) SetMetrics(reg *metrics.Registry) {
	h.metrics = reg
}

// NewHandler builds an httpmcp.Handler and registers its synchronous token-revocation disconnect hook.
func NewHandler(svc *mcp.Service, appPublicOrigin string, extraAllowedHosts ...string) *Handler {
	allowedOrigin := strings.TrimRight(strings.TrimSpace(appPublicOrigin), "/")
	hosts := map[string]bool{
		"127.0.0.1": true,
		"localhost": true,
		"::1":       true,
	}
	if u, err := url.Parse(allowedOrigin); err == nil && u.Hostname() != "" {
		hosts[strings.ToLower(u.Hostname())] = true
		hosts[strings.ToLower(u.Host)] = true
	}
	for _, h := range extraAllowedHosts {
		lh := strings.ToLower(strings.TrimSpace(h))
		if lh != "" {
			hosts[lh] = true
		}
	}
	h := &Handler{
		svc:           svc,
		allowedOrigin: allowedOrigin,
		allowedHosts:  hosts,
		sseSubs:       make(map[string]map[chan string]struct{}),
	}
	if svc != nil {
		svc.RegisterRevokeCallback(h.CloseTokenSessions)
	}
	return h
}

// CloseTokenSessions immediately terminates all live SSE streams bound to tokenID (<= 100ms).
func (h *Handler) CloseTokenSessions(tokenID string) {
	h.sseMu.Lock()
	subs := h.sseSubs[tokenID]
	delete(h.sseSubs, tokenID)
	h.sseMu.Unlock()
	for ch := range subs {
		close(ch)
	}
}

// ServeHTTP routes OPTIONS/POST/GET/DELETE /mcp after strict Host, Origin, and Bearer validation.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Accept, Mcp-Session-Id, MCP-Protocol-Version")
		w.Header().Set("Access-Control-Expose-Headers", "WWW-Authenticate, Mcp-Session-Id")
		w.WriteHeader(http.StatusNoContent)
		return
	}

	if !h.checkHost(r.Host) {
		writeJSONRPCError(w, http.StatusForbidden, nil, -32003, "untrusted Host header", map[string]any{"code": "ERR_FORBIDDEN"})
		return
	}
	if !h.checkOrigin(r.Header.Get("Origin")) {
		writeJSONRPCError(w, http.StatusForbidden, nil, -32003, "untrusted Origin header", map[string]any{"code": "ERR_FORBIDDEN"})
		return
	}

	setWWWAuth := func() {
		if h.allowedOrigin != "" {
			w.Header().Set("WWW-Authenticate", fmt.Sprintf(`Bearer realm="budde-workspace", resource_metadata="%s/.well-known/oauth-protected-resource"`, h.allowedOrigin))
		} else {
			w.Header().Set("WWW-Authenticate", `Bearer realm="budde-workspace"`)
		}
	}

	// Reject tokens in query string to prevent access-log leaks.
	q := r.URL.Query()
	if q.Has("token") || q.Has("access_token") {
		setWWWAuth()
		writeJSONRPCError(w, http.StatusUnauthorized, nil, -32001, "tokens in query parameters are forbidden", map[string]any{"code": string(errs.ErrUnauthorized)})
		return
	}

	rawBearer := extractBearer(r.Header.Get("Authorization"))
	if rawBearer == "" {
		setWWWAuth()
		writeJSONRPCError(w, http.StatusUnauthorized, nil, -32001, "missing Bearer token", map[string]any{"code": string(errs.ErrUnauthorized)})
		return
	}
	clientIP := h.resolveClientIP(r)
	principal, err := h.svc.AuthenticateBearer(r.Context(), rawBearer, clientIP)
	if err != nil {
		status := http.StatusUnauthorized
		code := string(errs.ErrUnauthorized)
		if ae, ok := errs.AsAppError(err); ok {
			status = ae.Code.HTTPStatus()
			code = string(ae.Code)
		}
		if status == http.StatusUnauthorized {
			setWWWAuth()
		}
		writeJSONRPCError(w, status, nil, -32001, err.Error(), map[string]any{"code": code})
		return
	}

	switch r.Method {
	case http.MethodPost:
		h.handlePost(w, r, principal, clientIP)
	case http.MethodGet:
		h.handleGetSSE(w, r, principal)
	case http.MethodDelete:
		h.handleDelete(w, r, principal)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

func (h *Handler) handlePost(w http.ResponseWriter, r *http.Request, p mcp.TokenPrincipal, clientIP string) {
	r.Body = http.MaxBytesReader(w, r.Body, 20*1024*1024)
	var req rpcRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONRPCError(w, http.StatusBadRequest, nil, -32700, "invalid JSON-RPC payload", nil)
		return
	}
	if req.JSONRPC != "2.0" || req.Method == "" {
		writeJSONRPCError(w, http.StatusBadRequest, req.ID, -32600, "invalid JSON-RPC 2.0 request", nil)
		return
	}

	sessionID := strings.TrimSpace(r.Header.Get("Mcp-Session-Id"))

	switch req.Method {
	case "initialize":
		var params struct {
			ProtocolVersion string          `json:"protocolVersion"`
			ClientInfo      json.RawMessage `json:"clientInfo"`
		}
		_ = json.Unmarshal(req.Params, &params)
		sid, err := h.svc.CreateSession(r.Context(), p.ID, params.ProtocolVersion, params.ClientInfo)
		if err != nil {
			writeJSONRPCError(w, http.StatusInternalServerError, req.ID, -32603, "failed to create MCP session", nil)
			return
		}
		w.Header().Set("Mcp-Session-Id", sid)
		writeJSONRPCResult(w, http.StatusOK, req.ID, map[string]any{
			"protocolVersion": ProtocolVersion,
			"capabilities": map[string]any{
				"tools": map[string]any{"listChanged": false},
			},
			"serverInfo": map[string]any{
				"name":    "budde-workspace",
				"version": "0.2.0",
			},
		})
		return

	case "notifications/initialized":
		if sessionID != "" {
			if err := h.svc.ValidateSession(r.Context(), sessionID, p.ID); err != nil {
				writeJSONRPCError(w, http.StatusUnauthorized, req.ID, -32001, err.Error(), nil)
				return
			}
		}
		w.WriteHeader(http.StatusAccepted)
		return

	case "ping":
		if sessionID != "" {
			if err := h.svc.ValidateSession(r.Context(), sessionID, p.ID); err != nil {
				writeJSONRPCError(w, http.StatusUnauthorized, req.ID, -32001, err.Error(), nil)
				return
			}
		}
		writeJSONRPCResult(w, http.StatusOK, req.ID, map[string]any{})
		return

	case "tools/list":
		if sessionID != "" {
			if err := h.svc.ValidateSession(r.Context(), sessionID, p.ID); err != nil {
				writeJSONRPCError(w, http.StatusUnauthorized, req.ID, -32001, err.Error(), nil)
				return
			}
		}
		writeJSONRPCResult(w, http.StatusOK, req.ID, map[string]any{
			"tools": toolCatalog(),
		})
		return

	case "tools/call":
		if sessionID != "" {
			if err := h.svc.ValidateSession(r.Context(), sessionID, p.ID); err != nil {
				writeJSONRPCError(w, http.StatusUnauthorized, req.ID, -32001, err.Error(), nil)
				return
			}
		}
		var params struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil || params.Name == "" {
			writeJSONRPCError(w, http.StatusBadRequest, req.ID, -32602, "tools/call requires name and arguments", nil)
			return
		}
		callStart := time.Now()
		res, err := h.svc.CallTool(r.Context(), p, sessionID, params.Name, params.Arguments, clientIP)
		h.metrics.ObserveMCPToolCall(params.Name, err == nil, time.Since(callStart))
		if err != nil {
			errObj := map[string]any{"code": "ERR_INTERNAL", "message": err.Error()}
			if ae, ok := errs.AsAppError(err); ok {
				errObj["code"] = string(ae.Code)
				errObj["message"] = ae.Message
				if len(ae.Details) > 0 {
					errObj["details"] = ae.Details
				}
			}
			errBytes, _ := json.Marshal(errObj)
			writeJSONRPCResult(w, http.StatusOK, req.ID, map[string]any{
				"isError":           true,
				"content":           []map[string]any{{"type": "text", "text": string(errBytes)}},
				"structuredContent": map[string]any{"error": errObj},
			})
			return
		}
		raw, _ := json.Marshal(res)
		writeJSONRPCResult(w, http.StatusOK, req.ID, map[string]any{
			"isError":           false,
			"content":           []map[string]any{{"type": "text", "text": string(raw)}},
			"structuredContent": res,
		})
		return

	default:
		writeJSONRPCError(w, http.StatusOK, req.ID, -32601, "method not found: "+req.Method, nil)
	}
}

func (h *Handler) handleGetSSE(w http.ResponseWriter, r *http.Request, p mcp.TokenPrincipal) {
	sessionID := strings.TrimSpace(r.Header.Get("Mcp-Session-Id"))
	if sessionID != "" {
		if err := h.svc.ValidateSession(r.Context(), sessionID, p.ID); err != nil {
			writeJSONRPCError(w, http.StatusUnauthorized, nil, -32001, err.Error(), nil)
			return
		}
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}

	ch := make(chan string, 16)
	h.sseMu.Lock()
	if h.sseSubs[p.ID] == nil {
		h.sseSubs[p.ID] = make(map[chan string]struct{})
	}
	h.sseSubs[p.ID][ch] = struct{}{}
	h.sseMu.Unlock()

	defer func() {
		h.sseMu.Lock()
		if subs := h.sseSubs[p.ID]; subs != nil {
			delete(subs, ch)
			if len(subs) == 0 {
				delete(h.sseSubs, p.ID)
			}
		}
		h.sseMu.Unlock()
	}()

	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	_, _ = fmt.Fprintf(w, ": connected\n\n")
	flusher.Flush()

	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case msg, open := <-ch:
			if !open {
				// Token was revoked synchronously; terminate stream cleanly.
				_, _ = fmt.Fprintf(w, "event: revoked\ndata: {\"error\":\"ERR_TOKEN_REVOKED\"}\n\n")
				flusher.Flush()
				return
			}
			_, _ = fmt.Fprintf(w, "data: %s\n\n", msg)
			flusher.Flush()
		case <-ticker.C:
			_, _ = fmt.Fprintf(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}

func (h *Handler) handleDelete(w http.ResponseWriter, r *http.Request, p mcp.TokenPrincipal) {
	sessionID := strings.TrimSpace(r.Header.Get("Mcp-Session-Id"))
	if sessionID != "" {
		h.svc.DeleteSession(r.Context(), sessionID, p.ID)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) checkHost(host string) bool {
	lh := strings.ToLower(strings.TrimSpace(host))
	if lh == "" {
		return false
	}
	if h.allowedHosts[lh] {
		return true
	}
	hostname := lh
	if parsed, _, err := net.SplitHostPort(lh); err == nil {
		hostname = strings.Trim(parsed, "[]")
	}
	return h.allowedHosts[hostname]
}

func (h *Handler) checkOrigin(origin string) bool {
	trimmed := strings.TrimRight(strings.TrimSpace(origin), "/")
	if trimmed == "" {
		// Non-browser MCP CLI/desktop clients do not send Origin headers.
		return true
	}
	if h.allowedOrigin != "" && strings.EqualFold(trimmed, h.allowedOrigin) {
		return true
	}
	return false
}

func extractBearer(authz string) string {
	trimmed := strings.TrimSpace(authz)
	if len(trimmed) < 8 || !strings.EqualFold(trimmed[:7], "bearer ") {
		return ""
	}
	return strings.TrimSpace(trimmed[7:])
}

func (h *Handler) resolveClientIP(r *http.Request) string {
	remote := remoteIP(r.RemoteAddr)
	peerIP, err := netip.ParseAddr(strings.Trim(remote, "[]"))
	if err != nil {
		return remote
	}
	unmappedPeer := peerIP.Unmap()
	if !h.isTrustedProxy(unmappedPeer) {
		return unmappedPeer.String()
	}
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		for i := len(parts) - 1; i >= 0; i-- {
			cand := strings.TrimSpace(parts[i])
			if ip, parseErr := netip.ParseAddr(cand); parseErr == nil {
				u := ip.Unmap()
				if !h.isTrustedProxy(u) {
					return u.String()
				}
			}
		}
	}
	return unmappedPeer.String()
}

func (h *Handler) isTrustedProxy(addr netip.Addr) bool {
	for _, pfx := range h.trustedProxies {
		if pfx.Contains(addr) {
			return true
		}
	}
	return false
}

func remoteIP(addr string) string {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}
	return host
}

func writeJSONRPCResult(w http.ResponseWriter, status int, id json.RawMessage, result any) {
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"result":  result,
	})
}

func writeJSONRPCError(w http.ResponseWriter, status int, id json.RawMessage, code int, message string, data any) {
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	errObj := map[string]any{"code": code, "message": message}
	if data != nil {
		errObj["data"] = data
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"error":   errObj,
	})
}

func objSchema(props map[string]any, required ...string) map[string]any {
	s := map[string]any{
		"type":       "object",
		"properties": props,
	}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func strProp(desc string) map[string]any  { return map[string]any{"type": "string", "description": desc} }
func intProp(desc string) map[string]any  { return map[string]any{"type": "integer", "description": desc} }
func boolProp(desc string) map[string]any { return map[string]any{"type": "boolean", "description": desc} }

func toolCatalog() []map[string]any {
	return []map[string]any{
		{"name": "list_spaces", "description": "List authorized Spaces with capabilities and egress policy.", "inputSchema": objSchema(map[string]any{"include_archived": boolProp("Include archived spaces")})},
		{"name": "list_tree", "description": "List recursive node tree inside an authorized Space.", "inputSchema": objSchema(map[string]any{"space_id": strProp("Space ULID"), "root_node_id": strProp("Optional subtree root"), "max_depth": intProp("Optional depth limit"), "limit": intProp("Max items (default 100)")}, "space_id")},
		{"name": "search_nodes", "description": "Full-text CJK+Latin search across authorized Spaces.", "inputSchema": objSchema(map[string]any{"query": strProp("Search query"), "space_id": strProp("Optional space filter"), "limit": intProp("Max results")}, "query")},
		{"name": "get_node", "description": "Read a node with AST outline, optional markdown body, lifecycle state, and redacted backlinks.", "inputSchema": objSchema(map[string]any{"node_id": strProp("Node ULID"), "format": strProp("full | outline_only | metadata_only"), "include_backlinks": boolProp("Include inbound backlinks")}, "node_id")},
		{"name": "get_revisions", "description": "List immutable revisions and optional unified diff for a node.", "inputSchema": objSchema(map[string]any{"node_id": strProp("Node ULID"), "from_revision": intProp("Optional diff start rev"), "to_revision": intProp("Optional diff end rev")}, "node_id")},
		{"name": "get_lifecycle_config", "description": "Read Space lifecycle ItemTypes and Stages.", "inputSchema": objSchema(map[string]any{"space_id": strProp("Space ULID")}, "space_id")},
		{"name": "list_lifecycle_items", "description": "Query Pool, Active, Board, or Archive lifecycle items.", "inputSchema": objSchema(map[string]any{"space_id": strProp("Space ULID"), "view": strProp("pool | active | board | archive"), "status": strProp("Optional sub-filter"), "item_type_id": strProp("Optional ItemType filter"), "stage_id": strProp("Optional Stage filter"), "needs_review": boolProp("Only needs_review"), "is_pinned": boolProp("Only pinned"), "limit": intProp("Max items")}, "space_id")},
		{"name": "get_node_egress_status", "description": "Read node egress policy and share/publication status.", "inputSchema": objSchema(map[string]any{"node_id": strProp("Node ULID")}, "node_id")},
		{"name": "list_shares", "description": "List and search public share links across authorized Spaces.", "inputSchema": objSchema(map[string]any{"space_id": strProp("Optional Space ULID filter"), "status": strProp("Optional status filter: active | suspended_by_policy | revoked"), "query": strProp("Optional case-insensitive match against title, slug, short_code, or node_id"), "limit": intProp("Max items (default 50, max 100)")})},
		{"name": "create_node", "description": "Create a Markdown node in an authorized Space.", "inputSchema": objSchema(map[string]any{"space_id": strProp("Space ULID"), "parent_id": strProp("Optional parent node"), "title": strProp("Title"), "content_markdown": strProp("Markdown content"), "tags": map[string]any{"type": "array", "items": map[string]any{"type": "string"}}, "summary": strProp("Change summary"), "idempotency_key": strProp("Optional 24h idempotency key")}, "space_id", "title")},
		{"name": "patch_node", "description": "Atomically patch Markdown sections/lines with OCC and optional proposal mode.", "inputSchema": objSchema(map[string]any{"node_id": strProp("Node ULID"), "expected_revision": intProp("OCC revision"), "operations": map[string]any{"type": "array", "items": map[string]any{"type": "object"}}, "submit_as_proposal": boolProp("Force proposal mode"), "summary": strProp("Change summary"), "idempotency_key": strProp("Optional 24h idempotency key")}, "node_id", "expected_revision", "operations")},
		{"name": "periodic_append", "description": "Race-free idempotent append into a periodic or target Markdown node (zero HTML comments).", "inputSchema": objSchema(map[string]any{"node_id": strProp("Optional target node"), "space_id": strProp("Space ULID when using period_key"), "parent_id": strProp("Optional parent node"), "period_key": strProp("Period key e.g. 2026-12-25"), "title_template": strProp("Title when auto-creating"), "create_if_missing": boolProp("Auto-create missing period node"), "target_heading": strProp("Section heading to append under"), "create_heading_if_missing": boolProp("Create heading if absent"), "entry_heading": strProp("Optional entry sub-heading"), "entry_markdown": strProp("Markdown to append"), "dedupe_key": strProp("Optional idempotent entry dedupe key"), "expected_revision": intProp("Optional OCC revision"), "summary": strProp("Change summary"), "idempotency_key": strProp("Optional 24h idempotency key")}, "entry_markdown")},
		{"name": "publish_html_artifact", "description": "Create or update an offline-strict HTML artifact bundle.", "inputSchema": objSchema(map[string]any{"space_id": strProp("Space ULID"), "node_id": strProp("Optional existing artifact node"), "expected_revision": intProp("Required when updating"), "parent_id": strProp("Optional parent node"), "title": strProp("Artifact title"), "entry_path": strProp("Entry HTML path (default index.html)"), "csp_profile": strProp("strict_offline | strict_offline_no_eval"), "files": map[string]any{"type": "array", "items": map[string]any{"type": "object"}}, "summary": strProp("Change summary"), "idempotency_key": strProp("Optional 24h idempotency key")}, "space_id", "files")},
		{"name": "capture_idea", "description": "Capture a new node or enroll an existing node into Space lifecycle.", "inputSchema": objSchema(map[string]any{"space_id": strProp("Space ULID"), "existing_node_id": strProp("Optional existing node to enroll"), "parent_id": strProp("Optional parent node"), "title": strProp("Title"), "content_markdown": strProp("Body markdown"), "entry_presentation": strProp("card | expanded"), "initial_status": strProp("pool | active"), "item_type_id": strProp("ItemType ULID"), "stage_id": strProp("Stage ULID"), "is_pinned": boolProp("Pin item"), "review_mode": strProp("inherit | custom | disabled"), "review_days_override": intProp("Custom review interval"), "summary": strProp("Summary"), "idempotency_key": strProp("Optional 24h idempotency key")})},
		{"name": "update_lifecycle", "description": "Transition or update an enrolled node's lifecycle under OCC.", "inputSchema": objSchema(map[string]any{"node_id": strProp("Node ULID"), "expected_lifecycle_version": intProp("OCC lifecycle version"), "expected_lifecycle_revision": intProp("Alias for expected_lifecycle_version"), "status": strProp("pool | active | paused | done | archived"), "item_type_id": strProp("ItemType ULID"), "stage_id": strProp("Stage ULID"), "entry_presentation": strProp("card | expanded"), "restore_from_archive": boolProp("Restore archived node"), "is_pinned": boolProp("Pin toggle"), "review_mode": strProp("inherit | custom | disabled"), "review_days_override": intProp("Custom interval"), "detach": boolProp("Detach lifecycle back to pure L0"), "summary": strProp("Reason/summary"), "idempotency_key": strProp("Optional 24h idempotency key")}, "node_id")},
		{"name": "checkin_lifecycle_review", "description": "Reset last_reviewed_at and clear needs_review under OCC.", "inputSchema": objSchema(map[string]any{"node_id": strProp("Node ULID"), "expected_lifecycle_version": intProp("OCC lifecycle version"), "expected_lifecycle_revision": intProp("Alias for expected_lifecycle_version"), "note": strProp("Review note"), "idempotency_key": strProp("Optional 24h idempotency key")}, "node_id")},
		{"name": "create_share_link", "description": "Request or create a single-node live public share link subject to Space egress policy.", "inputSchema": objSchema(map[string]any{"node_id": strProp("Node ULID"), "custom_slug": strProp("Optional custom slug"), "password": strProp("Optional share password"), "ttl_hours": intProp("Optional TTL in hours"), "show_toc": boolProp("Show table of contents"), "allow_raw_download": boolProp("Allow raw markdown download"), "summary": strProp("Summary for approval card"), "idempotency_key": strProp("Optional 24h idempotency key")}, "node_id")},
		{"name": "update_share_link", "description": "Update an existing public share link's slug, password, TTL, or display options subject to Space egress policy.", "inputSchema": objSchema(map[string]any{"share_id": strProp("Share ULID"), "node_id": strProp("Optional Node ULID with active share"), "custom_slug": strProp("New custom slug"), "clear_custom_slug": boolProp("Clear existing custom slug"), "password": strProp("New share password (4..128 chars)"), "clear_password": boolProp("Remove password protection"), "ttl_hours": intProp("New TTL in hours"), "clear_expiry": boolProp("Remove expiration"), "show_toc": boolProp("Show table of contents"), "allow_raw_download": boolProp("Allow raw markdown download"), "idempotency_key": strProp("Optional 24h idempotency key")})},
		{"name": "revoke_share_link", "description": "Immediately revoke an active public share link.", "inputSchema": objSchema(map[string]any{"share_id": strProp("Share ULID"), "node_id": strProp("Node ULID with active share"), "idempotency_key": strProp("Optional 24h idempotency key")})},
		{"name": "trigger_publish_target", "description": "Request or enqueue an outbound draft/publish/unpublish action to an allowed PublishTarget.", "inputSchema": objSchema(map[string]any{"node_id": strProp("Node ULID"), "target_id": strProp("PublishTarget ULID"), "target_slug": strProp("PublishTarget slug"), "action": strProp("draft | publish | unpublish"), "summary": strProp("Summary for approval card"), "idempotency_key": strProp("Optional 24h idempotency key")}, "node_id")},
		{"name": "create_space", "description": "Create a new strict_private Space (requires global space_admin capability) and auto-grant this token access to it.", "inputSchema": objSchema(map[string]any{"name": strProp("Space name"), "slug": strProp("Optional URL slug"), "description": strProp("Optional description"), "enable_lifecycle": boolProp("Enable orthogonal lifecycle module"), "idempotency_key": strProp("Optional 24h idempotency key")}, "name")},
		{"name": "update_space", "description": "Update an authorized Space's name, description, or lifecycle module toggle (requires per-space space_admin capability; cannot alter egress policy).", "inputSchema": objSchema(map[string]any{"space_id": strProp("Space ULID"), "name": strProp("Optional new name"), "description": strProp("Optional new description"), "enable_lifecycle": boolProp("Optional lifecycle toggle"), "idempotency_key": strProp("Optional 24h idempotency key")}, "space_id")},
		{"name": "archive_space", "description": "Archive or unarchive an authorized Space (requires per-space space_admin capability).", "inputSchema": objSchema(map[string]any{"space_id": strProp("Space ULID"), "archived": boolProp("true to archive, false to unarchive"), "idempotency_key": strProp("Optional 24h idempotency key")}, "space_id", "archived")},
		{"name": "get_agent_profile", "description": "Read this MCP token's current Agent display name, avatar, color token, and lock state.", "inputSchema": objSchema(map[string]any{})},
		{"name": "update_agent_profile", "description": "Update this MCP token's own Agent display name and avatar (initials, emoji, or base64 PNG/JPEG/WebP <= 256 KiB; SVG disallowed). Fails with ERR_TOKEN_SCOPE_DENIED if locked by Owner.", "inputSchema": objSchema(map[string]any{"display_name": strProp("Plain display name (1..32 chars; empty resets to token name)"), "avatar_kind": strProp("initials | emoji | image"), "avatar_emoji": strProp("Emoji glyph (1..8 chars)"), "avatar_color_token": strProp("blue | teal | green | amber | orange | rose | purple | slate"), "avatar_base64": strProp("Base64 PNG/JPEG/WebP image <= 256 KiB (optional data URL prefix)"), "clear_avatar": boolProp("Reset avatar back to initials"), "idempotency_key": strProp("Optional 24h idempotency key")})},
		{"name": "get_canvas_diagram", "description": "Read a Canvas whiteboard's semantic specification, node bounding positions, element count, and inline embed syntax.", "inputSchema": objSchema(map[string]any{"node_id": strProp("Canvas Node ULID")}, "node_id")},
		{"name": "upsert_canvas_diagram", "description": "Create or update a Canvas whiteboard from a high-level semantic graph (groups, nodes, edges). Uses deterministic layered layout with CJK sizing so diagrams never overlap, binds arrows/labels, and preserves human-moved positions and freehand sketches by default.", "inputSchema": objSchema(map[string]any{"space_id": strProp("Space ULID (required when creating a new canvas)"), "node_id": strProp("Optional existing Canvas node ULID to update"), "parent_id": strProp("Optional parent node ULID"), "title": strProp("Diagram title"), "direction": strProp("LR (default) | TB"), "style": strProp("clean (default) | sketch"), "preserve_positions": boolProp("Keep human-adjusted node coordinates (default true)"), "replace_all": boolProp("Discard manual freehand elements when true (default false)"), "groups": map[string]any{"type": "array", "items": map[string]any{"type": "object"}}, "nodes": map[string]any{"type": "array", "items": map[string]any{"type": "object"}}, "edges": map[string]any{"type": "array", "items": map[string]any{"type": "object"}}, "summary": strProp("Change summary"), "idempotency_key": strProp("Optional 24h idempotency key")}, "nodes")},
		{"name": "list_secrets", "description": "List safe metadata (slug, label, handle, allowed_hosts, allowed_slots) for Space secrets without exposing any plaintext values.", "inputSchema": objSchema(map[string]any{"space_id": strProp("Space ULID")}, "space_id")},
		{"name": "invoke_http_with_secrets", "description": "Execute an outbound HTTPS request where {{secret:<slug>}} handles in headers or JSON body are injected strictly server-side against each secret's host/slot allowlist, with SSRF protection, zero redirects, and automatic output redaction (requires per-space secret_use capability).", "inputSchema": objSchema(map[string]any{"space_id": strProp("Space ULID"), "method": strProp("GET | POST | PUT | PATCH | DELETE | HEAD"), "url": strProp("Target HTTPS URL (must not contain secret handles)"), "headers": map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}, "description": "HTTP headers; may reference {{secret:<slug>}}"}, "body": strProp("Optional JSON body; may reference {{secret:<slug>}} only if allowed_slots includes body_json"), "timeout_ms": intProp("Optional timeout in ms (default 15000, max 30000)"), "idempotency_key": strProp("Optional 24h idempotency key")}, "space_id", "method", "url")},
	}
}
