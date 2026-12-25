# Budde Workspace

> A self-hosted, document-first, AI-native personal workspace centered on standard Markdown, sandboxed interactive HTML artifacts, and an optional orthogonal lifecycle engine.

[![License: MITNC-1.0](https://img.shields.io/badge/License-MITNC--1.0-blue.svg)](./LICENSE)

## Overview

**Budde Workspace** unifies personal knowledge management, AI agent collaboration, controlled read-only link sharing, and lightweight project progression into a calm, zero-lock-in web workspace:

- **Document-First Recursive Hierarchy**: Organize knowledge across isolated trust domains (**Spaces**) with arbitrary **document-under-document nesting** (`parent_id` tree), immutable `ULID` bidirectional links (`[[ULID|Title]]`), full-text search, multi-tab navigation, and lossless **WYSIWYG ↔ Split ↔ Markdown Source** editing.
- **First-Class Interactive HTML Artifacts**: Store, preview, nest, and share self-contained `.html` reports or multi-asset interactive bundles inside strict CSP-isolated sandboxes.
- **Orthogonal Lifecycle Engine (`1:0..1`)**: Keep pure notes completely free of workflow fields, or enroll any idea/document into **Pool → Active → Board → Archive** views and grow a pool card in place into a full sub-document tree.
- **Native MCP & Review Loop**: Built-in Streamable HTTP **MCP Server** with space-scoped tokens, revision-guarded section patching, **Agent Inbox**, stable deep links, and inline comment / line-level Diff review.
- **Controlled Egress & Zero Lock-In**: Space-level egress circuit breakers, an isolated read-only **Public Share Gateway** (instant `HTTP 410` revocation, password, expiry), declarative **Publish Target** webhooks, continuous **S3-Compatible / Local FS** readable Markdown mirrors, and the open **Portable Workspace Bundle** import/export format.

## Quick Start (Docker Compose)

```bash
cp .env.example .env
# Edit .env and set a strong POSTGRES_PASSWORD

mkdir -p secrets
docker run --rm --entrypoint /usr/local/bin/budde ghcr.io/timestarry/budde-workspace:latest keys generate > secrets/budde_master_key.txt
# Ensure the secret file is readable by container UID 10001:
chmod 644 secrets/budde_master_key.txt  # or chown 10001:10001 && chmod 400

docker compose up -d --build
# Initialize the owner account once:
docker compose exec budde budde user init
```

The Compose stack runs `budde-migrate` (`migrate up`) to completion before starting `budde`, binding Workspace App + MCP on `127.0.0.1:8080`, the isolated Share Gateway on `127.0.0.1:8081`, and the no-cookie Sandbox on `127.0.0.1:8082`. Health checks probe `127.0.0.1:9090/readyz`.

## Documentation & Specifications

All product requirements and engineering specifications undergo independent review and Red/Blue adversarial critique prior to implementation:

### Product Requirements (`docs/prd/`)
- [`00-master-prd.md`](./docs/prd/00-master-prd.md) — Product vision, Shift Left `L0–L2` architecture boundaries, unified domain model, and `M1–M4` roadmap
- [`01-workspace-and-node-core.md`](./docs/prd/01-workspace-and-node-core.md) — Spaces, recursive document tree, multi-tab workspace, links, search, and revision concurrency
- [`02-dual-mode-editor-and-artifacts.md`](./docs/prd/02-dual-mode-editor-and-artifacts.md) — Three-mode lossless Markdown editor, media deduplication, and HTML Artifact sandboxing
- [`03-lifecycle-management.md`](./docs/prd/03-lifecycle-management.md) — Optional `1:0..1` lifecycle state machine, four views, in-place growth, and safe stage migration
- [`04-ai-native-and-mcp.md`](./docs/prd/04-ai-native-and-mcp.md) — MCP tool contracts, scoped tokens, Agent Inbox, deep links, and Diff review loop
- [`05-sharing-and-external-publishing.md`](./docs/prd/05-sharing-and-external-publishing.md) — Space egress policies, isolated Public Share Gateway, and declarative Publish Target SPI
- [`06-storage-sync-and-portability.md`](./docs/prd/06-storage-sync-and-portability.md) — S3/Local readable mirrors, snapshot backups, and Portable Workspace Bundle import/export

### Architecture & Engineering Design (`docs/design/` & `DESIGN.md`)
- [`DESIGN.md`](./DESIGN.md) — Canonical semantic design tokens, typography, surface hierarchy, and craft rules
- [`01-system-architecture.md`](./docs/design/01-system-architecture.md) — System architecture, deployment profiles, security boundaries, and observability
- [`02-ui-ux-and-interaction.md`](./docs/design/02-ui-ux-and-interaction.md) — UI/UX design system, interaction flows, keyboard shortcuts, and accessibility
- [`03-layout-specification.md`](./docs/design/03-layout-specification.md) — Symmetric dual-dock (`42px`), multi-tab bar, recursive tree, and responsive geometry
- [`04-motion-design.md`](./docs/design/04-motion-design.md) — Motion choreography, GPU-composited easing curves, duration tokens, and reduced-motion rules
- [`05-backend-technical-spec.md`](./docs/design/05-backend-technical-spec.md) — Go modular monolith, PostgreSQL 16 DDL, MCP protocol handlers, sync workers, and gateways
- [`06-frontend-technical-spec.md`](./docs/design/06-frontend-technical-spec.md) — React + TypeScript state architecture, Tiptap ↔ CodeMirror 6 AST bridge, and PWA runtime

### Independent Reviews (`docs/reviews/`)
- [`docs/reviews/prd/`](./docs/reviews/prd/) — Per-module PRD adversarial critiques and convergence sign-offs
- [`docs/reviews/design/`](./docs/reviews/design/) — Per-domain architecture, UX, layout, motion, and full-stack technical spec reviews

## License

Licensed under the **MIT + NO CLAUDE License ([MITNC-1.0](./LICENSE))** (`SPDX-License-Identifier: LicenseRef-MITNC-1.0`).
