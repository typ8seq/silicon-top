package ui

// Panel identifies one grid cell. The order is the tab-focus order.
type Panel int

// Panels in focus order.
const (
	PanelCPU Panel = iota
	PanelGPU
	PanelPower
	PanelDRAM
	PanelMemory
	PanelTemps
	PanelFans
	PanelNet
	PanelWiFi
	PanelProcs
	panelCount
)

var panelTitles = [...]string{"CPU", "GPU", "Power", "DRAM bandwidth", "Memory", "Temps", "Fans", "Net / Disk", "Wi-Fi", "Processes"}

// Title is the panel's box title.
func (p Panel) Title() string { return panelTitles[p] }

// Rect is a panel's screen area in cells. Zero height means hidden.
type Rect struct{ X, Y, W, H int }

// Hidden reports whether the panel is not drawn.
func (r Rect) Hidden() bool { return r.W <= 0 || r.H <= 0 }

// Grid holds the rect of every panel.
type Grid [panelCount]Rect

// Layout computes the grid for a body of width×height cells and a machine
// with cores CPU cores. Rows, top to bottom:
//
//	A: CPU | GPU
//	B: Power | DRAM
//	C: Memory | Temps | Fans
//	D: Net/Disk | Wi-Fi
//	E: Processes (takes the remainder)
//
// When the terminal is short, rows shrink in the order D, C, B, A and the
// process list keeps a minimum height so the tab order never points at an
// invisible panel without a visible reason.
func Layout(width, height, cores int) Grid {
	var g Grid
	if width < 20 || height < 8 {
		return g
	}
	coreRows := (cores + 1) / 2
	rowA := clampInt(2+2+coreRows, 7, 14) // border + cluster lines (E,P) + core rows
	if cores > 16 {
		rowA = clampInt(2+2+(cores+3)/4, 7, 14)
	}
	rowB, rowC, rowD, procMin := 7, 9, 6, 6

	shrink := func(total int) int { return rowA + rowB + rowC + rowD + procMin - total }
	if shrink(height) > 0 {
		rowD = 5
	}
	if shrink(height) > 0 {
		rowD = 0
	}
	if shrink(height) > 0 {
		rowC = 6
	}
	if shrink(height) > 0 {
		rowB = 5
	}
	if shrink(height) > 0 {
		rowA = max(7, rowA-(shrink(height)))
	}
	if shrink(height) > 0 {
		procMin = max(4, procMin-shrink(height))
	}
	if shrink(height) > 0 {
		rowC = 0
	}
	if shrink(height) > 0 {
		rowB = 0
	}
	procs := max(height-rowA-rowB-rowC-rowD, procMin)
	// Final fallback for very short terminals: CPU and processes share
	// whatever is left; processes go first if even that does not fit.
	if rowA+procs > height {
		procs = height - rowA
		if procs < 3 {
			procs = 0
			rowA = height
		}
	}

	left := width / 2
	right := width - left
	third := width / 3

	y := 0
	g[PanelCPU] = Rect{0, y, left, rowA}
	g[PanelGPU] = Rect{left, y, right, rowA}
	y += rowA
	g[PanelPower] = Rect{0, y, left, rowB}
	g[PanelDRAM] = Rect{left, y, right, rowB}
	y += rowB
	g[PanelMemory] = Rect{0, y, third, rowC}
	g[PanelTemps] = Rect{third, y, third, rowC}
	g[PanelFans] = Rect{2 * third, y, width - 2*third, rowC}
	y += rowC
	g[PanelNet] = Rect{0, y, left, rowD}
	g[PanelWiFi] = Rect{left, y, right, rowD}
	y += rowD
	g[PanelProcs] = Rect{0, y, width, procs}
	return g
}

func clampInt(v, lo, hi int) int {
	return max(lo, min(hi, v))
}
