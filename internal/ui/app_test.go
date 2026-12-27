package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/typ8seq/silicon-top/internal/mactop"
	"github.com/typ8seq/silicon-top/internal/model"
)

func loadFixture(t *testing.T, name string) []*mactop.Sample {
	t.Helper()
	f, err := os.Open(filepath.Join("..", "..", "fixtures", name))
	if err != nil {
		t.Skipf("fixture missing: %v", err)
	}
	defer f.Close()
	samples, bad, err := mactop.ReadAll(f)
	if err != nil || len(bad) != 0 || len(samples) == 0 {
		t.Fatalf("fixture: err=%v bad=%d n=%d", err, len(bad), len(samples))
	}
	return samples
}

func testConfig(hosts ...string) Config {
	th, _ := LoadTheme("mono")
	return Config{Theme: th, Thresholds: model.DefaultThresholds, Window: 60 * time.Second, Interval: time.Second, Hosts: hosts}
}

// feed pushes samples into the app with monotonically increasing timestamps.
func feed(a *App, host string, samples []*mactop.Sample, times int) {
	base := time.Date(2026, 10, 20, 1, 0, 0, 0, time.UTC)
	i := 0
	for range times {
		for _, s := range samples {
			c := *s
			ts := base.Add(time.Duration(i) * time.Second)
			c.Timestamp = ts.Format(time.RFC3339)
			c.Received = ts
			a.Update(EventMsg(mactop.Event{Host: host, Sample: &c}))
			i++
		}
	}
	a.now = base.Add(time.Duration(i) * time.Second)
}

func newApp(t *testing.T, w, h int, hosts ...string) *App {
	t.Helper()
	a := New(testConfig(hosts...), nil)
	a.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return a
}

func press(a *App, keys ...string) {
	for _, k := range keys {
		var msg tea.KeyMsg
		switch k {
		case "tab":
			msg = tea.KeyMsg{Type: tea.KeyTab}
		case "shift+tab":
			msg = tea.KeyMsg{Type: tea.KeyShiftTab}
		case "esc":
			msg = tea.KeyMsg{Type: tea.KeyEsc}
		case "enter":
			msg = tea.KeyMsg{Type: tea.KeyEnter}
		case "down":
			msg = tea.KeyMsg{Type: tea.KeyDown}
		default:
			msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
		}
		a.Update(msg)
	}
}

// checkFrame asserts every line is exactly w cells and there are exactly h lines.
func checkFrame(t *testing.T, name, view string, w, h int) {
	t.Helper()
	lines := strings.Split(view, "\n")
	if len(lines) != h {
		t.Errorf("%s: %d lines, want %d", name, len(lines), h)
	}
	for i, l := range lines {
		if got := ansi.StringWidth(l); got != w {
			t.Errorf("%s: line %d is %d cells wide, want %d: %q", name, i, got, w, l)
		}
	}
}

func dump(t *testing.T, name, view string) {
	t.Helper()
	dir := os.Getenv("SILICON_TOP_DUMP")
	if dir == "" {
		return
	}
	if err := os.WriteFile(filepath.Join(dir, name+".txt"), []byte(view), 0o644); err != nil {
		t.Logf("dump: %v", err)
	}
}

func TestViewBeforeSize(t *testing.T) {
	a := New(testConfig("mini"), nil)
	if a.View() != "loading…" {
		t.Errorf("View before size = %q", a.View())
	}
}

func TestGridRendersAt120x40(t *testing.T) {
	a := newApp(t, 120, 40, "mini")
	feed(a, "mini", loadFixture(t, "mactop-m4.ndjson"), 3)
	v := a.View()
	checkFrame(t, "120x40", v, 120, 40)
	dump(t, "grid-120x40", v)
	for _, want := range []string{"Apple M4 6E/4P · 10 GPU", "thermal Nominal", "AC Power", "P  4c", "E  6c", "E0", "P3", "total ", "rd ", "pressure", "P-Core", "Ambient", "Fan 0", "Wi-Fi", "802.11ax", "ffmpeg", "WindowServer", "● live", "12/61"} {
		if !strings.Contains(v, want) {
			t.Errorf("120x40 view missing %q", want)
		}
	}
	if strings.Contains(v, notAvailable) {
		t.Error("M4 fixture should populate every panel")
	}
}

func TestGridRendersAt80x24(t *testing.T) {
	a := newApp(t, 80, 24, "mini")
	feed(a, "mini", loadFixture(t, "mactop-m4.ndjson"), 1)
	v := a.View()
	checkFrame(t, "80x24", v, 80, 24)
	dump(t, "grid-80x24", v)
	if !strings.Contains(v, "ffmpeg") {
		t.Error("process list must survive the small layout")
	}
}

