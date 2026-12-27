// Package model holds per-host state derived from mactop samples: the latest
// sample, capability flags, the ring-buffered series registry and alert
// evaluation. It knows nothing about rendering.
package model

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/typ8seq/silicon-top/internal/mactop"
	"github.com/typ8seq/silicon-top/internal/ring"
)

// Caps records which panels a host can populate. Missing capabilities make
// panels render a one-line "not available" row rather than disappear, so
// the layout is stable when switching between hosts.
type Caps struct {
	SoC       bool // soc_metrics carries real data (power, temps, bandwidth)
	Clusters  bool // ecpu/pcpu cluster arrays present
	GPU       bool
	Fans      bool
	Temps     bool
	Battery   bool
	WiFi      bool
	TB        bool
	Processes bool
	Intel     bool // data comes from the Intel fallback probe
}

// CapsOf derives capabilities from one sample.
func CapsOf(s *mactop.Sample, intel bool) Caps {
	soc := s.Soc.TotalPower > 0 || s.Soc.CPUPower > 0 || s.Soc.DRAMBWCombined > 0 || s.Soc.EClusterFreqMHz > 0 || s.Soc.PClusterFreqMHz > 0
	return Caps{
		SoC:       soc,
		Clusters:  len(s.ECPUUsage) == 2 && s.ECPUUsage[0] > 0,
		GPU:       s.GPUMetrics.FreqMHz > 0 || s.SystemInfo.GPUCoreCount > 0,
		Fans:      len(s.Fans) > 0,
		Temps:     len(s.Temperatures) > 0,
		Battery:   s.Battery != nil && s.Battery.Present,
		WiFi:      s.NetworkLinks.WiFi != nil,
		TB:        s.Thunderbolt != nil && len(s.Thunderbolt.Buses) > 0,
		Processes: len(s.Processes) > 0,
		Intel:     intel || (!soc && s.SystemInfo.ECoreCount == 0),
	}
}

// Registry maps dotted series keys to ring buffers.
type Registry struct {
	capacity int
	m        map[string]*ring.Series
}

// NewRegistry returns a registry whose series hold capacity points.
func NewRegistry(capacity int) *Registry {
	return &Registry{capacity: max(capacity, 2), m: make(map[string]*ring.Series)}
}

// Get returns the series for key, creating it if needed.
func (r *Registry) Get(key string) *ring.Series {
	s, ok := r.m[key]
	if !ok {
		s = ring.NewSeries(r.capacity)
		r.m[key] = s
	}
	return s
}

// Has reports whether key exists.
func (r *Registry) Has(key string) bool {
	_, ok := r.m[key]
	return ok
}

// Add appends (t, v) to key.
func (r *Registry) Add(key string, t time.Time, v float64) {
	r.Get(key).Add(t, v)
}

