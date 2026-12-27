# Degraded mode: what an Intel host looks like (fallback probe output).
Output docs/img/intel.gif

Set Shell "bash"
Set FontSize 13
Set Width 1480
Set Height 860
Set Theme "Catppuccin Mocha"
Set Padding 10

Hide
Type "./silicon-top --replay fixtures/intel-degraded.ndjson --loop --interval 300ms"
Enter
Sleep 4s
Show

Sleep 1s
Screenshot docs/img/intel.png
Type "q"
Sleep 500ms
