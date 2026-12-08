# `o-mmd` Subsystems Architecture & Contracts

`o-mmd` is organized into a 3-tier subsystems architecture built on `ochazuke v1.47.0` and `oden v1.1.0`, enforced mechanically by `deps_test.go`, `subsystems_hygiene_test.go`, and `hygiene_test.go`. See [subsystems-spec-design.html](docs/designs/subsystems-spec-design.html) for the full symbol index and boundary matrix.

## Tier 3 — Pure Stdlib Contracts (`subsystems/values/`)

Stdlib-only domain atoms shared across all peers: `Ref`, `Path`, `Segment`, `Point`, `Size`, `Rect`, `Geometry`, `Location`, `Source`, `Sources`, `Span`, `Include`, `Diagnostic`, `Property`, `Definition`, `Definitions`, `Adapter`, `Format`, `Export`, `Delivery`, `Change`, `Event`, `Selection`, `Page`, `Notice`, `Lineage`, and thread-safe `Named[T]`.

## Tier 1 & Tier 2 — Seven Flat Peers (`subsystems/<peer>/`)

| Peer | I/O (`Named[T]`) | Owns `ext/` | Responsibility |
| --- | --- | --- | --- |
| `diagrams` | Pure | — | Immutable `Diagram`, `Level`, `Entity`, `Inspector`, `Transaction`, `Transfer`, C4 boundary ports, diagnostics |
| `canvas` | Pure | — | Domain-agnostic 2D `Graph`, `Placement`, `Routing`, `Scene`, `Window`, `Painter` (`focused bool` exclusive golden focus vs `selected.inactive`) |
| `formats` | Pure | `ext/jsonc` | `.mmd` (`%% @zoom-begin`/`@zoom-end`/`@zoom-file`/`@prop`) and `.ommd` codecs (`Parser`, `Encoding`, `Projection`, `ExportPlan`) |
| `catalog` | Named | `ext/config` | Universal JSON-loaded `Definitions`, `Adapters`, property schemas, bindings, modes, settings, themes, views, and Oden CLI descriptors |
| `documents` | Named | `ext/fs`, `ext/exec` | `Buffer`, `History`, `Savepoint`, `Revision`, `LinkedSources`, atomic saves, and `Delivery` via `o-mermaid` |
| `presentation` | Pure | — | `Snapshot`, `Page`, `Properties`, native middle-elided `Trail` crumbs, paired-inactive selection projection (zero state mutation on render) |
| `workspace` | Named | `ext/terminal` | `Session`, bidirectional `LocationPair`, `Focus`, `Viewport`, `Connection`, `Page`, headless CLI command projection, and `--smoke` runner |

## Private Effect Adapters (`ext/<service>/`)

Each `ext/` package has exactly one owning Tier 1 peer's `engine.go` as its sole caller:
- `ext/config` -> `subsystems/catalog/engine.go`
- `ext/exec` -> `subsystems/documents/engine.go`
- `ext/fs` -> `subsystems/documents/engine.go`
- `ext/jsonc` -> `subsystems/formats/engine.go`
- `ext/terminal` -> `subsystems/workspace/engine.go`

## Thin Host (`cmd/o-mmd/`)

Oden v1.1.0 CLI and interactive TUI entry point:
- `o-mmd [FILE]` — interactive Visual / Raw / Split / Outline TUI (starter C4 diagram when omitted)
- `o-mmd --smoke [--dump]` — headless end-to-end verification through the same `workspace` transport
- Atomic subcommands: `render`, `outline`, `check`, `smoke`, `node list|add|set|delete`, `edge list|connect|disconnect`, `zoom open|nest|promote`, `export`, `version`
