package model

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/typ8seq/silicon-top/internal/mactop"
)

func loadM4(t *testing.T) []*mactop.Sample {
	t.Helper()
	p := filepath.Join("..", "..", "fixtures", "mactop-m4.ndjson")
	f, err := os.Open(p)
	if err != nil {
		t.Skipf("fixture missing: %v", err)
	}
	defer f.Close()
	samples, bad, err := mactop.ReadAll(f)
	if err != nil || len(bad) != 0 || len(samples) == 0 {
		t.Fatalf("fixture load: err=%v bad=%d n=%d", err, len(bad), len(samples))
	}
	return samples
}

func TestCapsFromM4Fixture(t *testing.T) {
	s := loadM4(t)[0]
	c := CapsOf(s, false)
	want := Caps{SoC: true, Clusters: true, GPU: true, Fans: true, Temps: true, WiFi: true, TB: true, Processes: true}
	if c != want {
		t.Errorf("caps = %+v, want %+v", c, want)
	}
}

func TestCapsIntelDegraded(t *testing.T) {
	s := &mactop.Sample{
		Timestamp:  "2026-01-01T00:00:00Z",
		CoreUsages: []float64{10, 10},
		PCPUUsage:  []float64{0, 10},
		SystemInfo: mactop.SystemInfo{Name: "Intel(R) Core(TM) i7", CoreCount: 2, PCoreCount: 2},
		Processes:  []mactop.Process{{PID: 1, Command: "launchd"}},
	}
	c := CapsOf(s, false)
	if c.SoC || c.Clusters || c.GPU || c.Fans || c.Temps {
		t.Errorf("degraded sample should have no SoC caps: %+v", c)
	}
	if !c.Intel {
		t.Error("Intel should be inferred from missing soc_metrics and no e-cores")
	}
	if !c.Processes {
		t.Error("processes still available on Intel")
	}
}

func TestHostIngestsSeries(t *testing.T) {
	samples := loadM4(t)
	h := NewHost("mini", 300*time.Second, time.Second)
	if h.Series.Capacity() != 301 {
		t.Errorf("capacity = %d", h.Series.Capacity())
	}
	for _, s := range samples {
		h.Apply(mactop.Event{Host: "mini", Sample: s})
	}
	if h.Samples != len(samples) || h.Status != "live" {
		t.Errorf("samples=%d status=%q", h.Samples, h.Status)
	}
	for _, k := range []string{"cpu.usage", "cpu.core.9", "cluster.E.active", "cluster.P.freq", "gpu.active", "power.total", "power.other", "dram.combined", "mem.used", "net.out", "fan.0.rpm", "fan.0.target", "tempgroup.CPU_P-Core.max", "tempgroup.Ambient.avg"} {
		if !h.Series.Has(k) {
			t.Errorf("series %q missing; have %v", k, h.Series.Keys())
		}
	}
	if h.Series.Has("cpu.core.10") || h.Series.Has("cluster.S.active") || h.Series.Has("battery.percent") {
		t.Error("series present for data the fixture does not carry")
	}
	if got := h.Series.Get("cluster.P.freq").LatestValue(); got != 1766 {
		t.Errorf("P freq latest = %v", got)
	}
	if other := h.Series.Get("power.other").LatestValue(); other < 0 {
		t.Errorf("power.other must be clamped >= 0, got %v", other)
	}
	if lo, hi, _ := h.Series.Get("cpu.usage").Stats(); lo < 18 || hi > 27 {
		t.Errorf("cpu.usage stats out of fixture range: %v..%v", lo, hi)
	}
}

func TestEvaluateAmbientExcluded(t *testing.T) {
	s := loadM4(t)[0]
	h := NewHost("mini", 60*time.Second, time.Second)
	// Push Ambient to an absurd value: must not alert. Push GPU past warn: must.
	for i := range s.Temperatures {
		switch s.Temperatures[i].Group {
		case mactop.AmbientGroup:
			s.Temperatures[i].MaxCelsius = 150
		case "GPU":
			s.Temperatures[i].MaxCelsius = 90
		}
	}
	s.Received = time.Now()
	h.Apply(mactop.Event{Sample: s})
	alerts := h.Evaluate(DefaultThresholds, time.Now())
	var gpu, ambient bool
	for _, a := range alerts {
		switch {
		case a.Panel == "temps" && a.Text[:3] == "GPU":
			gpu = a.Level == LevelWarn
		case a.Panel == "temps" && a.Text[:7] == "Ambient":
			ambient = true
		}
	}
	if !gpu {
		t.Errorf("GPU at 90 should warn: %+v", alerts)
	}
	if ambient {
		t.Errorf("Ambient must never alert: %+v", alerts)
	}
	if Worst(alerts) != LevelWarn {
		t.Errorf("worst = %v", Worst(alerts))
	}
}

func TestEvaluateThermalPressureStale(t *testing.T) {
	s := loadM4(t)[0]
	h := NewHost("mini", 60*time.Second, time.Second)
	s.ThermalState = "Nominal"
	s.Received = time.Now()
	h.Apply(mactop.Event{Sample: s})
	if n := len(h.Evaluate(DefaultThresholds, time.Now())); n != 0 {
		t.Errorf("nominal fixture should have no alerts, got %d: %+v", n, h.Evaluate(DefaultThresholds, time.Now()))
	}

	s.ThermalState = "Critical"
	s.Memory.PressureLevel = 2
	h.Apply(mactop.Event{Sample: s})
	alerts := h.Evaluate(DefaultThresholds, time.Now().Add(10*time.Second))
	if len(alerts) != 3 {
		t.Fatalf("expected thermal, pressure and stale alerts, got %+v", alerts)
	}
	if alerts[0].Level != LevelCrit || alerts[0].Panel != "header" {
		t.Errorf("most severe first: %+v", alerts)
	}
	if !h.Stale(time.Now().Add(10 * time.Second)) {
		t.Error("should be stale after 10s at 1s interval")
	}
}

func TestEvaluateFanAtMax(t *testing.T) {
	s := loadM4(t)[0]
	h := NewHost("mini", 120*time.Second, time.Second)
	s.Fans[0].RPM = s.Fans[0].MaxRPM
	base := time.Now()
	for i := range 40 {
		c := *s
		c.Timestamp = base.Add(time.Duration(i) * time.Second).Format(time.RFC3339)
		c.Received = base.Add(time.Duration(i) * time.Second)
		h.Apply(mactop.Event{Sample: &c})
	}
	alerts := h.Evaluate(DefaultThresholds, base.Add(40*time.Second))
	var fan bool
	for _, a := range alerts {
		if a.Panel == "fans" {
			fan = true
		}
	}
	if !fan {
		t.Errorf("fan pinned at max for 39s should warn: %+v", alerts)
	}
}

func TestHostErrorsAndBadLines(t *testing.T) {
	h := NewHost("x", time.Minute, time.Second)
	h.Apply(mactop.Event{Err: os.ErrNotExist})
	h.Apply(mactop.Event{Err: os.ErrInvalid, BadLine: true})
	h.Apply(mactop.Event{Status: "reconnecting in 2s", Version: "2.1.6", Intel: true})
	if h.LastErr != os.ErrNotExist || h.BadLines != 1 || h.Status != "reconnecting in 2s" || h.Version != "2.1.6" || !h.Intel {
		t.Errorf("host state wrong: %+v", h)
	}
	alerts := h.Evaluate(DefaultThresholds, time.Now())
	if len(alerts) != 1 || alerts[0].Panel != "stream" {
		t.Errorf("expected one stream alert, got %+v", alerts)
	}
}
