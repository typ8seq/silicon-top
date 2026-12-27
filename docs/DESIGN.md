# silicon-top design

nvtop-style terminal monitor for Apple Silicon Macs. It does not read hardware itself.
It runs `mactop` as a child process (locally or over ssh), consumes mactop's headless
NDJSON stream, keeps rolling history in ring buffers, and renders panels with
Bubble Tea, Bubbles and Lip Gloss.

Status: implemented (v0.1). Sections below are the design as built; deviations found while coding are noted inline. Verified against mactop v2.1.6 source
(github.com/metaspartan/mactop, commit 8dbfaae, 2026-09-30). The old
context-labs/mactop repo is a redirect stub; v2 lives under metaspartan.

## 1. Sampler contract (mactop)

### 1.1 Stream mode and pinned flags

mactop has no `--json` or `--ndjson` flag. Its machine-readable mode is `--headless`:

| Flag | Pinned value | Why |
|---|---|---|
| `--headless` | always | No TUI, metrics to stdout |
| `--format json` | always | Default, pinned explicitly so a future default change cannot break us |
| `--interval <ms>` | from `--interval` (default 1000) | mactop sample period |
| `--count` | **omitted** (0 = infinite) | With count 0 the JSON writer prints one `json.Marshal` object per line, no `[` `]` wrapper and no `,` separators. That is NDJSON. With `--count N` it becomes a JSON array, which we do not use. |
| `--pretty` | **never** | Breaks the one-object-per-line invariant |
| `-p` / `--prometheus` | **never** | See §9, the exporter belongs to the brew service |

Exact command:

```
mactop --headless --format json --interval 1000
```

Version gate: run `mactop --version` at startup, require ≥ 2.1.0. Fields we depend on
(`fans`, `temperatures`, `power_supply`, `battery`, `network_links`, `processes`,
`memory.pressure_*`, cluster freq/active arrays) are v2 additions.

Sudo: mactop's own docs say core monitoring needs no root. Root only improves some
channels (ANE utilisation on M5-class, some PMP counters). silicon-top therefore
defaults to no sudo and offers `--sudo`, which prefixes `sudo -n` (non-interactive;
fails fast instead of hanging on a password prompt). Remote: `ssh -t` is not used;
the remote side needs a NOPASSWD sudoers line for mactop, documented in README.

### 1.2 Schema (one line per sample)

Top-level object as emitted by `HeadlessOutput` in mactop `internal/app/headless.go`.
All fields parsed; `omitempty` fields are pointers or slices so absence is observable.

```
timestamp                        RFC3339 string
soc_metrics {
  cpu_power gpu_power ane_power dram_power gpu_sram_power system_power total_power   W
  gpu_freq_mhz                   int
  gpu_active                     %           (same value as top-level gpu_usage)
  e_cluster_active p_cluster_active [s_cluster_active]        %
  e_cluster_freq_mhz p_cluster_freq_mhz [s_cluster_freq_mhz]  MHz
  soc_temp cpu_temp gpu_temp     °C
  dram_read_bw_gbs dram_write_bw_gbs dram_bw_combined_gbs      GB/s
  ane_read_bw_gbs ane_write_bw_gbs ane_bw_combined_gbs ane_active
  [ane_powered] [ane_exclave] [ane_cluster_count] [ane_cluster_active[]]
}
memory { total used available swap_total swap_used [compressed]   bytes
         pressure_level (1 Normal, 2 Warning, 4 Critical) pressure_state pressure_approx }
net_disk { in_bytes_per_sec out_bytes_per_sec in_packets_per_sec out_packets_per_sec
           read_kbytes_per_sec write_kbytes_per_sec read_ops_per_sec write_ops_per_sec }
cpu_usage                        % average over cores
[ecpu_usage] pcpu_usage [scpu_usage]   each is [freq_mhz, active_pct]  (2-element array)
gpu_usage                        %
gpu_metrics { freq_mhz active_percent }
tflops_fp32 tflops_fp16
[display_fps] [frame_interval_ms]   always absent in headless (documented 0 = not collected)
core_usages[]                    % per hardware core, hardware order
system_info { name core_count [e_core_count] p_core_count [s_core_count] gpu_core_count }
thermal_state                    "Nominal" | "Fair" | "Serious" | "Critical" (ProcessInfo.ThermalState names;
                                 older mactop builds say "Normal", both are treated as nominal)
[processes[]] { pid command cpu_percent gpu_ms_per_sec memory_percent rss_kb }   top 20 by CPU
[ports[]] [ports_summary {total external tcp udp}]
network_links { [ethernet[] {name link_up speed_mbps speed_formatted}]
                [wifi {interface phy_mode generation tx_rate_mbps connected}] }
[volumes[]] { name total_gb used_gb used_percent }
thunderbolt_info { buses[] {...} }   (nullable)
tb_net_total_bytes_in_per_sec tb_net_total_bytes_out_per_sec
rdma_status { available status [devices[]] }
[fans[]] { id name rpm target_rpm min_rpm max_rpm mode tach_readable }
[temperatures[]] { group avg_celsius min_celsius max_celsius sensor_count }
   group ∈ CPU E-Core, CPU P-Core, CPU S-Core, CPU Core, CPU Die, GPU, SoC Package,
           Memory, SSD, NAND, NVMe, Ambient, VRM, Board, Thunderbolt, Wireless, Display,
           plus "Other" for unclassified sensors (seen on the M4 fixture); unknown groups
           sort after the known ones
[battery] { present [percent] charging on_ac_power state power_watts }
power_supply { on_ac_power adapter_connected adapter_watts [adapter_description] [source] }
```

