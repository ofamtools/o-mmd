# o-mmd

Interactive, Vim-style modal Mermaid & C4-zoom diagram editor and viewer built on `ochazuke` and `oden`.

## Core Principles (Zero Exceptions)

1. **Data-first / Blackbox:** Model things as immutable value objects with rich query interfaces (`Diagram`, `Level`, `Entity`, `Scene`, `ParseResult`, `Change`, `Snapshot`) and small atomic mutations. Never write imperative `*Manager` / `*Service` / `*Helper` / `*Facade` procedural glue.
2. **Declarative over Imperative:** Shapes, edge kinds, C4 presets (`app`, `biz`, `dat`), modes, keybindings (`when` guards over truthful `Facts`), themes, settings, property schemas, overlays, and CLI commands are pure embedded JSON data under `subsystems/catalog/data/`.
3. **Strict 3-Tier Subsystems Architecture (enforced by `deps_test.go`, `subsystems_hygiene_test.go`, and `hygiene_test.go`):**
   - `subsystems/values/` (Tier 3) — Pure stdlib-only domain atoms (`Ref`, `Path`, `Segment`, `Size`, `Point`, `Rect`, `Span`, `Location`, `Source`, `Diagnostic`, `Property`, `Change`, `Event`, `Named[T]`).
   - `subsystems/diagrams/` — Pure immutable C4 diagram model, levels, entities, boundary ports, diagnostics, atomic transactions (`Transaction`).
   - `subsystems/canvas/` — Pure 2D spatial layout & ANSI box-drawing renderer: layered auto-layout, manual offsets, orthogonal routing, spatial `Neighbor`, `Scene`, `Painter` (accepting `focused bool` for exclusive golden focus vs `selected.inactive`). **Zero Mermaid/C4 vocabulary.**
   - `subsystems/formats/` — Pure `.mmd` (100% valid standard Mermaid + `%% @zoom` directives), `.ommd` (JSONC via `ext/jsonc`), and export projections (level, flattened subgraphs, C4 Markdown bundle).
   - `subsystems/catalog/` — Universal JSON-loaded definitions, schemas, bindings, modes, settings, themes, overlays, and Oden CLI descriptors (`ext/config` owner).
   - `subsystems/documents/` — Document `Buffer`, `History`, `Savepoint`, linked sources, atomic filesystem save (`ext/fs`), and external `o-mermaid` delivery (`ext/exec`).
   - `subsystems/presentation/` — Pure `ViewNode` projection, native middle-elided `Trail` crumbs, universal `Properties` composition, and paired-inactive selection projection (zero state mutation on render).
   - `subsystems/workspace/` — Interactive `Session`, bidirectional `LocationPair`, `Focus`, `Viewport`, native overlay & widget handling, headless CLI projections, and `--smoke` driver (`ext/terminal` owner).
   - `ext/{config,exec,fs,jsonc,terminal}/` — Single-owner private effect adapters (each imported by exactly one peer's `engine.go`).
   - `cmd/o-mmd/` — Thin Oden CLI + TUI host.
4. **Single-System Mental Model:** Every property on a node, edge, group, level, style, or diagram is inspectable and editable through one uniform schema and Ochazuke's single reusable `ui.KindOverlay`. Zero hidden/read-only fields, zero custom `modal.Modal` structs, zero `"base": "normal"` on modal modes, `[` and `]` strictly reserved for `page.prev` / `page.next`.

## Build & Test

Run all Go checks serially through `~/bin/heavy`:

```sh
~/bin/heavy env GOWORK=off GOFLAGS=-trimpath go test -race ./...
~/bin/heavy env GOWORK=off GOFLAGS=-trimpath go vet ./...
```
