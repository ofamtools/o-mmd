<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/logo-animated-dark.svg">
    <img alt="o-mmd" src="assets/logo-animated-light.svg" width="280">
  </picture>
  <br>
  <a href="https://github.com/ofamtools/o-mmd/tags"><img alt="Latest tag" src="https://img.shields.io/github/v/tag/ofamtools/o-mmd"></a>
  <a href="https://pkg.go.dev/ofam.dev/o-mmd"><img alt="Go Reference" src="https://pkg.go.dev/badge/ofam.dev/o-mmd.svg"></a>
  <a href="go.mod"><img alt="Go version" src="https://img.shields.io/github/go-mod/go-version/ofamtools/o-mmd"></a>
  <a href="LICENSE"><img alt="License" src="https://img.shields.io/github/license/ofamtools/o-mmd"></a>
</p>

<p align="center">Interactive, Vim-style modal Mermaid &amp; C4-zoom diagram editor and viewer for the terminal, built on <strong>ochazuke</strong> and <strong>oden</strong>; reached in mtm as <code>mtm mmd</code>.</p>

<p align="center">
  <img alt="o-mmd interactive demo: spatial Vim navigation, C4 zoom-in with boundary ports, 3-level drill-down, side-by-side Split View, C4 Outline tree, and universal Property Inspector" src="assets/demo.gif" width="840">
</p>

`o-mmd` is an o-family diagramming tool designed strictly around **data-first / blackbox** value objects, **declarative** configuration, and **layered separation** (`domain/` → `canvas/` + `codec/` → `app/` + `cmd/o-mmd/`). Edit diagrams visually on a Unicode spatial canvas or directly in raw Mermaid/JSONC source with full Vim motions — and **zoom into any rectangle** to drill down through C4 architectural levels while keeping `.mmd` files 100% valid standard Mermaid.

- **ochazuke** owns the modal key engine, `ViewNode` renderer, `widgets/input` Vim editor, `widgets/tree` outline, `widgets/form`, and single reusable `ui.KindOverlay` modal.
- **oden** owns subcommand dispatch, help, and family discovery (`o mmd` / `mtm mmd`).
- **o-mermaid** *(optional)* handles SVG, PNG, and HTML export when installed on `PATH`.

---

## Screenshots

| Visual Canvas (Level 1 · System Context) | C4 Zoom-In + Boundary Ports (Level 2 · Containers) |
| :---: | :---: |
| ![Visual Canvas](assets/screenshot-visual.png) | ![C4 Zoom-In](assets/screenshot-zoom.png) |
| **Split View (Visual Canvas \| Live Raw Source)** | **Universal Property Inspector Overlay** |
| ![Split View](assets/screenshot-split.png) | ![Property Inspector](assets/screenshot-inspector.png) |

<p align="center">
  <img alt="3-pane C4 Workspace: C4 Outline Tree, Visual Canvas, and Live Raw Source" src="assets/screenshot-outline.png" width="840">
  <br>
  <em>Three-pane C4 workspace: hierarchical C4 Outline tree (<code>zt</code>), spatial Visual Canvas, and live Raw Source (<code>V</code>).</em>
</p>

---

## Install

Requires Go 1.26+.

```sh
go install ofam.dev/oden/cmd/o@latest       # oden's o: `o mmd` runs o-mmd
go install ofam.dev/o-mmd/cmd/o-mmd@latest
```

From a checkout:

```sh
GOWORK=off GOFLAGS=-trimpath go build -o ~/bin/o-mmd ./cmd/o-mmd
```

With `o-mmd` on `PATH`, run `o-mmd` directly, via `o mmd`, or inside Matomeru as `mtm mmd`.

---

## Quick Start

```sh
# Launch interactive TUI on the 3-level C4 Order Fulfillment sample (or omit FILE for built-in starter)
o-mmd examples/c4-architecture.mmd

# Open the structured JSONC (.ommd) format
o-mmd examples/c4-architecture.ommd

# Render Unicode C4 diagrams straight to stdout (root or any zoomed path)
o-mmd render examples/c4-architecture.mmd
o-mmd render examples/c4-architecture.mmd --path orders
o-mmd render examples/c4-architecture.mmd --path orders/intake

# Inspect hierarchy, validate, and export projections
o-mmd outline examples/c4-architecture.mmd --format table
o-mmd check examples/c4-architecture.mmd
o-mmd export examples/c4-architecture.mmd --kind level --path orders
o-mmd export examples/c4-architecture.mmd --kind flatten
o-mmd export examples/c4-architecture.mmd --kind markdown
o-mmd --smoke
```

---

## Dual Editing Modes & Vim Keybindings

Every mode, keybinding, theme token, and UI opt-out lives in embedded declarative JSONC ([`app/config/`](app/config/bindings.json)) guarded by truthful read-only `Facts`.