Core ordering: `core_usages` is hardware order. E cores come first on every shipped
Apple Silicon part, so the P/E split is `core_usages[:e_core_count]` and the rest,
with S cores (if `s_core_count` > 0) last. mactop's own TUI uses an IORegistry map
that headless output does not expose; the prefix split is the documented fallback it
uses itself.

Unknown fields are ignored (forward compatible). Lines that fail to decode are
counted and skipped, shown as a "bad lines" counter in the header, never fatal.
Scanner buffer 4 MiB: `ports` (up to 100) plus Thunderbolt trees make lines large.

### 1.2.1 Extras

mactop sends only the top 20 processes by CPU and no addresses. A second script,
`internal/probe/extras.sh`, runs alongside it (locally or over its own ssh
connection) and lists every process with `ps` every 2 s, plus each interface's IPv4
address, gateway, DHCP server and DNS servers every fifth pass. The model overlays mactop's CPU
and GPU figures on that list by PID. If the script goes quiet for 15 s, the UI falls
back to mactop's list.

### 1.3 Fixture

`fixtures/mactop-m4.ndjson` is a real capture from an M4 Mac mini (4 samples, mactop v2.1.x) with user names, hardware IDs and app names replaced. Capture a longer one with:

```
mactop --headless --format json --interval 1000 | head -n 300 > fixtures/mactop-m4.ndjson
```

`make fixture-synth` stretches it to `fixtures/synth-m4.ndjson` (300 lines, jittered)
for demos and VHS tapes. A hand-written `fixtures/intel-degraded.ndjson` exercises the
degraded path.

## 2. Intel hosts

mactop refuses to start on Intel: `requireAppleSilicon()` prints
`mactop: this tool requires an Apple Silicon Mac (M1 or newer).` to stderr and exits 1
before any JSON. So "no soc_metrics" never happens in practice; the stream never opens.

Detection, in order:

1. Remote: `uname -m` over the same ssh connection before launching (one round trip).
   `x86_64` ⇒ Intel. Local: `runtime.GOARCH`.
2. Belt and braces: if mactop exits 1 within 2 s and stderr contains
   `requires an Apple Silicon Mac`, mark Intel.
3. Schema-level: a sample whose `soc_metrics` is all zeros and has no `ecpu_usage`
   also flips the `HasSoC` capability off (covers future mactop builds that might run on
   Intel with partial data).

Degraded mode (default on, `--no-fallback` disables): silicon-top embeds a POSIX
shell probe (`internal/probe/intel.sh`, ~80 lines) and runs it on the Intel host
instead of mactop. It emits the **same NDJSON schema** with only these populated:
`timestamp`, `cpu_usage`, `core_usages` (from `top -l 2` per-core if available, else
aggregate repeated), `memory` (vm_stat + sysctl vm.swapusage, pressure from
`memory_pressure`), `net_disk` (netstat -ibn and iostat deltas), `processes` (top 15 by
CPU; `gpu_ms_per_sec` = 0), `thermal_state` (sysctl machdep.xcpm.cpu_thermal_level
mapped), `system_info` (sysctl machdep.cpu.brand_string, hw.ncpu; no e/p split),
`power_supply` (pmset -g batt), `battery`. With `--sudo`, powermetrics adds
`soc_metrics.cpu_power`/`total_power`, `cpu_temp` and `fans`.