// Keys returns all keys, sorted.
func (r *Registry) Keys() []string {
	keys := make([]string, 0, len(r.m))
	for k := range r.m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// Capacity is the per-series capacity.
func (r *Registry) Capacity() int { return r.capacity }

// Host is everything the UI knows about one monitored machine.
type Host struct {
	Name     string
	Latest   *mactop.Sample
	Procs    []mactop.Process // every process when extras are available, else mactop's top 20
	Net      *mactop.NetInfo  // nil until extras arrive
	Caps     Caps
	Series   *Registry
	Interval time.Duration

	Version    string
	Status     string
	LastErr    error
	LastErrAt  time.Time
	Intel      bool
	Samples    int
	BadLines   int
	LastSample time.Time

	fanMaxSince map[int]time.Time
	allProcs    []mactop.Process
	extraAt     time.Time
}

// NewHost returns an empty host with series sized for window/interval.
func NewHost(name string, window, interval time.Duration) *Host {
	if interval <= 0 {
		interval = time.Second
	}
	capacity := int(window/interval) + 1
	return &Host{
		Name:        name,
		Series:      NewRegistry(capacity),
		Interval:    interval,
		Status:      "waiting",
		fanMaxSince: make(map[int]time.Time),
	}
}

// Apply ingests an event.
func (h *Host) Apply(ev mactop.Event) {
	if ev.Version != "" {
		h.Version = ev.Version
	}
	if ev.Intel {
		h.Intel = true
	}
	if ev.Status != "" {
		h.Status = ev.Status
	}
	if ev.Err != nil {
		if ev.BadLine {
			h.BadLines++
		} else {
			h.LastErr = ev.Err
			h.LastErrAt = time.Now()
		}
	}
	if ev.Extra != nil {
		h.applyExtra(ev.Extra, time.Now())
	}
	if ev.Sample != nil {
		h.ingest(ev.Sample)
	}
}

// extraMaxAge is how long the full process list is trusted once the script
// that produces it goes quiet.
const extraMaxAge = 15 * time.Second

func (h *Host) applyExtra(ex *mactop.Extra, now time.Time) {
	h.allProcs, h.extraAt = ex.Processes, now
	if ex.Net != nil {
		h.Net = ex.Net
	}
	h.mergeProcs()
}

func (h *Host) mergeProcs() {
	if h.Latest != nil {
		h.Procs = mactop.MergeProcesses(h.allProcs, h.Latest.Processes)
	}
}

func (h *Host) ingest(s *mactop.Sample) {
	h.Latest = s
	if s.Extra != nil {
		h.applyExtra(s.Extra, s.Received)
	}
	if h.allProcs != nil && s.Received.Sub(h.extraAt) > max(extraMaxAge, 4*h.Interval) {
		h.allProcs = nil
	}
	h.mergeProcs()
	h.Caps = CapsOf(s, h.Intel)
	h.Samples++
	h.LastSample = s.Received
	h.Status = "live"
	h.LastErr = nil

	t := s.Time()
	add := h.Series.Add
	soc := s.Soc

	add("cpu.usage", t, s.CPUUsage)
	for i, c := range s.CoreUsages {
		add(fmt.Sprintf("cpu.core.%d", i), t, c)
	}
	for _, cl := range s.Clusters() {
		add("cluster."+cl.Name+".active", t, cl.Active)
		add("cluster."+cl.Name+".freq", t, cl.FreqMHz)
	}

	add("gpu.active", t, s.GPUUsage)
	add("gpu.freq", t, float64(s.GPUMetrics.FreqMHz))

	add("power.cpu", t, soc.CPUPower)
	add("power.gpu", t, soc.GPUPower)
	add("power.ane", t, soc.ANEPower)
	add("power.dram", t, soc.DRAMPower)
	add("power.gpu_sram", t, soc.GPUSRAMPower)
	add("power.system", t, soc.SystemPower)
	add("power.total", t, soc.TotalPower)
	other := soc.TotalPower - (soc.CPUPower + soc.GPUPower + soc.ANEPower + soc.DRAMPower + soc.GPUSRAMPower)
	add("power.other", t, max(other, 0))

	add("temp.cpu", t, float64(soc.CPUTemp))
	add("temp.gpu", t, float64(soc.GPUTemp))
	add("temp.soc", t, float64(soc.SocTemp))

	add("dram.read", t, soc.DRAMReadBW)
	add("dram.write", t, soc.DRAMWriteBW)
	add("dram.combined", t, soc.DRAMBWCombined)
	add("ane.active", t, soc.ANEActive)

	add("mem.used", t, float64(s.Memory.Used))
	add("mem.available", t, float64(s.Memory.Available))
	add("mem.swap_used", t, float64(s.Memory.SwapUsed))
	add("mem.compressed", t, float64(s.Memory.Compressed))
	add("mem.pressure", t, s.Memory.PressureApprox)

	add("net.in", t, s.NetDisk.InBytesPerSec)
	add("net.out", t, s.NetDisk.OutBytesPerSec)
	add("disk.read_kb", t, s.NetDisk.ReadKBytesPerSec)
	add("disk.write_kb", t, s.NetDisk.WriteKBytesPerSec)
	add("tb.in", t, s.TBNetBytesInSec)
	add("tb.out", t, s.TBNetBytesOutSec)

	for _, f := range s.Fans {
		add(fmt.Sprintf("fan.%d.rpm", f.ID), t, float64(f.RPM))
		add(fmt.Sprintf("fan.%d.target", f.ID), t, float64(f.TargetRPM))
		if f.MaxRPM > 0 && f.RPM >= f.MaxRPM {
			if _, ok := h.fanMaxSince[f.ID]; !ok {
				h.fanMaxSince[f.ID] = t
			}
		} else {
			delete(h.fanMaxSince, f.ID)
		}
	}
	for _, g := range s.Temperatures {
		k := "tempgroup." + strings.ReplaceAll(g.Group, " ", "_")
		add(k+".avg", t, g.AvgCelsius)
		add(k+".max", t, g.MaxCelsius)
	}
	if s.Battery != nil && s.Battery.Present {
		if s.Battery.Percent != nil {
			add("battery.percent", t, float64(*s.Battery.Percent))
		}
		add("battery.watts", t, s.Battery.PowerWatts)
	}
}

// Stale reports whether no sample has arrived for more than 3 intervals.
func (h *Host) Stale(now time.Time) bool {
	if h.LastSample.IsZero() {
		return false
	}
	return now.Sub(h.LastSample) > 3*h.Interval
}

// Window is the history span the series cover.
func (h *Host) Window() time.Duration {
	return time.Duration(h.Series.Capacity()-1) * h.Interval
}

// Fill is the fraction of the ring buffers that is populated.
func (h *Host) Fill() float64 {
	s := h.Series.Get("cpu.usage")
	return float64(s.Len()) / float64(s.Cap())
}

// ---------------------------------------------------------------------------
// Alerts

// Level is alert severity.
type Level int

// Alert levels.
const (
	LevelNone Level = iota
	LevelWarn
	LevelCrit
)

// Alert is one active condition.
type Alert struct {
	Level Level
	Panel string // which panel it belongs to ("header", "temps", "memory", "fans", "stream")
	Text  string
}

// Thresholds configure alert evaluation.
type Thresholds struct {
	TempWarn   float64
	TempCrit   float64
	FanMaxFor  time.Duration
	StaleAfter time.Duration // 0 = 3× interval
}

// DefaultThresholds are the shipped defaults.
var DefaultThresholds = Thresholds{TempWarn: 85, TempCrit: 95, FanMaxFor: 30 * time.Second}

// ThermalNominal are the thermal_state values that mean "nothing to see".
// macOS reports "Nominal" (ProcessInfo.ThermalState) and mactop has used
// "Normal" in older builds.
var ThermalNominal = map[string]bool{"Nominal": true, "Normal": true, "": true}

// Evaluate returns the active alerts for h, most severe first.
func (h *Host) Evaluate(th Thresholds, now time.Time) []Alert {
	var out []Alert
	s := h.Latest
	if s == nil {
		if h.LastErr != nil {
			out = append(out, Alert{LevelWarn, "stream", h.LastErr.Error()})
		}
		return out
	}
	if h.Stale(now) {
		out = append(out, Alert{LevelWarn, "stream", fmt.Sprintf("stale: no sample for %s", now.Sub(h.LastSample).Round(time.Second))})
	}
	if h.LastErr != nil {
		out = append(out, Alert{LevelWarn, "stream", h.LastErr.Error()})
	}
	if !ThermalNominal[s.ThermalState] {
		lvl := LevelWarn
		if s.ThermalState == "Critical" {
			lvl = LevelCrit
		}
		out = append(out, Alert{lvl, "header", "thermal " + s.ThermalState})
	}
	switch {
	case s.Memory.PressureLevel >= 4:
		out = append(out, Alert{LevelCrit, "memory", "memory pressure critical"})
	case s.Memory.PressureLevel >= 2:
		out = append(out, Alert{LevelWarn, "memory", "memory pressure warning"})
	}
	for _, g := range s.Temperatures {
		if g.Group == mactop.AmbientGroup {
			continue
		}
		switch {
		case g.MaxCelsius >= th.TempCrit:
			out = append(out, Alert{LevelCrit, "temps", fmt.Sprintf("%s %.0f°C", g.Group, g.MaxCelsius)})
		case g.MaxCelsius >= th.TempWarn:
			out = append(out, Alert{LevelWarn, "temps", fmt.Sprintf("%s %.0f°C", g.Group, g.MaxCelsius)})
		}
	}
	for id, since := range h.fanMaxSince {
		if s.Time().Sub(since) >= th.FanMaxFor {
			out = append(out, Alert{LevelWarn, "fans", fmt.Sprintf("fan %d at max for %s", id, s.Time().Sub(since).Round(time.Second))})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Level > out[j].Level })
	return out
}

// Worst returns the highest level among alerts.
func Worst(alerts []Alert) Level {
	w := LevelNone
	for _, a := range alerts {
		w = max(w, a.Level)
	}
	return w
}
