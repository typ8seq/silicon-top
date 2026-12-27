# Renders the main grid from the synthetic M4 fixture (no Mac needed).
# make vhs  →  docs/img/overview.gif + overview.png
Output docs/img/overview.gif

Set Shell "bash"
Set FontSize 13
Set Width 1480
Set Height 860
Set Theme "Catppuccin Mocha"
Set Padding 10
Set TypingSpeed 20ms

Hide
Type "./silicon-top --replay fixtures/synth-m4.ndjson --loop --interval 150ms"
Enter
Sleep 6s
Show

Sleep 2s
Screenshot docs/img/overview.png
Type "t"
Sleep 2s
Screenshot docs/img/temps.png
Type "t"
Sleep 1s
Type "i"
Sleep 2s
Screenshot docs/img/info.png
Type "i"
Sleep 1s
Type "q"
Sleep 500ms
