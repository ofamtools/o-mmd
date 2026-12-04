#!/usr/bin/env python3
"""Generate the o-mmd OFAM brand icon and wordmark SVG set.

Follows the ~/hub/o-plans/icons/build.py family system:
- 128x128 rounded tile (rx 28) in a deep midnight-cobalt tint (#0f1c2e)
- Flat geometric C4 zoom mark: outer container frame + emerald data flow +
  nested sky-blue & amber sub-nodes representing C4 drill-down architecture
- Shared OFAM rounded stroke wordmark ("o-mmd", stroke-width 11, gap 15)
- Accessible CSS animations wrapped in @media (prefers-reduced-motion: no-preference)
"""
import pathlib

REPO = pathlib.Path(__file__).resolve().parents[2]
ASSETS = REPO / "assets"
PLANS_ICONS = pathlib.Path.home() / "hub/o-plans/icons/o-mmd"

# Palette — distinct from o-mermaid (violet/teal), o-ai (indigo), o-proj (teal), oden (amber)
PAL_DARK = {
    "tile": "#0f1c2e",
    "frame": "#38bdf8",      # C4 Application Logic (sky)
    "frame_bg": "#172a45",
    "biz": "#f59e0b",        # C4 Business Logic (amber)
    "biz_light": "#fde68a",
    "dat": "#34d399",        # C4 Data flow (emerald)
    "app_node": "#60a5fa",
    "ink": "#e8f2ff",
}

PAL_LIGHT = {
    "tile": "#0f1c2e",
    "frame": "#0284c7",
    "frame_bg": "#e0f2fe",
    "biz": "#d97706",
    "biz_light": "#fef3c7",
    "dat": "#059669",
    "app_node": "#2563eb",
    "ink": "#0f1c2e",
}

# Shared OFAM wordmark glyph table (matches ~/hub/o-plans/icons/build.py & o-mermaid/assets/)
STROKE = 11
GAP = 15


def _f(v):
    s = f"{v:.1f}"
    return s[:-2] if s.endswith(".0") else s


GLYPHS = {
    "o": (40, lambda x: f"M{_f(x+20)} 44a20 20 0 1 0 0.01 0"),
    "-": (16, lambda x: f"M{_f(x)} 64h16"),
    "m": (52, lambda x: f"M{_f(x)} 44V84M{_f(x)} 57a13 13 0 0 1 26 0V84M{_f(x+26)} 57a13 13 0 0 1 26 0V84"),
    "d": (40, lambda x: f"M{_f(x+20)} 44a20 20 0 1 0 0.01 0M{_f(x+40)} 18V84"),
}


def wordmark_path(text, start):
    x, parts = start, []
    for ch in text:
        w, fn = GLYPHS[ch]
        parts.append(fn(x))
        x += w + GAP
    return "".join(parts), x - GAP


def mark_svg(p, animated=False, cls_prefix="ommd"):
    """88x88 mark drawn in local coordinates [0..88, 0..88].

    Visual metaphor: a composite C4 rectangle with incoming/outgoing emerald
    boundary ports and a zoomed-in interior (sky-blue logic node -> amber rule
    node) plus corner zoom brackets.
    """
    R = 'stroke-linecap="round" stroke-linejoin="round"'
    inner_group_open = f'<g class="{cls_prefix}-inner">' if animated else "<g>"
    flow_in_cls = f' class="{cls_prefix}-flow"' if animated else ""
    return (
        # Incoming & outgoing emerald boundary port flows
        f'<path{flow_in_cls} d="M2 44H16M72 44H86M79 38L86 44L79 50" fill="none" stroke="{p["dat"]}" stroke-width="6.5" {R}/>'
        f'<circle cx="4" cy="44" r="4.5" fill="{p["dat"]}"/>'
        # Outer composite C4 container frame
        f'<rect x="16" y="14" width="56" height="60" rx="13" fill="{p["frame_bg"]}" stroke="{p["frame"]}" stroke-width="6"/>'
        # Subtle C4 double-frame zoom corner notches (top-right zoom cue)
        f'<path d="M56 22H64V30" fill="none" stroke="{p["dat"]}" stroke-width="3.5" {R}/>'
        # Inner zoomed sub-nodes (Application Logic -> Business Logic)
        + inner_group_open
        + f'<rect x="26" y="27" width="18" height="14" rx="4" fill="{p["app_node"]}"/>'
        + f'<path d="M35 41V52H44" fill="none" stroke="{p["dat"]}" stroke-width="4" {R}/>'
        + f'<rect x="44" y="46" width="20" height="15" rx="4" fill="{p["biz"]}"/>'
        + f'<path class="ko" d="M49 53.5H59" fill="none" stroke="{p["biz_light"]}" stroke-width="3" {R}/>'
        + "</g>"
    )


