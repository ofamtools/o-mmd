# o-mmd

Interactive, Vim-style modal Mermaid & C4-zoom diagram editor and viewer built on `ochazuke` and `oden`.

## Core Principles (Zero Exceptions)

1. **Data-first / Blackbox:** Model things as immutable value objects with rich query interfaces (`Diagram`, `LevelView`, `NodeView`, `Scene`, `ParseResult`, `ChangeSet`) and small atomic mutations. Never write imperative `*Manager` / `*Service` / `*Helper` procedural glue.
2. **Declarative over Imperative:** Shapes, arrow styles, C4 presets (`app`, `biz`, `dat`), modes (`modes.json`), keybindings (`bindings.json` with `when` guards over truthful `Facts`), themes (`themes.json`), and settings (`settings.json`) are pure embedded JSONC data.
3. **Strict Four-Layer Separation (enforced by `hygiene_test.go`):**
   - `domain/` — Pure business logic: graphs, hierarchical C4 zoom levels, boundary ports, diagnostics, atomic mutations, `ChangeSet` undo/redo, declarative registries. **Stdlib only** (zero UI, zero I/O, zero Mermaid text parsing).
   - `canvas/` — Pure 2D spatial layout & ANSI box-drawing renderer: layered auto-layout, manual offsets, orthogonal routing, spatial `Neighbor(id, dir)` queries, `Scene` value object. **Zero Mermaid/C4 vocabulary** (domain-agnostic so it can promote into `ochazuke` later).
   - `codec/` — Format projection: `.mmd` (100% valid standard Mermaid + `%% @zoom` inline/file directives), `.ommd` (JSONC), export projections (current level, flattened subgraphs, C4 markdown bundle, optional `o-mermaid` SVG/PNG/HTML).
   - `app/` + `cmd/o-mmd/` — Thin Ochazuke + Oden shell: Visual Mode, Raw Source Mode (`ochazuke/widgets/input`), Split View, C4 Outline Tree (`ui.KindTree`), Universal Property Inspector on Ochazuke's single reusable `ui.KindOverlay`, CLI/MCP verb parity, `--smoke` check.
4. **Single-System Mental Model:** Every property on a node, edge, group, or diagram is inspectable and editable through one uniform schema and overlay modal. Zero hidden fields, zero custom `modal.Modal` structs, zero `"base": "normal"` on modal modes, `[` and `]` strictly reserved for `page.prev` / `page.next`.

## Build & Test

Run all Go checks serially through `~/bin/heavy`:

```sh
~/bin/heavy env GOWORK=off GOFLAGS=-trimpath go test -race ./...
~/bin/heavy env GOWORK=off GOFLAGS=-trimpath go vet ./...
```
