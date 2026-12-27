// Package ui is the Bubble Tea application: it owns per-host model state,
// routes keys and draws the panel grid.
package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/typ8seq/silicon-top/internal/mactop"
	"github.com/typ8seq/silicon-top/internal/model"
)

// Config is everything the UI needs from the command line.
type Config struct {
	Theme      Theme
	Thresholds model.Thresholds
	Window     time.Duration
	Interval   time.Duration
	Hosts      []string // display order; must match Source names
}

type expandMode int

const (
	expandNone expandMode = iota
	expandProcs
	expandTemps
)

type overlayMode int

const (
	overlayNone overlayMode = iota
	overlayInfo
	overlayHelp
)

// EventMsg wraps a sampler event for the Bubble Tea loop.
type EventMsg mactop.Event

type tickMsg time.Time

// App is the root tea.Model.
type App struct {
	cfg    Config
	events <-chan mactop.Event
	keys   KeyMap

	hosts  map[string]*model.Host
	order  []string
	active int

	width, height int
	focus         Panel
	expand        expandMode
	overlay       overlayMode

	filter     textinput.Model
	filtering  bool
	procSort   procSort
	procSel    int
	procOffset int
	procRows   int // rows visible at the last render, for paging

	now  time.Time
	quit bool
}

// New builds the application. events delivers sampler output; it is read
// from inside the Bubble Tea loop so model mutation stays single-threaded.
func New(cfg Config, events <-chan mactop.Event) *App {
	ti := textinput.New()
	ti.Prompt = ""
	ti.Placeholder = "command or pid"
	ti.CharLimit = 64
	a := &App{
		cfg:    cfg,
		events: events,
		keys:   DefaultKeyMap(),
		hosts:  make(map[string]*model.Host),
		filter: ti,
		now:    time.Now(),
	}
	for _, h := range cfg.Hosts {
		a.addHost(h)
	}
	return a
}

func (a *App) addHost(name string) *model.Host {
	if h, ok := a.hosts[name]; ok {
		return h
	}
	h := model.NewHost(name, a.cfg.Window, a.cfg.Interval)
	a.hosts[name] = h
	a.order = append(a.order, name)
	return h
}

func (a *App) host() *model.Host {
	if len(a.order) == 0 {
		return model.NewHost("-", a.cfg.Window, a.cfg.Interval)
	}
	return a.hosts[a.order[a.active]]
}

// Host returns the model for name (tests).
func (a *App) Host(name string) *model.Host { return a.hosts[name] }

func (a *App) waitEvent() tea.Cmd {
	if a.events == nil {
		return nil
	}
	return func() tea.Msg {
		ev, ok := <-a.events
		if !ok {
			return nil
		}
		return EventMsg(ev)
	}
}

func tick() tea.Cmd {
	return tea.Tick(2*time.Second, func(t time.Time) tea.Msg { return tickMsg(t) })
}

// Init implements tea.Model.
func (a *App) Init() tea.Cmd {
	return tea.Batch(a.waitEvent(), tick())
}

// Update implements tea.Model.
func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.width, a.height = msg.Width, msg.Height
		return a, nil
	case tickMsg:
		a.now = time.Time(msg)
		return a, tick()
	case EventMsg:
		ev := mactop.Event(msg)
		a.addHost(ev.Host).Apply(ev)
		if ev.Sample != nil {
			a.now = time.Now()
		}
		return a, a.waitEvent()
	case tea.KeyMsg:
		return a.handleKey(msg)
	}
	return a, nil
}