def anim_style(cls_prefix="ommd"):
    return (
        f"<style>"
        f".{cls_prefix}-inner{{transform-box:fill-box;transform-origin:50% 50%}}"
        f"@media (prefers-reduced-motion: no-preference){{"
        f".{cls_prefix}-inner{{animation:{cls_prefix}-zoom 3.4s cubic-bezier(.4,0,.2,1) infinite}}"
        f".{cls_prefix}-flow{{animation:{cls_prefix}-pulse 3.4s ease-in-out infinite}}"
        f"@keyframes {cls_prefix}-zoom{{"
        f"0%,100%{{transform:scale(1)}}"
        f"25%,45%{{transform:scale(1.13)}}"
        f"65%{{transform:scale(1)}}"
        f"}}"
        f"@keyframes {cls_prefix}-pulse{{"
        f"0%,100%{{opacity:1}}"
        f"35%{{opacity:.72}}"
        f"}}"
        f"}}"
        f"</style>"
    )


def build_icon(animated=False):
    style = anim_style("ommdI") + "\n" if animated else ""
    body = mark_svg(PAL_DARK, animated=animated, cls_prefix="ommdI")
    return (
        f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 128 128" width="128" height="128" role="img" aria-label="o-mmd">\n'
        f"<title>o-mmd</title>\n"
        f"{style}"
        f'<rect width="128" height="128" rx="28" fill="{PAL_DARK["tile"]}"/>\n'
        f'<g transform="translate(20 20)">{body}</g>\n'
        f"</svg>\n"
    )


def build_logo(theme="dark", animated=False):
    p = PAL_DARK if theme == "dark" else PAL_LIGHT
    prefix = "ommdAD" if theme == "dark" else "ommdAL"
    style = anim_style(prefix) + "\n" if animated else ""
    body = mark_svg(p, animated=animated, cls_prefix=prefix)
    # Match o-mermaid lockup proportions: mark at (2, 12), wordmark starting at x=112
    path_d, right = wordmark_path("o-mmd", 112)
    w = int(right + STROKE / 2 + 8)
    return (
        f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {w} 112" width="{w}" height="112" role="img" aria-label="o-mmd">\n'
        f"<title>o-mmd</title>\n"
        f"{style}"
        f'<g transform="translate(4 12)">{body}</g>\n'
        f'<path d="{path_d}" fill="none" stroke="{p["ink"]}" stroke-width="{STROKE}" stroke-linecap="round" stroke-linejoin="round"/>\n'
        f"</svg>\n"
    )


def main():
    ASSETS.mkdir(parents=True, exist_ok=True)
    PLANS_ICONS.mkdir(parents=True, exist_ok=True)

    outputs = {
        "icon.svg": build_icon(animated=False),
        "icon-animated.svg": build_icon(animated=True),
        "logo-dark.svg": build_logo("dark", animated=False),
        "logo-light.svg": build_logo("light", animated=False),
        "logo-animated-dark.svg": build_logo("dark", animated=True),
        "logo-animated-light.svg": build_logo("light", animated=True),
    }

    for name, content in outputs.items():
        (ASSETS / name).write_text(content)
        (PLANS_ICONS / name).write_text(content)
        print(f"wrote {ASSETS / name}")


if __name__ == "__main__":
    main()
