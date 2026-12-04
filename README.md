# `o-mmd` — Interactive Vim-Style Modal Mermaid & C4-Zoom Editor

An interactive terminal Mermaid editor and viewer built on **Ochazuke** and **Oden**, engineered strictly around OFAM's **data-first / blackbox**, **declarative**, and **layered separation** principles — with native **C4 hierarchical zoom-in / zoom-out** on any node.

---

## Quick Start

`o-mmd` is installed at `~/bin/o-mmd` (`v0.1.0`).

```sh
# Launch interactive TUI on the 3-level C4 Order Fulfillment example
o-mmd ~/proj/o-mmd/examples/c4-architecture.mmd

# Open the structured JSONC format (.ommd)
o-mmd ~/proj/o-mmd/examples/c4-architecture.ommd

# Launch with no arguments to explore the built-in 3-level C4 starter diagram
o-mmd

# Render Unicode C4 diagrams straight to stdout (root or any zoomed path)
o-mmd render ~/proj/o-mmd/examples/c4-architecture.mmd
o-mmd render ~/proj/o-mmd/examples/c4-architecture.mmd --path orders
o-mmd render ~/proj/o-mmd/examples/c4-architecture.mmd --path orders/intake

# Inspect hierarchy, validate, and export projections
o-mmd outline ~/proj/o-mmd/examples/c4-architecture.mmd --format table
o-mmd check ~/proj/o-mmd/examples/c4-architecture.mmd
o-mmd export ~/proj/o-mmd/examples/c4-architecture.mmd --kind level --path orders
o-mmd export ~/proj/o-mmd/examples/c4-architecture.mmd --kind flatten
o-mmd export ~/proj/o-mmd/examples/c4-architecture.mmd --kind markdown
```

---

## Dual Editing Modes & Vim Keybindings

Every keybinding lives in declarative JSONC ([`app/config/bindings.json`](app/config/bindings.json)), guarded by truthful read-only `Facts`.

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
| `e` / `E` | Open **Universal Property Inspector** overlay (all properties editable, including `id`, `shape`, `class`, `childLink`, and custom props) |
| `s` / `t` | Cycle node shape / C4 semantic class (`app` / `biz` / `dat`) |
| `D` / `T` | Cycle level flow direction (`TD`/`LR`/`BT`/`RL`) / theme (`c4-midnight`, `c4-paper`, presets) |
| `dd` / `x` | Delete selected node |
| `u` / `ctrl+r` | Unlimited Undo / Redo via immutable `ChangeSet` history |
| `W` / `ctrl+s` | Save diagram to disk |
| `X` | Open Export modal (`level`, `flatten`, `markdown`, `ommd`, `svg`, `png`, `html`) |
| `:` / `?` / `q` | Command Palette / Help overlay / Quit |

### Raw Source Editor Mode (`v`) & Split View (`V`)

| Key | Action |
| --- | --- |
| `v` (from Visual) | Switch to **Raw Source Mode** (`ochazuke/widgets/input` full Vim modal editor: `i`/`a`/`w`/`dw`/`ciw`/`dd`/`yy`/`p`/`u`/`.`/surround) |
| `V` | Toggle side-by-side **Split View** (`Visual Canvas | Raw Source`) with live bidirectional sync |
| `Tab` / `q` / `gv` (in Raw Normal) | Return to Visual Canvas Mode |
| Live Diagnostics | Half-typed syntax errors show line-numbered diagnostics without wiping the last valid Visual Canvas |

---

## `o-mmd` Architecture (Data-First, Four Strictly Separated Layers)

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

| Component | Purpose | Boundary Enforcement |
| --- | --- | --- |
| Pure Domain Model (`domain/`) | Immutable `Diagram`, `Level`, `Node`, `Edge`, `Group`, `BoundaryPort`, `History`, copy-on-write mutations | Stdlib only (`TestDependencyBoundaries`) |
| Spatial Canvas (`canvas/`) | Sugiyama layered layout (`TD`/`LR`/`BT`/`RL`), orthogonal routing, spatial `Neighbor`, ANSI `Render` | Zero Mermaid/C4 terms (`TestCanvasDomainPurity`) |
| Pluggable Codecs (`codec/`) | `.mmd` (`%% @zoom-begin`/`@zoom-file`/`@prop`), `.ommd` JSONC, flattened/markdown/`o-mermaid` exports | Imports only `domain/` + `ochazuke/config` |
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

## Live Progressive C4 Export Preview

Generated directly by `o-mmd export examples/c4-architecture.mmd --kind markdown`:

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