func TestTinyTerminalDoesNotPanic(t *testing.T) {
	for _, sz := range [][2]int{{10, 5}, {40, 12}, {60, 20}, {200, 60}} {
		a := newApp(t, sz[0], sz[1], "mini")
		feed(a, "mini", loadFixture(t, "mactop-m4.ndjson"), 1)
		v := a.View()
		if sz[0] >= 20 && sz[1] >= 8 {
			checkFrame(t, "size", v, sz[0], sz[1])
		}
	}
}

func TestWaitingState(t *testing.T) {
	a := newApp(t, 120, 40, "mini")
	a.Update(EventMsg(mactop.Event{Host: "mini", Status: "connecting"}))
	v := a.View()
	checkFrame(t, "waiting", v, 120, 40)
	if !strings.Contains(v, "waiting for first sample") || !strings.Contains(v, "connecting") {
		t.Error("waiting state not shown")
	}
	a.Update(EventMsg(mactop.Event{Host: "mini", Err: os.ErrNotExist}))
	if !strings.Contains(a.View(), "⚠") {
		t.Error("stream error should raise an alert badge in the header")
	}
}

func TestFocusExpandFilterOverlays(t *testing.T) {
	a := newApp(t, 120, 40, "mini")
	feed(a, "mini", loadFixture(t, "mactop-m4.ndjson"), 1)

	press(a, "tab")
	if a.focus != PanelGPU {
		t.Errorf("tab focus = %v", a.focus)
	}
	press(a, "shift+tab", "shift+tab")
	if a.focus != PanelProcs {
		t.Errorf("shift+tab wraps: focus = %v", a.focus)
	}

	press(a, "p")
	v := a.View()
	checkFrame(t, "procs", v, 120, 40)
	dump(t, "procs-expanded", v)
	if a.expand != expandProcs || strings.Contains(v, "DRAM bandwidth") {
		t.Error("p should expand processes over the grid")
	}
	press(a, "s")
	if !strings.Contains(a.View(), "by memory") {
		t.Error("s should cycle sort to memory")
	}
	press(a, "down", "down", "G")
	if a.procSel < 2 {
		t.Error("navigation keys ignored")
	}
	press(a, "p")
	if a.expand != expandNone {
		t.Error("p again should collapse")
	}

	press(a, "/")
	if !a.filtering {
		t.Fatal("/ should start filtering")
	}
	press(a, "c", "h", "r", "o", "m", "e", "enter")
	v = a.View()
	dump(t, "filter-chrome", v)
	if a.filtering || a.filter.Value() != "chrome" {
		t.Errorf("filter state: filtering=%v value=%q", a.filtering, a.filter.Value())
	}
	if strings.Contains(v, "ffmpeg") || !strings.Contains(v, "Google Chrome") {
		t.Error("filter not applied to process rows")
	}
	press(a, "esc")
	if a.filter.Value() != "" {
		t.Error("esc should clear the filter")
	}

	press(a, "t")
	v = a.View()
	checkFrame(t, "temps", v, 120, 40)
	dump(t, "temps-expanded", v)
	if !strings.Contains(v, "excluded from alerts") || !strings.Contains(v, "sensors") {
		t.Error("expanded temps should list all groups with sensor counts and the Ambient note")
	}
	press(a, "t")

	press(a, "i")
	v = a.View()
	checkFrame(t, "info", v, 120, 40)
	dump(t, "info", v)
	for _, want := range []string{"Macintosh HD", "Listening ports", "9101", "TB4 Bus 3", "RDMA", "Neural Engine"} {
		if !strings.Contains(v, want) {
			t.Errorf("info overlay missing %q", want)
		}
	}
	press(a, "?")
	v = a.View()
	checkFrame(t, "help", v, 120, 40)
	if !strings.Contains(v, "silicon-top keys") || !strings.Contains(v, ":9101") {
		t.Error("help overlay content")
	}
	press(a, "esc")
	if a.overlay != overlayNone {
		t.Error("esc should close overlays")
	}
}