UI consequences: a `Caps` struct (HasSoC, HasClusters, HasGPU, HasFans, HasTemps,
HasBattery, HasTB, HasWiFi) computed from each sample. Panels with no capability
collapse to a one-line "not available on this host" row instead of disappearing, so
layout stays stable while switching hosts. Header shows `intel · degraded`.

## 3. Process architecture

```
cmd/silicon-top/main.go           flags, wiring, tea.NewProgram
internal/mactop/schema.go         structs mirroring HeadlessOutput (1:1 json tags)
internal/mactop/decode.go         line → Sample, validation, bad-line counter
internal/mactop/sampler.go        Sampler interface + Local, SSH, Replay implementations
internal/mactop/version.go        --version probe and gate
internal/probe/intel.sh (+ go:embed)   Intel fallback emitter
internal/ring/ring.go             generic fixed-capacity ring of (t, v)
internal/model/state.go           per-host State: latest Sample, Caps, Series registry
internal/model/series.go          key → ring, derived series (sums, rates)
internal/model/alerts.go          thresholds, thermal/pressure/temp alert evaluation
internal/ui/app.go                root tea.Model, host switching, key routing
internal/ui/keys.go               key.Binding map (bubbles/key) + help
internal/ui/theme.go              named themes → lipgloss styles
internal/ui/layout.go             responsive grid, panel focus cycling
internal/ui/panels/*.go           one file per panel, each a small tea.Model
internal/ui/widgets/{bars,spark,stack,table}.go   renderers (pure functions)
fixtures/                         ndjson fixtures
docs/                             DESIGN.md, prometheus.md
tapes/                            VHS tapes
Formula/silicon-top.rb            brew formula, generated by scripts/formula.sh
Makefile  .goreleaser.yaml  .github/workflows/ci.yml
```

Sampler interface:

```go
type Sampler interface {
    Start(ctx context.Context) (<-chan Event, error)  // Event = Sample | Status | Err
    Close() error
}
```

- `Local`: `exec.CommandContext("mactop", ...)`, optional `sudo -n` prefix, stdout
  scanner goroutine, stderr tail kept (last 20 lines) for the error overlay.
- `SSH`: `ssh -o BatchMode=yes -o ConnectTimeout=5 -o ServerAliveInterval=10
  -o ServerAliveCountMax=3 user@host '<cmd>'`. Remote command resolves the binary with
  `command -v mactop || ls /opt/homebrew/bin/mactop /usr/local/bin/mactop` because
  non-interactive ssh PATH often lacks Homebrew. Reconnect with backoff 2s→60s.
  `--remote` is repeatable; every host streams concurrently so ring buffers stay warm,
  and keys `1`–`9` switch the displayed host.
- `Replay`: reads an ndjson file at `--interval` pace, `--loop` wraps. Drives tests and
  VHS on Linux. The first sample's timestamp is remapped to now so history looks live.

Bubble Tea integration: the sampler channel is bridged with a `tea.Cmd` that waits on
the channel and returns `sampleMsg{host, sample}`; `Update` re-issues the wait. Render
is throttled to one frame per sample (plus key events), never a timer tick, so CPU use
of silicon-top itself stays negligible.

## 4. Ring buffers and series

`ring.Buffer[T]` with fixed capacity, `Push`, `Last(n)`, `Window(d)`, `Min/Max/Avg`.
Capacity = ceil(window / interval), window default 300 s (`--history 300s`). One ring
per numeric series; series are registered by dotted key in a `Series` registry so
panels ask for `"soc.cpu_power"` rather than reaching into the sample.

Registered on every sample (per host): all `soc_metrics` floats, `cpu_usage`,
`gpu_usage`, each `core_usages[i]`, cluster freq/active pairs, memory used/available/
swap_used/compressed/pressure_approx, all `net_disk` rates, tb net totals, each fan rpm
and target, each temperature group avg/max, battery percent and power_watts.
Processes are not ringed (latest only). Derived series: `power.other` =
total − (cpu+gpu+ane+dram+gpu_sram) clamped ≥ 0, for the stacked chart remainder.

## 5. Panels and layout

Target is 120×40, works down to 80×24 by dropping sparklines first, then per-core
bars. Panels are arranged nvtop-style: charts top, tables bottom.

