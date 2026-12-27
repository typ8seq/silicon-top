package ui

import (
	"sort"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// Theme is the set of styles panels draw with. Colours are grouped by role,
// not by panel, so a new theme is a dozen hex values.
type Theme struct {
	Name string

	Text   lipgloss.Style
	Dim    lipgloss.Style
	Title  lipgloss.Style
	Border lipgloss.Style
	Focus  lipgloss.Style // focused panel border
	Header lipgloss.Style
	Footer lipgloss.Style
	Key    lipgloss.Style
	Select lipgloss.Style

	Accent lipgloss.Style
	PCore  lipgloss.Style
	ECore  lipgloss.Style
	SCore  lipgloss.Style
	GPU    lipgloss.Style
	Mem    lipgloss.Style
	Swap   lipgloss.Style
	NetIn  lipgloss.Style
	NetOut lipgloss.Style
	Disk   lipgloss.Style
	Fan    lipgloss.Style
	Empty  lipgloss.Style

	Good lipgloss.Style
	Warn lipgloss.Style
	Crit lipgloss.Style

	// Power stack layers, bottom first: cpu, gpu, dram, ane, gpu_sram, other.
	Power []lipgloss.Style
}

type palette struct {
	text, dim, border, focus, accent, header string
	pcore, ecore, score, gpu, mem, swap      string
	netin, netout, disk, fan, empty          string
	good, warn, crit                         string
	power                                    [6]string
}

func (p palette) theme(name string) Theme {
	c := func(hex string) lipgloss.Style { return lipgloss.NewStyle().Foreground(lipgloss.Color(hex)) }
	th := Theme{
		Name:   name,
		Text:   c(p.text),
		Dim:    c(p.dim),
		Title:  c(p.accent).Bold(true),
		Border: c(p.border),
		Focus:  c(p.focus),
		Header: c(p.text).Background(lipgloss.Color(p.header)).Bold(true),
		Footer: c(p.dim),
		Key:    c(p.accent).Bold(true),
		Select: lipgloss.NewStyle().Background(lipgloss.Color(p.header)).Foreground(lipgloss.Color(p.text)),
		Accent: c(p.accent),
		PCore:  c(p.pcore),
		ECore:  c(p.ecore),
		SCore:  c(p.score),
		GPU:    c(p.gpu),
		Mem:    c(p.mem),
		Swap:   c(p.swap),
		NetIn:  c(p.netin),
		NetOut: c(p.netout),
		Disk:   c(p.disk),
		Fan:    c(p.fan),
		Empty:  c(p.empty),
		Good:   c(p.good),
		Warn:   c(p.warn).Bold(true),
		Crit:   c(p.crit).Bold(true),
	}
	for _, hex := range p.power {
		th.Power = append(th.Power, c(hex))
	}
	return th
}

var palettes = map[string]palette{
	"catppuccin-mocha": {
		text: "#cdd6f4", dim: "#6c7086", border: "#45475a", focus: "#cba6f7", accent: "#89b4fa", header: "#313244",
		pcore: "#f38ba8", ecore: "#a6e3a1", score: "#f9e2af", gpu: "#94e2d5", mem: "#89b4fa", swap: "#fab387",
		netin: "#a6e3a1", netout: "#f38ba8", disk: "#f9e2af", fan: "#74c7ec", empty: "#45475a",
		good: "#a6e3a1", warn: "#f9e2af", crit: "#f38ba8",
		power: [6]string{"#f38ba8", "#94e2d5", "#89b4fa", "#cba6f7", "#f5c2e7", "#6c7086"},
	},
	"dracula": {
		text: "#f8f8f2", dim: "#6272a4", border: "#44475a", focus: "#bd93f9", accent: "#8be9fd", header: "#44475a",
		pcore: "#ff5555", ecore: "#50fa7b", score: "#f1fa8c", gpu: "#8be9fd", mem: "#bd93f9", swap: "#ffb86c",
		netin: "#50fa7b", netout: "#ff79c6", disk: "#f1fa8c", fan: "#8be9fd", empty: "#44475a",
		good: "#50fa7b", warn: "#f1fa8c", crit: "#ff5555",
		power: [6]string{"#ff5555", "#8be9fd", "#bd93f9", "#ff79c6", "#ffb86c", "#6272a4"},
	},
	"nord": {
		text: "#eceff4", dim: "#4c566a", border: "#3b4252", focus: "#88c0d0", accent: "#81a1c1", header: "#3b4252",
		pcore: "#bf616a", ecore: "#a3be8c", score: "#ebcb8b", gpu: "#88c0d0", mem: "#81a1c1", swap: "#d08770",
		netin: "#a3be8c", netout: "#b48ead", disk: "#ebcb8b", fan: "#8fbcbb", empty: "#3b4252",
		good: "#a3be8c", warn: "#ebcb8b", crit: "#bf616a",
		power: [6]string{"#bf616a", "#88c0d0", "#81a1c1", "#b48ead", "#d08770", "#4c566a"},
	},
	"mono": {
		text: "15", dim: "8", border: "8", focus: "15", accent: "15", header: "0",
		pcore: "15", ecore: "7", score: "7", gpu: "15", mem: "15", swap: "7",
		netin: "15", netout: "7", disk: "15", fan: "15", empty: "8",
		good: "15", warn: "15", crit: "15",
		power: [6]string{"15", "7", "15", "7", "15", "8"},
	},
}

// DefaultTheme is used when --theme is not given.
const DefaultTheme = "catppuccin-mocha"

// LoadTheme returns the named theme, or false when unknown.
func LoadTheme(name string) (Theme, bool) {
	p, ok := palettes[strings.ToLower(name)]
	if !ok {
		return Theme{}, false
	}
	return p.theme(strings.ToLower(name)), true
}

// ThemeNames lists available themes.
func ThemeNames() []string {
	names := make([]string, 0, len(palettes))
	for n := range palettes {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// ForLevel picks the style for a severity.
func (t Theme) ForLevel(crit, warn bool) lipgloss.Style {
	switch {
	case crit:
		return t.Crit
	case warn:
		return t.Warn
	default:
		return t.Text
	}
}

// TempStyle colours a temperature against thresholds.
func (t Theme) TempStyle(c, warn, crit float64) lipgloss.Style {
	return t.ForLevel(c >= crit, c >= warn)
}

// LoadStyle colours a utilisation percentage.
func (t Theme) LoadStyle(pct float64) lipgloss.Style {
	switch {
	case pct >= 90:
		return t.Crit
	case pct >= 70:
		return t.Warn
	default:
		return t.Good
	}
}