func TestMultiHostSwitching(t *testing.T) {
	a := newApp(t, 120, 40, "mac-mini", "intel-mbp")
	feed(a, "mac-mini", loadFixture(t, "mactop-m4.ndjson"), 1)
	a.Update(EventMsg(mactop.Event{Host: "intel-mbp", Intel: true, Status: "intel · degraded (fallback probe)"}))
	feed(a, "intel-mbp", loadFixture(t, "intel-degraded.ndjson"), 1)

	v := a.View()
	if !strings.Contains(v, "mac-mini (1/2)") {
		t.Error("header should show host position")
	}
	press(a, "2")
	v = a.View()
	checkFrame(t, "intel", v, 120, 40)
	dump(t, "intel-degraded", v)
	if !strings.Contains(v, "intel-mbp (2/2)") || !strings.Contains(v, "intel · degraded") {
		t.Error("switching to the Intel host should flag degraded mode")
	}
	if !strings.Contains(v, notAvailable) {
		t.Error("SoC panels should show the not-available row on Intel")
	}
	if !strings.Contains(v, "launchd") && !strings.Contains(v, "WindowServer") {
		t.Error("processes should still render on Intel")
	}
	press(a, "]")
	if a.active != 0 {
		t.Error("] should wrap to the first host")
	}
	press(a, "[")
	if a.active != 1 {
		t.Error("[ should go back")
	}
	press(a, "9")
	if a.active != 0 {
		t.Error("out-of-range host number should wrap modulo host count")
	}
}

func TestQuit(t *testing.T) {
	a := newApp(t, 80, 24, "x")
	_, cmd := a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})
	if cmd == nil {
		t.Fatal("q should return tea.Quit")
	}
	if msg := cmd(); msg == nil {
		t.Error("quit cmd produced nil")
	}
}

func TestLayoutShrinks(t *testing.T) {
	g := Layout(120, 38, 10)
	if g[PanelNet].Hidden() || g[PanelProcs].H < 6 {
		t.Errorf("full layout wrong: %+v", g)
	}
	g = Layout(80, 22, 10)
	if !g[PanelNet].Hidden() {
		t.Error("net row should hide first on short terminals")
	}
	if g[PanelProcs].H < 4 {
		t.Errorf("procs too small: %+v", g[PanelProcs])
	}
	total := g[PanelCPU].H + g[PanelPower].H + g[PanelMemory].H + g[PanelNet].H + g[PanelProcs].H
	if total != 22 {
		t.Errorf("rows sum to %d, want 22", total)
	}
	if Layout(10, 5, 10) != (Grid{}) {
		t.Error("tiny layout should be empty")
	}
	g = Layout(200, 60, 24)
	if g[PanelCPU].H > 14 {
		t.Error("cpu row capped")
	}
}

func TestExtrasFullListAndNetwork(t *testing.T) {
	a := newApp(t, 170, 50, "mini")
	ex := &mactop.Extra{Net: &mactop.NetInfo{Default: "en1", Interfaces: []mactop.NetIf{{
		Name: "en1", IP: "192.168.1.20", Mask: "255.255.255.0", Gateway: "192.168.1.1", DHCP: "192.168.1.2", DNS: []string{"1.1.1.1", "9.9.9.9"},
	}}}}
	for i := range 300 {
		ex.Processes = append(ex.Processes, mactop.Process{PID: 200000 + i, Command: "idle", RSSKB: int64(i)})
	}
	ex.Processes[7].Command, ex.Processes[7].RSSKB = "memory-hog", 9<<20
	feed(a, "mini", loadFixture(t, "mactop-m4.ndjson"), 1)
	a.Host("mini").Apply(mactop.Event{Host: "mini", Extra: ex})

	v := a.View()
	checkFrame(t, "extras", v, 170, 50)
	for _, want := range []string{"192.168.1.20/24", "gateway 192.168.1.1", "DHCP 192.168.1.2", "DNS 1.1.1.1, 9.9.9.9", "Top memory", "memory-hog", " total"} {
		if !strings.Contains(v, want) {
			t.Errorf("missing %q", want)
		}
	}
	// The hog is idle, so it is only first when sorted by memory.
	press(a, "m")
	if v = a.View(); strings.Contains(v, "Top memory") || !strings.Contains(v, "by memory") || !strings.Contains(v, "memory-hog") {
		t.Error("m should sort the full-width list by memory")
	}
	press(a, "c", "p", "G")
	v = a.View()
	checkFrame(t, "extras-end", v, 170, 50)
	if n := strings.Count(v, "idle"); n < 30 {
		t.Errorf("the last page shows %d processes, want a full page", n)
	}
	if a.procSel < 299 {
		t.Errorf("G should reach the end of the full list, selection = %d", a.procSel)
	}
	a.Host("mini").Apply(mactop.Event{Host: "mini", Extra: &mactop.Extra{Processes: ex.Processes[:200]}})
	if n := strings.Count(a.View(), "idle"); n < 25 {
		t.Errorf("after the list shrank the page shows %d processes", n)
	}
	press(a, "esc", "i")
	if v = a.View(); !strings.Contains(v, "default route") {
		t.Error("info overlay should show network details")
	}
	for _, sz := range [][2]int{{120, 40}, {119, 39}, {80, 24}, {100, 38}, {200, 60}} {
		a.Update(tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
		press(a, "esc")
		checkFrame(t, "extras-size", a.View(), sz[0], sz[1])
	}
}
