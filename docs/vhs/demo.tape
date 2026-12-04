# Record the interactive README demo GIF of o-mmd.
# Run from repo root: vhs docs/vhs/demo.tape

Output assets/demo.gif

Require o-mmd

Set Shell "bash"
Set Theme "TokyoNight"
Set FontSize 15
Set Width 1200
Set Height 640
Set Padding 16
Set WindowBar Colorful
Set Framerate 18
Set TypingSpeed 70ms
Set CursorBlink false

Hide
Type "o-mmd examples/c4-architecture.mmd"
Enter
Sleep 1.2s
Show

# Level 1: System Context overview
Sleep 1.3s

# Spatial Vim nav to Order Fulfillment (composite box)
Type "l"
Sleep 900ms

# C4 Zoom IN -> Level 2: Order Fulfillment interior + Boundary Ports
Enter
Sleep 1.8s

# Spatial nav to Order Intake (composite container) and zoom deeper -> Level 3!
Type "l"
Sleep 700ms
Enter
Sleep 1.8s

# Zoom OUT -> back to Level 2
Backspace
Sleep 1.0s

# Toggle Split View (Visual Canvas | Raw Source Vim Editor)
Type "V"
Sleep 1.8s

# Toggle C4 Outline sidebar alongside Split View
Type "zt"
Sleep 1.5s

# Jump back to Visual Canvas and open Universal Property Inspector
Escape
Sleep 400ms
Type "V"
Sleep 500ms
Type "E"
Sleep 1.8s

Hide
Escape
Sleep 200ms
Type "q"
Sleep 200ms