### Visual Canvas Mode (`normal`)

| Key | Action |
| --- | --- |
| `h` / `j` / `k` / `l` | Spatial focus navigation to nearest neighbor box |
| `H` / `J` / `K` / `L` | Pan canvas viewport |
| `alt+h` / `alt+j` / `alt+k` / `alt+l` | Nudge selected box manually (`offsetX` / `offsetY`) |
| `0` | Re-center viewport on selected node |
| `Enter` / `zi` | **C4 Zoom IN** to selected node's interior (auto-opens empty child graph on leaf nodes) |
| `Backspace` / `zo` / `-` | **C4 Zoom OUT** to parent level (re-selects parent container) |
| `gg` / `z0` | Jump back to Root overview |
| `zt` | Toggle **C4 Outline Tree** sidebar (`j`/`k` move, `h`/`l` fold, `Enter` jump) |
| `zp` / `zb` | Toggle Boundary Ports / Zoom Badges (`⊞ N`) |
| `a` / `o` | Add node (`o` also connects from selected node) |
| `c` | Enter **Connect Mode** (`h/j/k/l` pick target, `Enter` link, `Esc` cancel) |
| `C` | Cycle edge style (`arrow` → `dotted` → `thick` → `open` → `bidirectional`) |
| `i` | Quick inline label edit |
| `e` / `E` | Open **Universal Property Inspector** overlay (`id`, `label`, `shape`, `class`, `childLink`, custom props) |
| `s` / `t` | Cycle node shape / C4 semantic class (`app` / `biz` / `dat`) |
| `D` / `T` | Cycle level flow direction (`TD`/`LR`/`BT`/`RL`) / theme (`c4-midnight`, `c4-paper`, presets) |
| `dd` / `x` | Delete selected node |
| `u` / `ctrl+r` | Unlimited Undo / Redo via immutable `ChangeSet` history |
| `W` / `ctrl+s` | Save diagram to disk |
| `X` | Open Export modal (`level`, `flatten`, `markdown`, `ommd`, `svg`, `png`, `html`) |
| `:` | Command Palette: type to filter, `tab` to the arguments form, `enter` or `ctrl+s` to run |
| `?` | Bindings help: `/` to filter (`verb:`, `key:`, `mode:` …), `tab` for the match mode, `enter` to run a binding |
| `q` | Quit |

### Structured Source Editor (`v`)

Edits `.mmd` source line by line. Every slot a line can have is shown, empty ones as dim placeholders, and the selected slot is highlighted as a whole. Set `raw.structured` to `false`, or press `g r`, for classic Raw Vim. `.ommd` source always opens in classic Raw Vim.

