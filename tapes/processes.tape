# Expanded process list, sort cycling and the / filter.
Output docs/img/processes.gif

Set Shell "bash"
Set FontSize 13
Set Width 1480
Set Height 860
Set Theme "Catppuccin Mocha"
Set Padding 10
Set TypingSpeed 40ms

Hide
Type "./silicon-top --replay fixtures/synth-m4.ndjson --loop --interval 150ms"
Enter
Sleep 4s
Show

Type "p"
Sleep 1500ms
Type "s"
Sleep 1500ms
Screenshot docs/img/processes.png
Type "/"
Sleep 300ms
Type "chrome"
Sleep 800ms
Enter
Sleep 1500ms
Screenshot docs/img/filter.png
Escape
Sleep 500ms
Type "q"
Sleep 500ms
