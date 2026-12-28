# Budde Workspace Engineering Guidelines (`AGENTS.md`)

This repository contains **Budde Workspace**, a self-hosted, document-first, AI-native personal workspace built around standard Markdown, sandboxed interactive HTML artifacts, and an optional orthogonal lifecycle engine.

## 1. Architectural Invariants (Shift Left Boundaries)

1. **Document-First Core (`L0`)**:
   - Every content node (`Node`) carries an immutable `ULID` and supports arbitrary recursive document-under-document nesting via `parent_id` (any Markdown document or HTML artifact can host child sub-documents without rigid folder-only containers).
   - Pure documents carry zero project-management clutter. Lifecycle tracking (`NodeLifecycle`) attaches orthogonally (`1:0..1`) only when explicitly enrolled.
2. **Zero Vendor or Instance Coupling (`L0–L2` Purity)**:
   - Never hardcode host-specific assumptions, private domain names, third-party proprietary note parsers, or bespoke personal blog adapters into core domain models, database schemas, or UI templates.
   - External publishing integrates strictly through the declarative `Publish Target` HTTP/Webhook SPI (`ExternalPublication`); external storage integrates through the `Storage / Sync` SPI (`S3-Compatible` and `Local FS`); external migrations enter via the open `Portable Workspace Bundle` specification.
3. **Defense-in-Depth Security**:
   - Workspace authentication and scoped MCP token checks are mandatory regardless of deployment network topology (`Profile A: Local/Private`, `Profile B: Split-Origin Share Gateway`, `Profile C: Full Public`).
   - Space egress policies (`allow_public_share`, `allowed_publish_targets`) must be enforced identically across UI controls, HTTP APIs, and MCP tools.
   - Interactive HTML artifacts must always render inside isolated sandbox origins/iframes with strict `Content-Security-Policy` headers preventing access to host credentials.
4. **Scrollable Vertical Stacks (`CSS Grid`, Zero Flexbox §4.5 Clipping)**:
   - Never combine `display: flex; flex-direction: column` with `overflow(-y)?: auto|scroll` (items with `overflow !== visible` shrink to zero implied height and clip children when item count grows). Use `.wb-scroll-stack` or `display: grid; grid-template-columns: minmax(0, 1fr); grid-auto-rows: max-content; align-content: start;` — enforced in CI by `pnpm run lint:tokens` (`web/scripts/layout-guard.mjs`).
5. **Self-Describing MCP Tool Schemas**:
   - Every MCP tool in `internal/transport/httpmcp/server.go` (`toolCatalog()`) must declare concrete nested object `properties` and closed-set `enum` values (zero opaque `{"type":"object"}` array items) — enforced in CI by `TestToolCatalogSchemaCompleteness`.

## 2. Locked Technology Stack & Directory Layout

- **Backend (`internal/`, `cmd/`, `migrations/`)**: Go 1.24+ (modular monolith, stdlib `http.ServeMux`), PostgreSQL 16+ (`pgx/v5`, `pressly/goose/v3` embedded migrations), pure-Go CJK Unigram+Bigram + Latin tokenizer (`CGO_ENABLED=0`), Streamable HTTP MCP Server (M2+), Read-Only Share Gateway (M3), Async Storage Sync Worker (M4).
  - Canonical package layout: `internal/{config,domain,app,infra,transport/{httpapp,httpmcp,httpshare,httpsandbox,httpops}}` and `internal/app/worker`.
- **Frontend (`web/`)**: React 19, TypeScript 5.7+ (`strict: true`, `noUncheckedIndexedAccess: true`), Vite 6, Tailwind CSS v4 (bound strictly to semantic tokens defined in `DESIGN.md`), `react-router` v7, TanStack Query v5, Zustand v5, Tiptap v3 + `@floating-ui/dom` (WYSIWYG) + CodeMirror 6 (Markdown source) lossless round-trip editor, `pnpm`. Modern browser baseline: Chrome 123+, Safari 17.5+, Firefox 120+.
- **API Contract (`api/openapi.yaml`)**: Single canonical source of truth for REST endpoints, DTO schemas, and `ERR_*` error codes (M1 vertical slice frozen first).
- **Specifications (`docs/`, `DESIGN.md`)**:
  - `docs/prd/`: Master PRD and modular PRDs (`00`–`06`).
  - `docs/design/`: System Architecture, UI/UX & Interaction, Layout Geometry, Motion, Backend & Frontend Technical Specifications (`01`–`06`).
  - `docs/reviews/`: Independent review and adversarial critique records.
  - `DESIGN.md`: Canonical semantic design tokens, component measurements, and visual craft rules.

## 3. Code & Commit Hygiene

- Never commit secrets, tokens, `.env` files, `secrets/` contents, or private infrastructure endpoints.
- Keep commit messages clean, factual, and attributed solely to the repository author (do not inject `Co-Authored-By` or generator trailers).
- Standard verification commands:
  - Backend: `go vet ./... && CGO_ENABLED=0 go build ./cmd/budde && go test ./...` (`-race` in Linux CI)
  - Frontend (`web/`): `pnpm run lint:tokens && pnpm run typecheck && pnpm test && pnpm run build && pnpm run check:budget`