| Key | Action |
| --- | --- |
| `r` `(` `s` `d` `c` `u` `0` `x` (blank line) | Add a box: rect, rounded, stadium, diamond, cylinder, subroutine, circle, hexagon |
| `e` `g` `H` `D` `C` `P` `Z` `#` (blank line) | Add an edge, group (with `end`), header, direction, classDef, `@prop`, `@zoom` (with its end) or comment |
| `p` / `Enter` | Pick from every line type (blank line) or every choice of a coded slot |
| `a` / `space` (blank line) | Add a box with its shape selected, ready to cycle |
| `h` / `l`, `tab` / `shift+tab` | Previous / next slot |
| A code on a coded slot | Shapes `r o s d c u ci x`, edges `a d t o b` or the operator, classes `a b t -`, node IDs. `enter` or `tab` commits a prefix |
| `space` / `+` / `ctrl+n`, `-` / `ctrl+p` | Cycle a coded slot (a slot's own codes win: use `ctrl+p` on edges and classes) |
| Typing on a text slot | Replaces the text, except for keys bound to a command (`structured.selectReplace`). After adding a line every key types, until `esc` |
| `i` / `Enter` on a text slot | Edit the text; `enter` or `tab` commits, `esc` keeps it and selects the slot |
| `x` / `backspace` | Clear an optional slot (`x` on a required slot deletes the line) |
| `j` / `k`, `J` / `K`, `o` / `O`, `dd` | Move between lines, move the line, open a line, delete the line |
| `u` (not on a blank line) / `ctrl+z`, `ctrl+r` | Undo / Redo |
| `q` / `g v` / `esc` | Return to Visual Canvas Mode |

### Classic Raw Source Mode (`g r`) & Split View (`V`)

| Key | Action |
| --- | --- |
| `g r` (from the structured editor) | Switch to **Raw Source Mode** (`ochazuke/widgets/input` full Vim modal editor: `i`/`a`/`w`/`dw`/`ciw`/`dd`/`yy`/`p`/`u`/`.`/surround) |
| `V` | Toggle side-by-side **Split View** (`Visual Canvas \| Raw Source`) with live bidirectional sync |
| `Tab` / `q` / `gv` (in Raw Normal) | Return to Visual Canvas Mode |
| Live Diagnostics | Half-typed syntax errors show line-numbered diagnostics without wiping the last valid Visual Canvas |

---

## Architecture (Data-First, Four Strictly Separated Layers)

```mermaid
flowchart LR
    L1["Application Logic (fixed mechanics that rarely change)"]
    L2["Business Logic (dynamic rules, registries & configs)"]
    L3(["Data (immutable snapshots & value objects)"])

    classDef app fill:#1e3a8a,stroke:#60a5fa,stroke-width:2px,color:#ffffff
    classDef biz fill:#fef3c7,stroke:#d97706,stroke-width:2px,stroke-dasharray:5 5,color:#78350f
    classDef dat fill:#ecfdf5,stroke:#10b981,stroke-width:2px,color:#064e3b
    class L1 app
    class L2 biz
    class L3 dat
```

```mermaid
flowchart TD
    Files(["Diagram Files (.mmd / .ommd)"])
    Codec["Format Codecs (Parse & Encode)"]
    ParseRes(["Parse Result & Diagnostics"])
    Registries["Declarative Registries (Shapes, Edges, C4 Classes)"]
    Domain["Pure Domain Model (Zoom Levels, Ports, Atomic Mutations)"]
    LevelSnap(["Immutable Level & Boundary Ports"])
    Presenter["Pure Presenter (Project Canvas, Outline, Forms & Facts)"]
    GenericGraph(["Generic 2D Graph & ViewNode Tree"])
    Canvas["Spatial Layout & Unicode Renderer (Domain-Agnostic)"]
    Frame(["Clipped ANSI Frame"])
    Bindings["Declarative Modes, Bindings, Themes & Settings"]
    Shell["Ochazuke TUI & Oden CLI Shell"]

    Files --> Codec --> ParseRes --> Domain
    Registries --> Domain
    Domain --> LevelSnap --> Presenter --> GenericGraph
    GenericGraph --> Canvas --> Frame --> Shell
    GenericGraph --> Shell
    Bindings --> Shell
    Shell --> Domain
    Domain --> Codec

    classDef app fill:#1e3a8a,stroke:#60a5fa,stroke-width:2px,color:#ffffff
    classDef biz fill:#fef3c7,stroke:#d97706,stroke-width:2px,stroke-dasharray:5 5,color:#78350f
    classDef dat fill:#ecfdf5,stroke:#10b981,stroke-width:2px,color:#064e3b
    class Codec,Domain,Presenter,Canvas,Shell app
    class Registries,Bindings biz
    class Files,ParseRes,LevelSnap,GenericGraph,Frame dat
```

### 1. Business Logic & Declarative Data

| Component | Purpose | Location |
| --- | --- | --- |
| Domain Registries | Node shapes, edge arrows, dialects, and C4 `app`/`biz`/`dat` presets loaded from JSON | `domain/data/*.json` |
| Modes & Bindings | Stackless Vim modes (`normal`, `raw`, `connect`, `modal`) and `when`-guarded key rows | `app/config/modes.json`, `app/config/bindings.json` |
| Themes & Settings | C4 semantic tones (`c4-midnight`, `c4-paper`) and opt-out UI toggles | `app/config/themes.json`, `app/config/settings.json` |
| Canvas Glyphs | Unicode frame borders, arrow styles, and junction bitmask table | `canvas/frames.json` |

### 2. Application Logic & Core Engines

| Component | Purpose | Mechanical Guardrails (`hygiene_test.go`) |
| --- | --- | --- |
| Pure Domain Model (`domain/`) | Immutable `Diagram`, `Level`, `Node`, `Edge`, `Group`, `BoundaryPort`, `History`, copy-on-write mutations | Stdlib only (`TestDependencyBoundaries`) + compile-time `contract_test.go` |
| Spatial Canvas (`canvas/`) | Sugiyama layered layout (`TD`/`LR`/`BT`/`RL`), orthogonal routing, spatial `Neighbor`, ANSI `Render` | Zero Mermaid/C4 vocabulary (`TestCanvasDomainPurity`) + `contract_test.go` |
| Pluggable Codecs (`codec/`) | `.mmd` (`%% @zoom-begin`/`@zoom-file`/`@prop`), `.ommd` JSONC, flattened/markdown/`o-mermaid` exports | Imports only `domain/` + `ochazuke/config` + `contract_test.go` |
| Ochazuke Shell & CLI (`app/`, `cmd/o-mmd/`) | Pure `ViewNode` presenter, single reusable `ui.KindOverlay` modal, Vim `widgets/input`, Oden CLI verbs | `TestNoCustomModals`, `TestConfigInvariants`, `TestModalIsolationInvariant` |

---

## C4 Hierarchical Zoom Format (`.mmd` & `.ommd`)

Standard `.mmd` files remain **100% valid Mermaid** in GitHub, Obsidian, and `o-mermaid`. Nested C4 child graphs live inside structured `%%` comment directives (or linked external files via `%% @zoom-file nodeID ./child.mmd`):

```mermaid
flowchart LR
  shop["Storefront"]:::app
  orders["Order Fulfillment"]:::biz
  warehouse["Warehouse"]:::app
  receipts(["Receipt Archive"]):::dat
  shop -->|submit order| orders
  orders ==>|request shipment| warehouse
  orders -.->|save receipt| receipts

  %% @zoom-begin orders
  %% flowchart LR
  %%   request(["Order Request"]):::dat
  %%   intake["Order Intake"]:::app
  %%   dispatch["Dispatch Rules"]:::biz
  %%   request -->|raw order| intake
  %%   intake -->|validated order| dispatch
  %% @zoom-end orders
```

When you zoom **into** `Order Fulfillment` (`Enter`), `o-mmd` derives **Boundary Ports** from the parent level (`Storefront ──▶ submit order`, `request shipment ──▶ Warehouse`, `save receipt ──▶ Receipt Archive`) so you never lose architectural context.

---

## Progressive C4 Export Preview

Generated directly by `o-mmd export examples/c4-architecture.mmd --kind markdown`:

<details>
<summary><strong>Expand all 3 progressive Mermaid C4 levels</strong></summary>

### Level 1: Root (System Context)

```mermaid
flowchart LR
  shop[Storefront]:::app
  orders["Order Fulfillment"]:::biz
  warehouse[Warehouse]:::app
  receipts(["Receipt Archive"]):::dat
  shop -->|submit order| orders
  orders ==>|request shipment| warehouse
  orders -.->|save receipt| receipts
  classDef app fill:#1e3a8a,stroke:#38bdf8,stroke-width:2px,color:#ffffff
  classDef biz fill:#92400e,stroke:#f59e0b,stroke-width:2px,color:#fef3c7
  classDef dat fill:#065f46,stroke:#34d399,stroke-width:2px,color:#d1fae5
```

### Level 2: Root / Order Fulfillment (Containers)

```mermaid
flowchart LR
  request(["Order Request"]):::dat
  subgraph processing ["Order Processing"]
    intake["Order Intake"]:::app
    dispatch["Dispatch Rules"]:::biz
  end
  ledger(["Order Ledger"]):::dat
  publisher["Receipt Publisher"]:::app
  request -->|raw order| intake
  intake -->|validated order| dispatch
  dispatch -.->|record| ledger
  ledger -->|order event| publisher
  publisher -.->|record receipt| ledger
  classDef app fill:#1e3a8a,stroke:#38bdf8,stroke-width:2px,color:#ffffff
  classDef biz fill:#92400e,stroke:#f59e0b,stroke-width:2px,color:#fef3c7
  classDef dat fill:#065f46,stroke:#34d399,stroke-width:2px,color:#d1fae5
```

### Level 3: Root / Order Fulfillment / Order Intake (Components)

```mermaid
flowchart TD
  decode["Decode Request"]:::app
  check["Check Order Rules"]:::biz
  snapshot(["Validated Order"]):::dat
  decode -->|parsed order| check
  check -->|accept| snapshot
  classDef app fill:#1e3a8a,stroke:#38bdf8,stroke-width:2px,color:#ffffff
  classDef biz fill:#92400e,stroke:#f59e0b,stroke-width:2px,color:#fef3c7
  classDef dat fill:#065f46,stroke:#34d399,stroke-width:2px,color:#d1fae5
```

</details>

---

## Atomic CLI Reference

Every TUI action has CLI parity over the exact same `domain/` + `codec/` + `canvas/` blackbox APIs:

```sh
o-mmd node list FILE [--path orders] [--format table]
o-mmd node add FILE --id cache --label "Redis Cache" --shape cylinder --class dat [--path orders]
o-mmd node set FILE --id cache --key label --value "Order Cache"
o-mmd edge connect FILE --from intake --to cache --label "lookup" --kind dotted --path orders
o-mmd zoom open FILE --id dispatch --path orders
o-mmd zoom nest FILE --target orders --nodes "a,b"
o-mmd zoom promote FILE --id dispatch --path orders
o-mmd export FILE --kind svg --theme tokyo-night --output ./out.svg   # delegates to o-mermaid
```

## Verification & Regenerating Assets

```sh
GOWORK=off GOFLAGS=-trimpath go test -race ./...
GOWORK=off GOFLAGS=-trimpath go vet ./...
o-mmd --smoke
python3 docs/logo/build.py     # regenerate SVG icon & wordmark set
vhs docs/vhs/demo.tape         # regenerate assets/demo.gif
```