```
┌ header: host · Apple M4 · thermal Normal · AC 70W (battery 100% charging) · mactop 2.1.6 · 1.0s · 299/300 ┐
┌ CPU clusters ───────────────────┐┌ GPU ───────────────────────────┐
│ P  87% 3.9GHz ▂▃▅▇█▇▅▃▂▁ spark │ util 53% ▁▂▃▅▇▇▅▃  freq 643MHz │
│ E  22% 2.1GHz ▁▁▂▂▁▁▁▂▁▁       │ pwr 5.4W   temp 58°C  18 cores │
│ P0 ████████░░ 82%  E0 ██░░ 12% │ 12.9 TF32                      │
│ ... per-core bars, 2 columns   │                                │
├ Power (W) stacked ─────────────┤├ DRAM bandwidth ────────────────┤
│ total 50.9  soc 13.3         │ rd 12.3 GB/s  wr 4.1 GB/s      │
│ dram 5.7 ane 0.0 sys 37.5      │ ▁▂▃▅▇ combined spark           │
│ ▇▇▆▆▅ stacked history          │                                │
├ Memory ────────────────────────┤├ Temps ──────────┬ Fans ───────┤
│ used 69/128 GB ███████░░ 54%   │ CPU P-Core 62°C │ Fan0 1200/1180 rpm │
│ swap 3.8/5 GB  pressure Normal │ GPU 58°C  SSD 41│ ▆▆▇ history   │
│ compressed 2.1 GB              │ Ambient 28 (dim)│               │
├ Net / Disk ────────────────────┤├ Wi-Fi ─────────────────────────┤
│ ↓ 74 KB/s ↑ 196 KB/s  spark    │ en0 802.11ax Wi-Fi 6 1200 Mb/s │
│ rd 1.3 KB/s wr 308 KB/s spark  │                                │
├ Processes (top 20 by CPU, filter: ) ──────────────────────────────┤
│  PID  CPU%  GPU ms/s  MEM%  RSS     COMMAND                      │
└───────────────────────────────────────────────────────────────────┘
```

Panel list and data mapping:

| Panel | Source fields | Notes |
|---|---|---|
| CPU clusters | `ecpu_usage`, `pcpu_usage`, `scpu_usage`, `core_usages`, `system_info` | cluster line = active% + freq + sparkline; per-core bars split by e/p/s counts; S cluster row only if present |
| GPU | `gpu_usage`, `gpu_metrics`, `soc_metrics.gpu_power/gpu_temp`, `tflops_*` | sparkline on util; freq as text |
| Power | `soc_metrics.*_power` | stacked area of cpu/gpu/ane/dram/gpu_sram/other under `total_power`; the headline shows whole-machine total and the SoC sum. `system_power` is the remainder (`other`), not a total |
| DRAM bandwidth | `dram_read_bw_gbs`, `dram_write_bw_gbs`, `dram_bw_combined_gbs` | two-series sparkline |
| Memory | `memory.*` | bar + swap bar + `pressure_state` badge; Warning amber, Critical red |
| Temps | `temperatures[]` | sorted by group preference order; `Ambient` rendered dim and excluded from alert evaluation; warn ≥ 85, crit ≥ 95 (`--temp-warn/--temp-crit`) |
| Fans | `fans[]` | rpm vs target_rpm, min/max as bar range; `tach_readable=false` shows `—`; absent on fanless hosts |
| Net/Disk | `net_disk.*`, `tb_net_total_*` | auto-scaled units; TB net row only when non-zero |
| Wi-Fi | `network_links.wifi` | phy_mode, generation, tx_rate; ethernet links listed below if present |
| Processes | `processes[]` | bubbles/table; sort by CPU default, `s` cycles sort column; `/` filters by command substring; only the 20 rows mactop sends |
| Header | `system_info.name`, `thermal_state`, `power_supply`, `battery`, host, mactop version, interval, ring fill | thermal_state ≠ Normal highlighted |

Not rendered as panels but parsed and reachable via the `i` info overlay: `volumes`,
`ports_summary`, `thunderbolt_info`, `rdma_status`, `ane_*`. This is a small addition
beyond the requested panel list; drop it if unwanted.

Keys:

| Key | Action |
|---|---|
| `tab` / `shift+tab` | cycle panel focus (focused panel gets accent border; arrows scroll inside it) |
| `p` | toggle processes panel expanded (full height) |
| `t` | toggle temps panel expanded (all groups with min/avg/max/sensor_count) |
| `/` | filter: applies to processes, and to temps when temps is focused; `esc` clears |
| `1`–`9` | switch host (multi-`--remote`) |
| `i` | info overlay (volumes, ports, TB, RDMA) |
| `?` | help |
| `q` / `ctrl+c` | quit, kills child mactop / ssh |

