package ui

import "github.com/charmbracelet/bubbles/key"

// KeyMap is the full key binding set.
type KeyMap struct {
	Quit      key.Binding
	NextPanel key.Binding
	PrevPanel key.Binding
	Procs     key.Binding
	Temps     key.Binding
	Filter    key.Binding
	Info      key.Binding
	Help      key.Binding
	NextHost  key.Binding
	PrevHost  key.Binding
	Host      key.Binding // 1-9
	Up        key.Binding
	Down      key.Binding
	Top       key.Binding
	Bottom    key.Binding
	PageUp    key.Binding
	PageDown  key.Binding
	Sort      key.Binding
	ByCPU     key.Binding
	ByMem     key.Binding
	Esc       key.Binding
}

// DefaultKeyMap returns the shipped bindings.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Quit:      key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q", "quit")),
		NextPanel: key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "next panel")),
		PrevPanel: key.NewBinding(key.WithKeys("shift+tab"), key.WithHelp("shift+tab", "prev panel")),
		Procs:     key.NewBinding(key.WithKeys("p"), key.WithHelp("p", "all processes")),
		Temps:     key.NewBinding(key.WithKeys("t"), key.WithHelp("t", "temps")),
		Filter:    key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "filter")),
		Info:      key.NewBinding(key.WithKeys("i"), key.WithHelp("i", "info")),
		Help:      key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "help")),
		NextHost:  key.NewBinding(key.WithKeys("]"), key.WithHelp("]", "next host")),
		PrevHost:  key.NewBinding(key.WithKeys("["), key.WithHelp("[", "prev host")),
		Host:      key.NewBinding(key.WithKeys("1", "2", "3", "4", "5", "6", "7", "8", "9"), key.WithHelp("1-9", "host")),
		Up:        key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑/k", "up")),
		Down:      key.NewBinding(key.WithKeys("down", "j"), key.WithHelp("↓/j", "down")),
		Top:       key.NewBinding(key.WithKeys("g", "home"), key.WithHelp("g", "top")),
		Bottom:    key.NewBinding(key.WithKeys("G", "end"), key.WithHelp("G", "bottom")),
		PageUp:    key.NewBinding(key.WithKeys("pgup", "ctrl+b"), key.WithHelp("pgup", "page up")),
		PageDown:  key.NewBinding(key.WithKeys("pgdown", "ctrl+f", " "), key.WithHelp("pgdn/space", "page down")),
		ByCPU:     key.NewBinding(key.WithKeys("c"), key.WithHelp("c", "by cpu")),
		ByMem:     key.NewBinding(key.WithKeys("m"), key.WithHelp("m", "by memory")),
		Sort:      key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "next process sort")),
		Esc:       key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "back")),
	}
}

// ShortHelp implements help.KeyMap.
func (k KeyMap) ShortHelp() []key.Binding {
	return []key.Binding{k.NextPanel, k.Procs, k.ByMem, k.Temps, k.Filter, k.Info, k.Host, k.Help, k.Quit}
}

// FullHelp implements help.KeyMap.
func (k KeyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.NextPanel, k.PrevPanel, k.Procs, k.Temps, k.Info, k.Help},
		{k.Filter, k.ByCPU, k.ByMem, k.Sort, k.Up, k.Down, k.PageUp, k.PageDown, k.Top, k.Bottom},
		{k.Host, k.NextHost, k.PrevHost, k.Esc, k.Quit},
	}
}
