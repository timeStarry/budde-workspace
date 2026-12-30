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
				writeSessionError(w, req.ID, err)
				return
			}
		}
		w.WriteHeader(http.StatusAccepted)
		return

	case "ping":
		if sessionID != "" {
			if err := h.svc.ValidateSession(r.Context(), sessionID, p.ID); err != nil {
				writeSessionError(w, req.ID, err)
				return
			}
		}
		writeJSONRPCResult(w, http.StatusOK, req.ID, map[string]any{})
		return

	case "tools/list":
		if sessionID != "" {
			if err := h.svc.ValidateSession(r.Context(), sessionID, p.ID); err != nil {
				writeSessionError(w, req.ID, err)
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
				writeSessionError(w, req.ID, err)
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
			writeSessionError(w, nil, err)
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

func writeSessionError(w http.ResponseWriter, reqID json.RawMessage, err error) {
	status := http.StatusUnauthorized
	code := string(errs.ErrUnauthorized)
	rpcCode := -32001
	if ae, ok := errs.AsAppError(err); ok {
		status = ae.Code.HTTPStatus()
		code = string(ae.Code)
		if status == http.StatusNotFound {
			rpcCode = -32002
		}
	}
	writeJSONRPCError(w, status, reqID, rpcCode, err.Error(), map[string]any{"code": code})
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

func enumProp(desc string, values ...string) map[string]any {
	return map[string]any{"type": "string", "description": desc, "enum": values}
}

func strArrayProp(desc string) map[string]any {
	return map[string]any{"type": "array", "description": desc, "items": map[string]any{"type": "string"}}
}

func intRangeProp(desc string, minVal, maxVal int) map[string]any {
	return map[string]any{"type": "integer", "description": desc, "minimum": minVal, "maximum": maxVal}
}

func objArrayProp(desc string, items map[string]any, minItems, maxItems int) map[string]any {
	s := map[string]any{"type": "array", "description": desc, "items": items}
	if minItems > 0 {
		s["minItems"] = minItems
	}
	if maxItems > 0 {
		s["maxItems"] = maxItems
	}
	return s
}

func toolCatalog() []map[string]any {
	patchTargetSchema := objSchema(map[string]any{
		"mode":                    enumProp("Addressing mode: 'heading' (uses heading_path or heading_anchor) or 'lines' (uses 1-based inclusive start_line..end_line).", "heading", "lines"),
		"heading_path":            strArrayProp("Exact ancestor-to-target heading path from get_node outline, e.g. [\"Title\", \"Section\"]. Preferred when duplicate headings exist."),
		"heading_anchor":          strProp("Heading text or slug (heading mode). Fails with ERR_AMBIGUOUS_TARGET if multiple headings match without occurrence."),
		"occurrence":              intProp("1-based occurrence index to disambiguate duplicate heading_anchor matches (heading mode)."),
		"start_line":              intProp("1-based inclusive start line number (required when mode='lines')."),
		"end_line":                intProp("1-based inclusive end line number, >= start_line (required when mode='lines')."),
		"expected_snippet_sha256": strProp("Optional lowercase hex SHA-256 of target lines joined with '\\n' for optimistic snippet verification (lines mode)."),
	}, "mode")

	patchOpSchema := objSchema(map[string]any{
		"op": enumProp(
			"Patch operation. Heading mode (target.mode='heading'): replace_section | append_to_section | prepend_to_section | insert_after_heading | delete_section. Lines mode (target.mode='lines'): replace_lines | delete_lines | insert_lines_before | insert_lines_after.",
			"replace_section", "append_to_section", "prepend_to_section", "insert_after_heading", "delete_section",
			"replace_lines", "delete_lines", "insert_lines_before", "insert_lines_after",
		),
		"target":          patchTargetSchema,
		"content":         strProp("Replacement or inserted Markdown text (used by all non-delete ops; omit or empty for delete_section / delete_lines)."),
		"include_heading": boolProp("Only for op='replace_section': false (default) keeps the heading line and replaces only its body; true replaces the heading line as well."),
	}, "op", "target")

	artifactFileSchema := objSchema(map[string]any{
		"path":         strProp("Clean relative POSIX path inside the bundle, e.g. index.html or assets/app.js."),
		"content":      strProp("File content (UTF-8 text by default, or base64 string when encoding='base64')."),
		"encoding":     enumProp("Content encoding (default utf8).", "utf8", "base64"),
		"content_type": strProp("Optional MIME type hint; server validates MIME type against path extension and magic bytes."),
	}, "path", "content")

	canvasGroupSchema := objSchema(map[string]any{
		"id":       strProp("Unique group ID matching ^[a-zA-Z0-9][a-zA-Z0-9_-]{0,47}$."),
		"label":    strProp("Group container label (1..64 chars)."),
		"tone":     enumProp("Semantic color tone (default slate).", "blue", "teal", "green", "amber", "orange", "rose", "purple", "slate"),
		"node_ids": strArrayProp("IDs of semantic nodes belonging to this group."),
	}, "id", "label", "node_ids")

	canvasNodeSchema := objSchema(map[string]any{
		"id":       strProp("Unique node ID matching ^[a-zA-Z0-9][a-zA-Z0-9_-]{0,47}$."),
		"label":    strProp("Node title text (1..80 chars)."),
		"subtitle": strProp("Optional secondary line (<= 120 chars)."),
		"shape":    enumProp("Node shape (default rectangle).", "rectangle", "diamond", "ellipse", "database"),
		"tone":     enumProp("Semantic color tone (default blue).", "blue", "teal", "green", "amber", "orange", "rose", "purple", "slate"),
	}, "id", "label")

	canvasEdgeSchema := objSchema(map[string]any{
		"from":          strProp("Source semantic node ID."),
		"to":            strProp("Target semantic node ID."),
		"label":         strProp("Optional edge label (<= 48 chars)."),
		"dashed":        boolProp("Render dashed stroke (default false)."),
		"bidirectional": boolProp("Render arrowheads on both ends (default false)."),
	}, "from", "to")

	return []map[string]any{
		{"name": "list_spaces", "description": "List authorized Spaces with capabilities and egress policy.", "inputSchema": objSchema(map[string]any{"include_archived": boolProp("Include archived spaces")})},
		{"name": "list_tree", "description": "List recursive node tree inside an authorized Space.", "inputSchema": objSchema(map[string]any{"space_id": strProp("Space ULID"), "root_node_id": strProp("Optional subtree root"), "max_depth": intProp("Optional depth limit"), "limit": intProp("Max items (default 100)")}, "space_id")},
		{"name": "search_nodes", "description": "Full-text CJK+Latin search across authorized Spaces.", "inputSchema": objSchema(map[string]any{"query": strProp("Search query"), "space_id": strProp("Optional space filter"), "limit": intProp("Max results")}, "query")},
		{"name": "get_node", "description": "Read a node with AST outline, optional markdown body, lifecycle state, and redacted backlinks.", "inputSchema": objSchema(map[string]any{"node_id": strProp("Node ULID"), "format": enumProp("Response detail level (default full).", "full", "outline_only", "metadata_only"), "include_backlinks": boolProp("Include inbound backlinks")}, "node_id")},
		{"name": "get_revisions", "description": "List immutable revisions and optional unified diff for a node.", "inputSchema": objSchema(map[string]any{"node_id": strProp("Node ULID"), "from_revision": intProp("Optional diff start rev"), "to_revision": intProp("Optional diff end rev")}, "node_id")},
		{"name": "get_lifecycle_config", "description": "Read Space lifecycle ItemTypes and Stages.", "inputSchema": objSchema(map[string]any{"space_id": strProp("Space ULID")}, "space_id")},
		{"name": "list_lifecycle_items", "description": "Query Pool, Active, Board, or Archive lifecycle items.", "inputSchema": objSchema(map[string]any{"space_id": strProp("Space ULID"), "view": enumProp("Lifecycle view filter.", "pool", "active", "board", "archive"), "status": strProp("Optional sub-filter"), "item_type_id": strProp("Optional ItemType filter"), "stage_id": strProp("Optional Stage filter"), "needs_review": boolProp("Only needs_review"), "is_pinned": boolProp("Only pinned"), "limit": intProp("Max items")}, "space_id")},
		{"name": "get_node_egress_status", "description": "Read node egress policy and share/publication status.", "inputSchema": objSchema(map[string]any{"node_id": strProp("Node ULID")}, "node_id")},
		{"name": "list_shares", "description": "List and search public share links across authorized Spaces.", "inputSchema": objSchema(map[string]any{"space_id": strProp("Optional Space ULID filter"), "status": enumProp("Optional status filter.", "active", "suspended_by_policy", "revoked"), "query": strProp("Optional case-insensitive match against title, slug, short_code, or node_id"), "limit": intProp("Max items (default 50, max 100)")})},
		{"name": "create_node", "description": "Create a Markdown node in an authorized Space.", "inputSchema": objSchema(map[string]any{"space_id": strProp("Space ULID"), "parent_id": strProp("Optional parent node"), "title": strProp("Title"), "content_markdown": strProp("Markdown content"), "tags": strArrayProp("Optional tags"), "summary": strProp("Change summary"), "idempotency_key": strProp("Optional 24h idempotency key")}, "space_id", "title")},
		{"name": "patch_node", "description": "Atomically patch Markdown sections/lines with OCC and optional proposal mode.", "inputSchema": objSchema(map[string]any{"node_id": strProp("Node ULID"), "expected_revision": intProp("OCC revision"), "operations": objArrayProp("Ordered patch operations validated against the pre-patch snapshot and applied bottom-up (1..20 entries; overlapping ranges rejected).", patchOpSchema, 1, 20), "submit_as_proposal": boolProp("Force proposal mode"), "summary": strProp("Change summary"), "idempotency_key": strProp("Optional 24h idempotency key")}, "node_id", "expected_revision", "operations")},
		{"name": "periodic_append", "description": "Race-free idempotent append into a periodic or target Markdown node (zero HTML comments).", "inputSchema": objSchema(map[string]any{"node_id": strProp("Optional target node"), "space_id": strProp("Space ULID when using period_key"), "parent_id": strProp("Optional parent node"), "period_key": strProp("Period key e.g. 2026-12-25"), "title_template": strProp("Title when auto-creating"), "create_if_missing": boolProp("Auto-create missing period node"), "target_heading": strProp("Optional existing section heading text/slug to append under. When omitted, appends to EOF."), "create_heading_if_missing": boolProp("When true and target_heading is absent, creates '## <target_heading>' (H2) at EOF before appending."), "entry_heading": strProp("Optional heading inserted above entry_markdown. Defaults to '###' (H3); set heading_level (1-6, e.g. 2 for '##' H2) to override."), "heading_level": intRangeProp("Markdown ATX heading level (1-6) for entry_heading. Defaults to 3 (### H3). Use 2 (## H2) when appending a sibling section without target_heading, or 3 (### H3) under an H2 target_heading.", 1, 6), "entry_markdown": strProp("Markdown to append"), "dedupe_key": strProp("Optional idempotent entry dedupe key"), "expected_revision": intProp("Optional OCC revision"), "summary": strProp("Change summary"), "idempotency_key": strProp("Optional 24h idempotency key")}, "entry_markdown")},
		{"name": "publish_html_artifact", "description": "Create or update an offline-strict HTML artifact bundle.", "inputSchema": objSchema(map[string]any{"space_id": strProp("Space ULID"), "node_id": strProp("Optional existing artifact node"), "expected_revision": intProp("Required when updating"), "parent_id": strProp("Optional parent node"), "title": strProp("Artifact title"), "entry_path": strProp("Entry HTML path (default index.html)"), "csp_profile": enumProp("Content-Security-Policy profile (default strict_offline).", "strict_offline", "strict_offline_no_eval"), "files": objArrayProp("Artifact bundle files (1..100 entries, <= 16 MiB total).", artifactFileSchema, 1, 100), "summary": strProp("Change summary"), "idempotency_key": strProp("Optional 24h idempotency key")}, "space_id", "files")},
		{"name": "capture_idea", "description": "Capture a new node or enroll an existing node into Space lifecycle.", "inputSchema": objSchema(map[string]any{"space_id": strProp("Space ULID"), "existing_node_id": strProp("Optional existing node to enroll"), "parent_id": strProp("Optional parent node"), "title": strProp("Title"), "content_markdown": strProp("Body markdown"), "entry_presentation": enumProp("Lifecycle entry presentation.", "card", "expanded"), "initial_status": enumProp("Initial lifecycle status.", "pool", "active"), "item_type_id": strProp("ItemType ULID"), "stage_id": strProp("Stage ULID"), "is_pinned": boolProp("Pin item"), "review_mode": enumProp("Review cadence mode.", "inherit", "custom", "disabled"), "review_days_override": intProp("Custom review interval"), "summary": strProp("Summary"), "idempotency_key": strProp("Optional 24h idempotency key")})},
		{"name": "update_lifecycle", "description": "Transition or update an enrolled node's lifecycle under OCC.", "inputSchema": objSchema(map[string]any{"node_id": strProp("Node ULID"), "expected_lifecycle_version": intProp("OCC lifecycle version"), "expected_lifecycle_revision": intProp("Alias for expected_lifecycle_version"), "status": enumProp("Target lifecycle status.", "pool", "active", "paused", "done", "archived"), "item_type_id": strProp("ItemType ULID"), "stage_id": strProp("Stage ULID"), "entry_presentation": enumProp("Lifecycle entry presentation.", "card", "expanded"), "restore_from_archive": boolProp("Restore archived node"), "is_pinned": boolProp("Pin toggle"), "review_mode": enumProp("Review cadence mode.", "inherit", "custom", "disabled"), "review_days_override": intProp("Custom interval"), "detach": boolProp("Detach lifecycle back to pure L0"), "summary": strProp("Reason/summary"), "idempotency_key": strProp("Optional 24h idempotency key")}, "node_id")},
		{"name": "checkin_lifecycle_review", "description": "Reset last_reviewed_at and clear needs_review under OCC.", "inputSchema": objSchema(map[string]any{"node_id": strProp("Node ULID"), "expected_lifecycle_version": intProp("OCC lifecycle version"), "expected_lifecycle_revision": intProp("Alias for expected_lifecycle_version"), "note": strProp("Review note"), "idempotency_key": strProp("Optional 24h idempotency key")}, "node_id")},
		{"name": "create_share_link", "description": "Request or create a single-node live public share link subject to Space egress policy.", "inputSchema": objSchema(map[string]any{"node_id": strProp("Node ULID"), "custom_slug": strProp("Optional custom slug"), "password": strProp("Optional share password"), "ttl_hours": intProp("Optional TTL in hours"), "show_toc": boolProp("Show table of contents"), "allow_raw_download": boolProp("Allow raw markdown download"), "summary": strProp("Summary for approval card"), "idempotency_key": strProp("Optional 24h idempotency key")}, "node_id")},
		{"name": "update_share_link", "description": "Update an existing public share link's slug, password, TTL, or display options subject to Space egress policy.", "inputSchema": objSchema(map[string]any{"share_id": strProp("Share ULID"), "node_id": strProp("Optional Node ULID with active share"), "custom_slug": strProp("New custom slug"), "clear_custom_slug": boolProp("Clear existing custom slug"), "password": strProp("New share password (4..128 chars)"), "clear_password": boolProp("Remove password protection"), "ttl_hours": intProp("New TTL in hours"), "clear_expiry": boolProp("Remove expiration"), "show_toc": boolProp("Show table of contents"), "allow_raw_download": boolProp("Allow raw markdown download"), "idempotency_key": strProp("Optional 24h idempotency key")})},
		{"name": "revoke_share_link", "description": "Immediately revoke an active public share link.", "inputSchema": objSchema(map[string]any{"share_id": strProp("Share ULID"), "node_id": strProp("Node ULID with active share"), "idempotency_key": strProp("Optional 24h idempotency key")})},
		{"name": "trigger_publish_target", "description": "Request or enqueue an outbound draft/publish/unpublish action to an allowed PublishTarget.", "inputSchema": objSchema(map[string]any{"node_id": strProp("Node ULID"), "target_id": strProp("PublishTarget ULID"), "target_slug": strProp("PublishTarget slug"), "action": enumProp("Outbound publish action.", "draft", "publish", "unpublish"), "summary": strProp("Summary for approval card"), "idempotency_key": strProp("Optional 24h idempotency key")}, "node_id")},
		{"name": "create_space", "description": "Create a new strict_private Space (requires global space_admin capability) and auto-grant this token access to it.", "inputSchema": objSchema(map[string]any{"name": strProp("Space name"), "slug": strProp("Optional URL slug"), "description": strProp("Optional description"), "enable_lifecycle": boolProp("Enable orthogonal lifecycle module"), "idempotency_key": strProp("Optional 24h idempotency key")}, "name")},
		{"name": "update_space", "description": "Update an authorized Space's name, description, or lifecycle module toggle (requires per-space space_admin capability; cannot alter egress policy).", "inputSchema": objSchema(map[string]any{"space_id": strProp("Space ULID"), "name": strProp("Optional new name"), "description": strProp("Optional new description"), "enable_lifecycle": boolProp("Optional lifecycle toggle"), "idempotency_key": strProp("Optional 24h idempotency key")}, "space_id")},
		{"name": "archive_space", "description": "Archive or unarchive an authorized Space (requires per-space space_admin capability).", "inputSchema": objSchema(map[string]any{"space_id": strProp("Space ULID"), "archived": boolProp("true to archive, false to unarchive"), "idempotency_key": strProp("Optional 24h idempotency key")}, "space_id", "archived")},
		{"name": "get_agent_profile", "description": "Read this MCP token's current Agent display name, avatar, color token, and lock state.", "inputSchema": objSchema(map[string]any{})},
		{"name": "update_agent_profile", "description": "Update this MCP token's own Agent display name and avatar (initials, emoji, or base64 PNG/JPEG/WebP <= 256 KiB; SVG disallowed). Fails with ERR_TOKEN_SCOPE_DENIED if locked by Owner.", "inputSchema": objSchema(map[string]any{"display_name": strProp("Plain display name (1..32 chars; empty resets to token name)"), "avatar_kind": enumProp("Avatar mode.", "initials", "emoji", "image"), "avatar_emoji": strProp("Emoji glyph (1..8 chars)"), "avatar_color_token": enumProp("Semantic avatar color token.", "blue", "teal", "green", "amber", "orange", "rose", "purple", "slate"), "avatar_base64": strProp("Base64 PNG/JPEG/WebP image <= 256 KiB (optional data URL prefix)"), "clear_avatar": boolProp("Reset avatar back to initials"), "idempotency_key": strProp("Optional 24h idempotency key")})},
		{"name": "get_canvas_diagram", "description": "Read a Canvas whiteboard's semantic specification, node bounding positions, element count, and inline embed syntax.", "inputSchema": objSchema(map[string]any{"node_id": strProp("Canvas Node ULID")}, "node_id")},
		{"name": "upsert_canvas_diagram", "description": "Create or update a Canvas whiteboard from a high-level semantic graph (groups, nodes, edges). Uses deterministic layered layout with CJK sizing so diagrams never overlap, binds arrows/labels, and preserves human-moved positions and freehand sketches by default.", "inputSchema": objSchema(map[string]any{"space_id": strProp("Space ULID (required when creating a new canvas)"), "node_id": strProp("Optional existing Canvas node ULID to update"), "parent_id": strProp("Optional parent node ULID"), "title": strProp("Diagram title"), "direction": enumProp("Layered layout direction (default LR).", "LR", "TB"), "style": enumProp("Rendering style (default clean).", "clean", "sketch"), "preserve_positions": boolProp("Keep human-adjusted node coordinates (default true)"), "replace_all": boolProp("Discard manual freehand elements when true (default false)"), "groups": objArrayProp("Optional labeled container frames grouping semantic nodes (max 24).", canvasGroupSchema, 0, 24), "nodes": objArrayProp("Semantic diagram nodes (1..120).", canvasNodeSchema, 1, 120), "edges": objArrayProp("Optional directed edges between semantic nodes (max 240).", canvasEdgeSchema, 0, 240), "summary": strProp("Change summary"), "idempotency_key": strProp("Optional 24h idempotency key")}, "nodes")},
		{"name": "list_secrets", "description": "List safe metadata (slug, label, handle, allowed_hosts, allowed_slots) for Space secrets without exposing any plaintext values.", "inputSchema": objSchema(map[string]any{"space_id": strProp("Space ULID")}, "space_id")},
		{"name": "invoke_http_with_secrets", "description": "Execute an outbound HTTPS request where {{secret:<slug>}} handles in headers or JSON body are injected strictly server-side against each secret's host/slot allowlist, with SSRF protection, zero redirects, and automatic output redaction (requires per-space secret_use capability).", "inputSchema": objSchema(map[string]any{"space_id": strProp("Space ULID"), "method": enumProp("HTTP method.", "GET", "POST", "PUT", "PATCH", "DELETE", "HEAD"), "url": strProp("Target HTTPS URL (must not contain secret handles)"), "headers": map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}, "description": "HTTP headers; may reference {{secret:<slug>}}"}, "body": strProp("Optional JSON body; may reference {{secret:<slug>}} only if allowed_slots includes body_json"), "timeout_ms": intProp("Optional timeout in ms (default 15000, max 30000)"), "idempotency_key": strProp("Optional 24h idempotency key")}, "space_id", "method", "url")},
	}
}
