// Command synthfixture stretches a short real mactop capture into a long,
// plausible NDJSON stream for demos and screenshots. It replays the real
// lines in order, jitters every numeric series with a slow sine plus noise
// and keeps timestamps monotonic at the chosen interval.
//
//	go run ./tools/synthfixture -in fixtures/mactop-m4.ndjson -n 300 > fixtures/synth-m4.ndjson
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"math/rand"
	"os"
	"time"
)

func main() {
	in := flag.String("in", "fixtures/mactop-m4.ndjson", "source NDJSON")
	n := flag.Int("n", 300, "lines to emit")
	interval := flag.Duration("interval", time.Second, "timestamp spacing")
	seed := flag.Int64("seed", 42, "random seed")
	flag.Parse()

	f, err := os.Open(*in)
	if err != nil {
		fatal(err)
	}
	defer f.Close()
	var base []map[string]any
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 1<<20), 8<<20)
	for sc.Scan() {
		if len(sc.Bytes()) == 0 {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal(sc.Bytes(), &m); err != nil {
			fatal(err)
		}
		base = append(base, m)
	}
	if len(base) == 0 {
		fatal(fmt.Errorf("no lines in %s", *in))
	}

	rng := rand.New(rand.NewSource(*seed))
	t0 := time.Now().Add(-time.Duration(*n) * *interval)
	out := bufio.NewWriter(os.Stdout)
	defer out.Flush()
	for i := range *n {
		src := base[i%len(base)]
		phase := float64(i) / 40
		m := jitter(src, rng, phase, "").(map[string]any)
		reconcile(m)
		m["timestamp"] = t0.Add(time.Duration(i) * *interval).Format(time.RFC3339)
		b, _ := json.Marshal(m)
		out.Write(b)
		out.WriteByte('\n')
	}
}

// jitter deep-copies v, scaling numeric leaves by a smooth factor. Keys that
// are identities (pid, counts, sizes, totals) are left alone. One factor is
// drawn per object so related fields (min/avg/max, rpm/target, read/write)
// move together and stay internally consistent.
func jitter(v any, rng *rand.Rand, phase float64, key string) any {
	return jitterWith(v, rng, phase, key, factor(rng, phase))
}

func factor(rng *rand.Rand, phase float64) float64 {
	return 1 + 0.35*math.Sin(phase*2*math.Pi) + rng.NormFloat64()*0.04
}

func jitterWith(v any, rng *rand.Rand, phase float64, key string, f float64) any {
	switch x := v.(type) {
	case map[string]any:
		m := make(map[string]any, len(x))
		mf := factor(rng, phase)
		for k, val := range x {
			m[k] = jitterWith(val, rng, phase, k, mf)
		}
		return m
	case []any:
		s := make([]any, len(x))
		for i, val := range x {
			s[i] = jitterWith(val, rng, phase+float64(i)*0.3, key, factor(rng, phase+float64(i)*0.3))
		}
		return s
	case float64:
		if frozen(key) || x == 0 {
			return x
		}
		y := x * f
		if isPercent(key) {
			y = math.Max(0, math.Min(100, y))
		}
		if isInteger(x) {
			return math.Round(y)
		}
		return y
	default:
		return v
	}
}

// reconcile restores the sums and limits that independent jitter breaks.
func reconcile(m map[string]any) {
	num := func(o map[string]any, k string) float64 { v, _ := o[k].(float64); return v }
	if mem, ok := m["memory"].(map[string]any); ok {
		used := math.Min(num(mem, "used"), 0.92*num(mem, "total"))
		mem["used"] = math.Round(used)
		mem["available"] = num(mem, "total") - math.Round(used)
		mem["swap_used"] = math.Min(num(mem, "swap_used"), num(mem, "swap_total"))
	}
	if soc, ok := m["soc_metrics"].(map[string]any); ok {
		sum := num(soc, "system_power")
		for _, k := range []string{"cpu_power", "gpu_power", "ane_power", "dram_power", "gpu_sram_power"} {
			sum += num(soc, k)
		}
		soc["total_power"] = sum
	}
}

func frozen(key string) bool {
	switch key {
	case "pid", "total", "swap_total", "core_count", "e_core_count", "p_core_count", "s_core_count", "gpu_core_count",
		"min_rpm", "max_rpm", "id", "port", "established", "sensor_count", "tflops_fp32", "tflops_fp16", "pressure_level",
		"total_gb", "used_gb", "used_percent", "external", "tcp", "udp", "speed_mbps", "tx_rate_mbps", "adapter_watts", "ane_cluster_count", "percent":
		return true
	}
	return false
}

func isPercent(key string) bool {
	switch key {
	case "cpu_usage", "gpu_usage", "gpu_active", "active_percent", "e_cluster_active", "p_cluster_active", "s_cluster_active",
		"cpu_percent", "memory_percent", "used_percent", "pressure_approx", "ane_active":
		return true
	}
	return false
}

func isInteger(f float64) bool { return f == math.Trunc(f) }

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "synthfixture:", err)
	os.Exit(1)
}