func (a *App) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := a.keys
	if a.filtering {
		switch {
		case key.Matches(msg, k.Esc):
			a.filter.SetValue("")
			a.filtering = false
			a.filter.Blur()
			return a, nil
		case msg.Type == tea.KeyEnter:
			a.filtering = false
			a.filter.Blur()
			return a, nil
		}
		var cmd tea.Cmd
		a.filter, cmd = a.filter.Update(msg)
		a.procSel, a.procOffset = 0, 0
		return a, cmd
	}

	switch {
	case key.Matches(msg, k.Quit):
		a.quit = true
		return a, tea.Quit
	case key.Matches(msg, k.Esc):
		a.overlay = overlayNone
		a.expand = expandNone
		a.filter.SetValue("")
	case key.Matches(msg, k.Help):
		a.toggleOverlay(overlayHelp)
	case key.Matches(msg, k.Info):
		a.toggleOverlay(overlayInfo)
	case key.Matches(msg, k.Procs):
		a.toggleExpand(expandProcs)
		a.focus = PanelProcs
	case key.Matches(msg, k.Temps):
		a.toggleExpand(expandTemps)
		a.focus = PanelTemps
	case key.Matches(msg, k.Filter):
		a.filtering = true
		a.overlay = overlayNone
		if a.expand != expandTemps {
			a.focus = PanelProcs
		}
		return a, a.filter.Focus()
	case key.Matches(msg, k.NextPanel):
		a.focus = (a.focus + 1) % panelCount
	case key.Matches(msg, k.PrevPanel):
		a.focus = (a.focus + panelCount - 1) % panelCount
	case key.Matches(msg, k.Sort):
		a.sortBy((a.procSort + 1) % sortCount)
	case key.Matches(msg, k.ByCPU):
		a.sortBy(sortCPU)
	case key.Matches(msg, k.ByMem):
		a.sortBy(sortMem)
	case key.Matches(msg, k.Up):
		a.moveProc(-1)
	case key.Matches(msg, k.Down):
		a.moveProc(1)
	case key.Matches(msg, k.PageUp):
		a.moveProc(-max(a.procRows, 1))
	case key.Matches(msg, k.PageDown):
		a.moveProc(max(a.procRows, 1))
	case key.Matches(msg, k.Top):
		a.moveProc(-1 << 20)
	case key.Matches(msg, k.Bottom):
		a.moveProc(1 << 20)
	case key.Matches(msg, k.NextHost):
		a.switchHost(a.active + 1)
	case key.Matches(msg, k.PrevHost):
		a.switchHost(a.active - 1)
	case key.Matches(msg, k.Host):
		a.switchHost(int(msg.String()[0] - '1'))
	}
	return a, nil
}

func (a *App) sortBy(s procSort) {
	a.procSort = s
	a.procSel, a.procOffset = 0, 0
}

// moveProc moves the process selection and shows it by focusing the list. The
// upper bound is applied at render time against the live list.
func (a *App) moveProc(d int) {
	a.focus = PanelProcs
	a.procSel = max(a.procSel+d, 0)
}

func (a *App) toggleOverlay(m overlayMode) {
	if a.overlay == m {
		a.overlay = overlayNone
	} else {
		a.overlay = m
	}
}

func (a *App) toggleExpand(m expandMode) {
	a.overlay = overlayNone
	if a.expand == m {
		a.expand = expandNone
	} else {
		a.expand = m
	}
}

func (a *App) switchHost(i int) {
	if len(a.order) == 0 {
		return
	}
	a.active = ((i % len(a.order)) + len(a.order)) % len(a.order)
	a.procSel, a.procOffset = 0, 0
}

// View implements tea.Model.
func (a *App) View() string {
	if a.width == 0 || a.height == 0 {
		return "loading…"
	}
	if a.quit {
		return ""
	}
	th := a.cfg.Theme
	h := a.host()
	w := a.width
	bodyH := a.height - 2

	var body string
	switch {
	case a.overlay == overlayHelp:
		body = a.box("Help", "", a.helpLines(w-4, bodyH-2), Rect{0, 0, w, bodyH}, true)
	case a.overlay == overlayInfo:
		body = a.box("Info · "+h.Name, "", a.infoLines(h, w-4, bodyH-2), Rect{0, 0, w, bodyH}, true)
	case a.expand == expandProcs:
		body = a.box(a.procTitle(h), "", a.procsLines(h, w-4, bodyH-2, true), Rect{0, 0, w, bodyH}, true)
	case a.expand == expandTemps:
		body = a.box("Temps", a.badge(h, "temps"), a.tempsExpandedLines(h, w-4, bodyH-2), Rect{0, 0, w, bodyH}, true)
	default:
		body = a.grid(h, w, bodyH)
	}
	_ = th
	return a.header(w) + "\n" + body + "\n" + a.footer(w)
}

