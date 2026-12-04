# `o-mmd` Blackbox Contracts & Package Architecture

This document defines the exact package boundaries and value-object contracts shared across `domain/`, `canvas/`, `codec/`, and `app/`.

## 1. `domain/` — Pure Business Logic (Stdlib Only)

### Core Value Objects
- **`Diagram`** (immutable snapshot; `Clone` / copy-on-write on mutation):
  - `Direction string` (`"TD"`, `"LR"`, `"BT"`, `"RL"`)
  - `Dialect string` (`"flowchart"` default; extensible via declarative `data/dialects.json`)
  - `Root Graph`
  - `Classes map[string]StyleClass` (including declarative C4 presets `app`, `biz`, `dat` from `data/presets.json`)
  - `Props map[string]string` (diagram-level metadata)
- **`Graph`** (one level of the hierarchy — used identically for `Root` and any composite node's `Children`):
  - `Direction string` (optional per-level override; inherits parent when empty)
  - `Order []string` (deterministic node creation/display order)
  - `Nodes map[string]Node`
  - `Edges []Edge`
  - `Groups []Group` (standard Mermaid intra-level `subgraph` containers)
- **`Node`**:
  - `ID string`
  - `Label string`
  - `Shape string` (registry key from `data/shapes.json`: `"rect"`, `"rounded"`, `"stadium"`, `"diamond"`, `"cylinder"`, `"subroutine"`, `"circle"`, `"hexagon"`)
  - `Class string` (optional style class name, e.g. `"app"`, `"biz"`, `"dat"`)
  - `Props map[string]string` (uniform editable properties — e.g. `c4Role`, `tech`, `description`, `offsetX`, `offsetY`)
  - `Children *Graph` (inline C4 zoom-in child graph; `nil` when leaf)
  - `ChildLink string` (optional relative `.mmd`/`.ommd` path for linked-file C4 zoom)
- **`Edge`**:
  - `ID string` (stable deterministic ID, e.g. `e1` or auto-assigned)
  - `From string`, `To string` (node IDs in the same `Graph`, or boundary port refs when wired across zoom boundaries)
  - `Label string`
  - `Kind string` (registry key from `data/edges.json`: `"arrow"`, `"dotted"`, `"thick"`, `"open"`, `"bidirectional"`)
  - `Props map[string]string`
- **`Group`** (standard intra-level Mermaid `subgraph`):
  - `ID string`, `Label string`, `NodeIDs []string`, `Direction string`, `Props map[string]string`
- **`StyleClass`**:
  - `Name string`, `Fill string`, `Stroke string`, `Color string`, `StrokeWidth string`, `DashArray string`, `Tone string` (TUI semantic tone token)
- **`ZoomPath`** (`[]string`): sequence of composite node IDs from `Root` down to the active level (`nil`/empty = Root).

### Blackbox Query API (Derived Answers Are Data — Zero Mutation)
- `d.At(path ZoomPath) (LevelView, error)` — immutable view of one C4 level:
  - `lv.Path() ZoomPath`, `lv.Depth() int`, `lv.Direction() string`, `lv.ParentNode() (NodeView, bool)`
  - `lv.Breadcrumbs() []Breadcrumb` (`[{ID:"", Label:"Root"}, {ID:"engine", Label:"Rules Engine"}, ...]`)
  - `lv.Nodes() []NodeView`, `lv.Node(id string) (NodeView, bool)`
  - `lv.Edges() []Edge`, `lv.Edge(id string) (Edge, bool)`
  - `lv.Groups() []Group`
  - `lv.BoundaryPorts() []BoundaryPort` — derived from parent level's incoming/outgoing edges targeting the zoomed-in node (`Direction: "in" | "out"`, `ExternalNodeID`, `ExternalLabel`, `EdgeLabel`, `EdgeKind`)!
- `nv.Incoming() []Edge`, `nv.Outgoing() []Edge`, `nv.Neighbors() []string`
- `nv.CanZoomIn() bool`, `nv.ChildCount() int`, `nv.IsLinked() bool`
- `nv.Properties() []Property` — uniform list of ALL editable properties (`id`, `label`, `shape`, `class`, `childLink`, plus every key in `Props`), zero hidden or read-only exclusions!
- `d.Diagnostics() []Diagnostic` — non-mutating validation (dangling edges, duplicate IDs, empty labels, deep cycles).
- `d.Outline() []OutlineItem` — flat/hierarchical tree projection of every zoomable level for `ui.KindTree`.

### Atomic Mutation API + History (`ChangeSet`)
Every mutation is a pure function returning `(Diagram, ChangeSet, error)`:
- `AddNode(path, node)` / `DeleteNode(path, id)` / `RenameNodeID(path, oldID, newID)`
- `SetNodeProp(path, id, key, val)` (handles `id`, `label`, `shape`, `class`, `childLink`, and arbitrary `Props` uniformly!)
- `Connect(path, edge)` / `Disconnect(path, edgeID)` / `SetEdgeProp(path, edgeID, key, val)`
- `GroupNodes(path, group)` / `Ungroup(path, groupID)`
- `EnsureChildGraph(path, nodeID)` (initializes empty inner `Graph` so user can zoom into any rectangle and design top-down!)
- `NestInto(path, targetNodeID, nodeIDs)` (moves sibling nodes inside `targetNodeID.Children`, rewiring cross-edges cleanly!)
- `PromoteOut(path, nodeID)` (lifts a node from a zoomed child graph up to its parent level!)
- `SetDirection(path, dir)` / `SetClass(cls)` / `DeleteClass(name)`
- `History`: immutable undo/redo stack over `Diagram` snapshots + `ChangeSet` descriptions.

---

## 2. `canvas/` — Pure 2D Spatial Layout & Cell Renderer (Zero Domain Vocabulary)

### Generic Input Value Objects (Zero Mermaid / C4 terms)
- `Graph`: `Direction` (`"TD"|"LR"|"BT"|"RL"`), `Items []Item`, `Links []Link`, `Clusters []Cluster`, `Ports []Port`
- `Item`: `ID`, `Label`, `Frame` (`"rect"|"rounded"|"pill"|"diamond"|"cylinder"|"double"|"circle"|"hex"`), `Badge` (e.g. `"⊞ 4"`), `Accent` (tone name), `Nested bool`, `OffsetX`, `OffsetY`
- `Link`: `ID`, `From`, `To`, `Label`, `Style` (`"solid"|"dotted"|"thick"|"open"|"both"`)
- `Cluster`: `ID`, `Label`, `ItemIDs []string`
- `Port`: `ID`, `Side` (`"in"|"out"`), `PeerLabel`, `EdgeLabel`

### Immutable `Scene` Value Object (`Layout(g Graph, cfg LayoutConfig) Scene`)
- `s.Bounds() Rect`
- `s.Box(id string) (Box, bool)`
- `s.Boxes() []Box`
- `s.Routes() []Route`
- `s.Neighbor(fromID string, dir Direction) (string, bool)` — geometric spatial navigation (`Left`, `Right`, `Up`, `Down`) so Vim `h/j/k/l` moves intuitively across the 2D diagram!
- `s.Render(opts RenderOptions) Frame` — renders Unicode box-drawing shapes, double-frame / nested badges, cluster frames, boundary port stubs, orthogonal routed connectors with arrowheads and mid-segment labels, styled using `ui.Theme` tone tokens, clipped cleanly to `(ViewportX, ViewportY, Width, Height)` returning `Frame{Lines []string, Bounds Rect, Viewport Rect}` ready for `ui.ViewNode{Kind: ui.KindRaw, Props: map[string]any{"lines": frame.Lines}}`!

---

## 3. `codec/` — Pluggable Format Codecs & Export Projections

- `Codec` interface:
  - `Format() string` (`"mmd"`, `"ommd"`)
  - `Decode(src []byte, opts DecodeOptions) ParseResult` (retains `Diagram`, `Source`, `Diagnostics`, `Format` — preserves context!)
  - `Encode(d domain.Diagram, opts EncodeOptions) ([]byte, error)`
- **`MermaidCodec` (`.mmd`):**
  - Parses standard `flowchart`/`graph` (`TD`/`TB`/`LR`/`BT`/`RL`), all node shapes (`[]`, `()`, `([])`, `{}`, `[()]`, `[[]]`, `(())`, `{{}}`), quoted labels, edge kinds (`-->`, `-.->`, `==>`, `---`, `<-->`) with `|label|` and `-- label -->`, `subgraph ... end`, `classDef`, `class`, `:::class` shorthand, and `%%` comments.
  - **C4 Zoom Directives (100% valid Mermaid comments!):**
    - Inline child graph:
      ```mermaid
      %% @zoom-begin engine
      %% flowchart TD
      %%   P1["Parser"] --> P2["Evaluator"]
      %% @zoom-end engine
      ```
    - External linked file:
      ```mermaid
      %% @zoom-file engine ./engine.mmd
      ```
    - Optional node layout nudge metadata:
      ```mermaid
      %% @prop engine offsetX=2 offsetY=0
      ```
    - Standard Mermaid renderers (GitHub, Obsidian, `o-mermaid`) ignore `%%` lines completely, so every `.mmd` file stays **100% valid standard Mermaid**!
- **`OMMDCodec` (`.ommd`):**
  - Clean structured JSONC representation of the full `domain.Diagram` tree (using `ochazuke/config.StripJSONC` on decode, pretty-printed indented JSON on encode).
- **Export Projections (`codec/export.go`):**
  - `ExportLevel(d, path)` → pure standard `.mmd` for the active zoom level (zero `@zoom` directives).
  - `ExportFlattened(d, maxDepth)` → pure standard `.mmd` expanding composite nodes into nested `subgraph` containers.
  - `ExportMarkdownBundle(d)` → progressive multi-level C4 Markdown document with Mermaid fenced blocks for every zoomable level.
  - `ExportViaOMermaid(mmdBytes, format, outPath, theme)` → optional shell-out to `o-mermaid` binary on PATH for SVG/PNG/HTML export.

---

## 4. `app/` & `cmd/o-mmd/` — Thin Declarative Ochazuke + Oden Shell

- **Embedded Pure Data Config (`app/config/`):**
  - `modes.json`: `normal` (visual canvas), `raw` (passthrough Vim text editor via `ochazuke/widgets/input`), `connect` (picking target node to connect), `inline` (quick inline label edit), `command` (`:` palette), `modal` (isolated overlay — NO `"base": "normal"`!).
  - `bindings.json`: Vim keys guarded by truthful `Facts` (`viewMode`, `hasSelection`, `canZoomIn`, `canZoomOut`, `canUndo`, `canRedo`, `showOutline`, `splitView`, `dirty`). `[` and `]` strictly reserved for `page.prev` / `page.next`.
  - `themes.json`: semantic tones including C4 `class.app`, `class.biz`, `class.dat`, `canvas.focus`, `canvas.nested`, `canvas.edge`, `canvas.port`, `canvas.cluster`.
  - `settings.json`: opt-out settings (`splitView`, `showOutline`, `showBoundaryPorts`, `showZoomBadges`, `direction`, `density`, `theme`).
- **Dual Editing Modes + Split View:**
  - **Visual Editor** (`ui.KindRaw` canvas + breadcrumb bar + status line + toggleable C4 Outline `ui.KindTree` with `nav/scroll/filter/fold` traits).
  - **Raw Source Editor** (`ochazuke/widgets/input` full Vim modal editor with live non-destructive parse diagnostics).
  - **Split View (`V`)**: `ui.KindSplit` showing Visual Canvas & Raw Source side-by-side with live bidirectional sync.
  - **Universal Property Inspector (`E`)**: Ochazuke's single reusable `ui.KindOverlay` wrapping `ui.KindForm` — every property (`id`, `label`, `shape`, `class`, `childLink`, custom props) editable uniformly.
- **Full Oden CLI + Extension Parity (`cmd/o-mmd/`):**
  - `o-mmd [FILE]` (opens TUI — or starter C4 showcase diagram when no file given)
  - `o-mmd --smoke` (headless smoke test driving Visual nav, C4 zoom in/out, Raw mode edit, Split view, Property Inspector modal, and Undo/Redo)
  - Atomic CLI verbs: `node list|add|set|delete`, `edge list|connect|disconnect`, `zoom list|enter|nest|promote`, `export level|flatten|markdown|svg|png|html`, `render` (prints Unicode ASCII canvas to stdout!), `check` (validates file), `catalog` / `capabilities`.
