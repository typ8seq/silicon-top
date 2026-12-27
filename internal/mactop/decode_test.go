package mactop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fixturePath returns the real M4 fixture, which lives at the repo root.
func fixturePath(t *testing.T, name string) string {
	t.Helper()
	p := filepath.Join("..", "..", "fixtures", name)
	if _, err := os.Stat(p); err != nil {
		t.Skipf("fixture %s not present: %v", name, err)
	}
	return p
}

func loadFixture(t *testing.T, name string) []*Sample {
	t.Helper()
	f, err := os.Open(fixturePath(t, name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	samples, bad, err := ReadAll(f)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if len(bad) != 0 {
		t.Fatalf("%d bad lines, first: %v", len(bad), bad[0])
	}
	if len(samples) == 0 {
		t.Fatal("no samples decoded")
	}
	return samples
}

func TestFixtureM4DecodesCleanly(t *testing.T) {
	samples := loadFixture(t, "mactop-m4.ndjson")

	var prev time.Time
	for i, s := range samples {
		si := s.SystemInfo
		if si.Name != "Apple M4" {
			t.Errorf("[%d] system_info.name = %q", i, si.Name)
		}
		if len(s.CoreUsages) != si.CoreCount {
			t.Errorf("[%d] core_usages len %d != core_count %d", i, len(s.CoreUsages), si.CoreCount)
		}
		if si.ECoreCount+si.PCoreCount+si.SCoreCount != si.CoreCount {
			t.Errorf("[%d] e+p+s (%d+%d+%d) != core_count %d", i, si.ECoreCount, si.PCoreCount, si.SCoreCount, si.CoreCount)
		}
		if len(s.ECPUUsage) != 2 || len(s.PCPUUsage) != 2 {
			t.Errorf("[%d] cluster arrays must have 2 elements: e=%v p=%v", i, s.ECPUUsage, s.PCPUUsage)
		}
		if s.ECPUUsage[0] != float64(s.Soc.EClusterFreqMHz) || s.PCPUUsage[0] != float64(s.Soc.PClusterFreqMHz) {
			t.Errorf("[%d] cluster freq arrays disagree with soc_metrics", i)
		}
		if s.GPUUsage != s.Soc.GPUActive || s.GPUMetrics.ActivePercent != s.Soc.GPUActive {
			t.Errorf("[%d] gpu_usage, gpu_metrics.active_percent and soc_metrics.gpu_active disagree", i)
		}
		ts := s.Time()
		if ts.IsZero() || ts.Equal(s.Received) {
			t.Errorf("[%d] timestamp %q did not parse", i, s.Timestamp)
		}
		if !prev.IsZero() && !ts.After(prev) {
			t.Errorf("[%d] timestamps not monotonic: %v then %v", i, prev, ts)
		}
		prev = ts

		if s.ThermalState == "" {
			t.Errorf("[%d] thermal_state empty", i)
		}
		if s.PowerSupply == nil || !s.PowerSupply.OnACPower {
			t.Errorf("[%d] mini should report AC power: %+v", i, s.PowerSupply)
		}
		if s.Battery != nil {
			t.Errorf("[%d] mini should have no battery block", i)
		}
		if len(s.Fans) != 1 || !s.Fans[0].TachReadable {
			t.Errorf("[%d] expected one readable fan, got %+v", i, s.Fans)
		}
		if s.NetworkLinks.WiFi == nil || !s.NetworkLinks.WiFi.Connected {
			t.Errorf("[%d] expected connected wifi", i)
		}
		if len(s.Processes) != 20 {
			t.Errorf("[%d] expected 20 processes, got %d", i, len(s.Processes))
		}
		if s.Memory.Total == 0 || s.Memory.Used > s.Memory.Total {
			t.Errorf("[%d] memory implausible: %+v", i, s.Memory)
		}
		if s.Memory.PressureLevel != 1 || s.Memory.PressureState != "Normal" {
			t.Errorf("[%d] pressure: %+v", i, s.Memory)
		}
	}
}

func TestFixtureTemperatureGroups(t *testing.T) {
	samples := loadFixture(t, "mactop-m4.ndjson")
	known := map[string]bool{}
	for _, g := range TempGroupOrder {
		known[g] = true
	}
	s := samples[0]
	var ambient, other bool
	for _, g := range s.Temperatures {
		if g.Group == AmbientGroup {
			ambient = true
		}
		if !known[g.Group] {
			other = true
			if g.Group != "Other" {
				t.Errorf("unexpected temperature group %q", g.Group)
			}
		}
		if g.MinCelsius > g.AvgCelsius || g.AvgCelsius > g.MaxCelsius {
			t.Errorf("group %s min/avg/max out of order: %+v", g.Group, g)
		}
	}
	if !ambient {
		t.Error("fixture has no Ambient group; the dimming/exclusion path is untested")
	}
	if !other {
		t.Log("fixture has no unknown group; sorting of unknown groups relies on the unit test")
	}

	sorted := s.SortedTemperatures()
	if sorted[0].Group != "CPU E-Core" {
		t.Errorf("first sorted group = %q", sorted[0].Group)
	}
	if last := sorted[len(sorted)-1].Group; last != "Other" {
		t.Errorf("unknown group should sort last, got %q", last)
	}
}

func TestClustersSplitByCounts(t *testing.T) {
	samples := loadFixture(t, "mactop-m4.ndjson")
	s := samples[1]
	cl := s.Clusters()
	if len(cl) != 2 {
		t.Fatalf("expected E and P clusters, got %d", len(cl))
	}
	if cl[0].Name != "E" || len(cl[0].Cores) != 6 || cl[0].Active != 100 || cl[0].FreqMHz != 1701 {
		t.Errorf("E cluster wrong: %+v", cl[0])
	}
	if cl[1].Name != "P" || len(cl[1].Cores) != 4 || cl[1].FreqMHz != 2394 {
		t.Errorf("P cluster wrong: %+v", cl[1])
	}
	// On this sample the E cores are busy and the P cores nearly idle; the
	// prefix split must put the busy cores in E.
	if cl[0].Cores[0] < 40 || cl[1].Cores[0] > 10 {
		t.Errorf("core ordering looks wrong: E0=%.1f P0=%.1f", cl[0].Cores[0], cl[1].Cores[0])
	}
}

func TestClustersWithMismatchedCounts(t *testing.T) {
	s := &Sample{
		SystemInfo: SystemInfo{CoreCount: 8, ECoreCount: 4, PCoreCount: 4},
		CoreUsages: []float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}, // 10 cores reported
		PCPUUsage:  []float64{3000, 50},
		ECPUUsage:  []float64{2000, 90},
	}
	cl := s.Clusters()
	if len(cl[0].Cores)+len(cl[1].Cores) != 10 {
		t.Errorf("all cores must be attributed, got E=%d P=%d", len(cl[0].Cores), len(cl[1].Cores))
	}
	// S cluster appears when announced
	s.SystemInfo.SCoreCount = 2
	cl = s.Clusters()
	if len(cl) != 3 || cl[2].Name != "S" || len(cl[2].Cores) != 2 {
		t.Errorf("S cluster missing or wrong: %+v", cl)
	}
}

func TestDecodeRejectsGarbage(t *testing.T) {
	now := time.Now()
	cases := map[string]string{
		"stderr line":  "mactop: this tool requires an Apple Silicon Mac (M1 or newer).",
		"bad cluster":  `{"timestamp":"2026-01-01T00:00:00Z","core_usages":[1],"pcpu_usage":[1,2,3]}`,
		"no timestamp": `{"core_usages":[1],"pcpu_usage":[1,2]}`,
		"no cores":     `{"timestamp":"2026-01-01T00:00:00Z"}`,
	}
	for name, line := range cases {
		if _, err := Decode([]byte(line), now); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
	if _, err := Decode([]byte("   \n"), now); err != ErrEmptyLine {
		t.Errorf("blank line should be ErrEmptyLine, got %v", err)
	}
}

func TestDecodeToleratesArrayFraming(t *testing.T) {
	line := `[{"timestamp":"2026-01-01T00:00:00Z","core_usages":[5],"pcpu_usage":[1000,5],"system_info":{"core_count":1,"p_core_count":1}},`
	s, err := Decode([]byte(line), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if s.CoreUsages[0] != 5 {
		t.Errorf("decoded wrong value: %+v", s)
	}
}

func TestReadAllCountsBadLines(t *testing.T) {
	in := strings.Join([]string{
		`{"timestamp":"2026-01-01T00:00:00Z","core_usages":[5],"pcpu_usage":[1000,5]}`,
		`not json`,
		``,
		`{"timestamp":"2026-01-01T00:00:01Z","core_usages":[6],"pcpu_usage":[1000,6]}`,
	}, "\n")
	samples, bad, err := ReadAll(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if len(samples) != 2 || len(bad) != 1 {
		t.Errorf("samples=%d bad=%d", len(samples), len(bad))
	}
}

func TestUnknownFieldsIgnored(t *testing.T) {
	line := `{"timestamp":"2026-01-01T00:00:00Z","core_usages":[5],"pcpu_usage":[1000,5],"future_field":{"x":1}}`
	if _, err := Decode([]byte(line), time.Now()); err != nil {
		t.Fatalf("unknown field should be ignored: %v", err)
	}
}