func (a *App) procTitle(h *model.Host) string {
	t := "Processes · by " + a.procSort.String()
	if q := a.filter.Value(); q != "" {
		t += " · filter " + q
	}
	if n := len(h.Procs); n > 0 {
		t += fmt.Sprintf(" · %d total", n)
	}
	return t
}

// badge returns the alert marker for panel, if any.
func (a *App) badge(h *model.Host, panel string) string {
	worst := model.LevelNone
	for _, al := range h.Evaluate(a.cfg.Thresholds, a.now) {
		if al.Panel == panel {
			worst = max(worst, al.Level)
		}
	}
	switch worst {
	case model.LevelCrit:
		return a.cfg.Theme.Crit.Render("⚠")
	case model.LevelWarn:
		return a.cfg.Theme.Warn.Render("⚠")
	}
	return ""
}

func (a *App) grid(h *model.Host, w, bodyH int) string {
	cores := 10
	if h.Latest != nil {
		cores = len(h.Latest.CoreUsages)
	}
	g := Layout(w, bodyH, cores)
	render := func(p Panel) string {
		r := g[p]
		if r.Hidden() {
			return ""
		}
		iw, ih := r.W-4, r.H-2
		focused := a.focus == p
		var lines []string
		badge := ""
		switch p {
		case PanelCPU:
			lines = a.cpuLines(h, iw, ih)
		case PanelGPU:
			lines = a.gpuLines(h, iw, ih)
		case PanelPower:
			lines = a.powerLines(h, iw, ih)
		case PanelDRAM:
			lines = a.dramLines(h, iw, ih)
		case PanelMemory:
			lines = a.memoryLines(h, iw, ih)
			badge = a.badge(h, "memory")
		case PanelTemps:
			lines = a.tempsLines(h, iw, ih)
			badge = a.badge(h, "temps")
		case PanelFans:
			lines = a.fansLines(h, iw, ih)
			badge = a.badge(h, "fans")
		case PanelNet:
			lines = a.netLines(h, iw, ih)
		case PanelWiFi:
			lines = a.wifiLines(h, iw, ih)
		case PanelProcs:
			// Wide terminals show the biggest memory users next to the main list.
			if r.W >= splitProcsWidth && a.procSort != sortMem && a.filter.Value() == "" && !a.filtering {
				lw := r.W * 3 / 5
				left := a.box(a.procTitle(h), "", a.procsLines(h, lw-4, ih, focused), Rect{r.X, r.Y, lw, r.H}, focused)
				right := a.box("Top memory", "", a.topMemLines(h, r.W-lw-4, ih), Rect{r.X + lw, r.Y, r.W - lw, r.H}, false)
				return lipgloss.JoinHorizontal(lipgloss.Top, left, right)
			}
			lines = a.procsLines(h, iw, ih, focused)
			return a.box(a.procTitle(h), "", lines, r, focused)
		}
		return a.box(p.Title(), badge, lines, r, focused)
	}
	row := func(ps ...Panel) string {
		var parts []string
		for _, p := range ps {
			if s := render(p); s != "" {
				parts = append(parts, s)
			}
		}
		if len(parts) == 0 {
			return ""
		}
		return lipgloss.JoinHorizontal(lipgloss.Top, parts...)
	}
	var rows []string
	for _, r := range []string{
		row(PanelCPU, PanelGPU),
		row(PanelPower, PanelDRAM),
		row(PanelMemory, PanelTemps, PanelFans),
		row(PanelNet, PanelWiFi),
		row(PanelProcs),
	} {
		if r != "" {
			rows = append(rows, r)
		}
	}
	out := strings.Join(rows, "\n")
	// pad to bodyH so the footer stays pinned
	if n := strings.Count(out, "\n") + 1; n < bodyH {
		out += strings.Repeat("\n", bodyH-n)
	}
	return out
}

// Run starts the sources and the Bubble Tea program, blocking until quit.
func Run(ctx context.Context, cfg Config, sources []mactop.Source) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	events := make(chan mactop.Event, 256)
	for _, src := range sources {
		go src.Run(ctx, events)
	}
	app := New(cfg, events)
	p := tea.NewProgram(app, tea.WithAltScreen(), tea.WithContext(ctx))
	_, err := p.Run()
	return err
}