Flags: `--remote user@host` (repeatable), `--interval 1s`, `--history 300s`,
`--theme catppuccin-mocha|dracula|nord|mono`, `--sudo`, `--mactop /path`,
`--replay file [--loop]`, `--no-fallback`, `--temp-warn 85 --temp-crit 95`, `--version`.

Themes are Lip Gloss style sets keyed by role (accent, p-core, e-core, gpu, power
layers, warn, crit, dim, border). Adaptive colours so light terminals stay readable.

## 6. Alerts

Evaluated per sample, shown as coloured badges in the header and panel titles:
thermal_state ∉ {Normal}; memory pressure_level ≥ 2; any temperature group except
Ambient with max ≥ warn/crit; fan `rpm == max_rpm` for > 30 s; stream stale > 3×
interval. No sound, no notifications, no logging.

## 7. Testing

- `internal/mactop`: decode every line of each fixture, assert zero bad lines, assert
  the invariants in §1.2 (array lengths match core counts, `ecpu_usage` has 2 elements,
  timestamps monotonic, temperature groups ⊆ known set, Ambient present when expected).
- `internal/ring`: capacity, wraparound, window queries, stats; property test on random
  pushes.
- `internal/model`: Caps derivation from the M4 fixture (all true), from the Intel
  fixture (SoC false), alert evaluation with Ambient excluded.
- `internal/ui`: frame-invariant tests (every line exactly W cells, exactly H lines) at
  120×40, 80×24 and a sweep of odd sizes, plus content assertions per mode (grid,
  expanded processes, filter, expanded temps, info, help, Intel host). Chosen over
  ANSI goldens because they fail on real layout bugs, not on colour changes.
  Set `SILICON_TOP_DUMP=<dir>` to write each rendered frame to a file.
- Sampler: Replay sampler unit test; SSH command construction test (string level, no
  network); Local sampler test with a fake `mactop` shell script on PATH that cats the
  fixture, and one that mimics the Intel refusal (exit 1 + message).
- CI (GitHub Actions, Ubuntu and macOS): `go vet`, `gofmt`, `go test -race ./...`.

## 8. Build, release, screenshots

- `Makefile`: `build`, `test`, `lint`, `run` (replay fixture), `fixture-synth`,
  `vhs` (renders every `tapes/*.tape` to `docs/img/*.gif|png`), `release`.
- `.goreleaser.yaml`: darwin and linux, arm64 and amd64 (linux is for remote-only use).
- `Formula/silicon-top.rb`: installs the release binary and depends on mactop on
  Apple Silicon. `scripts/formula.sh` generates it and the release job proposes it on a branch.
- VHS tapes: `tapes/overview.tape` (120×40, replay M4 fixture, 5 s), `tapes/processes.tape`
  (press `p`, filter), `tapes/intel.tape` (replay degraded fixture). Rendered on Linux
  from the replay sampler, so no Mac is needed for docs.

Toolchain: Go 1.27, Bubble Tea 1.3.10 / Bubbles 1.0.0 / Lip Gloss 1.1.0 (the v1 line;
Bubble Tea v2 went GA in October 2026 and is a follow-up migration). Sparklines and
the stacked chart are in-tree (`internal/ui/widgets`), no chart library.

## 9. No exporter

silicon-top does not expose Prometheus metrics. The feed to scrape is mactop's
own exporter: the Homebrew formula's `brew services start mactop` runs
`mactop -p 9101 --headless`, serving `http://<mac>:9101/metrics`. silicon-top's child
mactop is a second, independent process started without `-p`, so it never contends
for the port and a Prometheus scrape is unaffected by starting or stopping the TUI.
`docs/prometheus.md` records the scrape config and metric names (`mactop_*` gauges from
mactop `internal/app/globals.go`).

## 10. Decisions taken

1. Multi-host: concurrent streams, `1`–`9` / `[` `]` switch the displayed host.
2. Intel fallback probe (§2) is included, on by default, `--no-fallback` disables it.
3. `i` info overlay shows parsed-but-unlisted fields (volumes, ports, TB, RDMA, ANE).
4. The repository doubles as its own Homebrew tap; the release job proposes the formula on a branch.
5. In-tree sparklines and stacked chart; no chart dependency.
