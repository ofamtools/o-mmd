# Capture static README screenshots of o-mmd.
# Run from repo root: vhs docs/vhs/screenshots.tape

Output "assets/screenshots-tmp.gif"

Require o-mmd

Set Shell "bash"
Set Theme "TokyoNight"
Set FontSize 15
Set Width 1200
Set Height 640
Set Padding 16
Set WindowBar Colorful
Set Framerate 15
Set CursorBlink false

Hide
Type "o-mmd examples/c4-architecture.mmd"
Enter
Sleep 1.2s
Show

Sleep 1.0s
Screenshot assets/screenshot-visual.png

Type "l"
Sleep 600ms
Enter
Sleep 1.2s
Screenshot assets/screenshot-zoom.png

Type "V"
Sleep 1.2s
Screenshot assets/screenshot-split.png

Type "zt"
Sleep 1.2s
Screenshot assets/screenshot-outline.png

Escape
Sleep 600ms
Type "V"
Sleep 600ms
Type "E"
Sleep 1.2s
Screenshot assets/screenshot-inspector.png

Hide
Escape
Sleep 200ms
Type "q"
Sleep 200ms
