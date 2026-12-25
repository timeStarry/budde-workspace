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

## 2. Planned Technology Stack & Directory Layout

- **Backend (`internal/`, `cmd/`)**: Go (modular monolith), PostgreSQL 16+, Streamable HTTP MCP Server, Read-Only Share Gateway, Async Storage Sync Worker.
- **Frontend (`web/`)**: React, TypeScript, Tailwind CSS (bound strictly to semantic tokens defined in `DESIGN.md`), Tiptap / ProseMirror (WYSIWYG) + CodeMirror 6 (Markdown source) lossless round-trip editor, PWA shell.
- **Specifications (`docs/`, `DESIGN.md`)**:
  - `docs/prd/`: Master PRD and modular PRDs (`00`–`06`).
  - `docs/design/`: System Architecture, UI/UX & Interaction, Layout Geometry, Motion, Backend & Frontend Technical Specifications (`01`–`06`).
  - `docs/reviews/`: Independent review and adversarial critique records.
  - `DESIGN.md`: Canonical semantic design tokens, component measurements, and visual craft rules.

## 3. Code & Commit Hygiene

- Never commit secrets, tokens, `.env` files, or private infrastructure endpoints.
- Keep commit messages clean, factual, and attributed solely to the repository author (do not inject `Co-Authored-By` or generator trailers).
- Validate design token compliance (`DESIGN.md`), Go tests (`go vet ./... && go test ./...`), and frontend typechecks before merging changes once implementation directories are initialized.
