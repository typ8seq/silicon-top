# Prometheus metrics: use mactop's exporter

silicon-top deliberately ships **no** metrics exporter. Use mactop's built-in Prometheus exporter, which is a better
fit: it runs as a Homebrew service independent of any terminal session, and it
exposes the same IOReport data silicon-top renders.

## On each Mac

```sh
brew install mactop
brew services start mactop
```

The formula's service definition runs:

```
mactop -p 9101 --headless
```

so metrics are served at `http://<mac>:9101/metrics`. Change the port with
`brew services edit mactop` (and restart) if 9101 is taken.

silicon-top's own child `mactop` process is started **without** `-p`, so running
the TUI never contends for the port and starting or stopping it has no effect
on the scrape.

Intel Macs: mactop refuses to run there (it exits 1 before serving anything), so
there is no :9101 feed for `intel-mbp`. Use node_exporter there.

## Scrape config

```yaml
scrape_configs:
  - job_name: mactop
    scrape_interval: 15s
    static_configs:
      - targets:
          - mac-mini:9101
        labels:
          host: mac-mini
```

## Metric names

From mactop `internal/app/globals.go` (v2.1.x). All are gauges.

| Metric | Labels | Meaning |
|---|---|---|
| `mactop_cpu_usage_percent` | | average CPU utilisation |
| `mactop_ecpu_usage_percent` / `mactop_pcpu_usage_percent` / `mactop_scpu_usage_percent` | | per-cluster utilisation |
| `mactop_gpu_usage_percent` | | GPU utilisation |
| `mactop_gpu_freq_mhz` | | GPU frequency |
| `mactop_power_watts` | `component` = cpu, gpu, ane, dram, gpu_sram, system, total | power rails |
| `mactop_soc_temp_celsius` | | SoC temperature |
| `mactop_gpu_temp_celsius` | | GPU temperature |
| `mactop_fan_rpm` | `fan_id`, `fan_name` | fan speed |
| `mactop_memory_*` | | memory used / total / swap |
| `mactop_net_*`, `mactop_disk_*` | | network and disk rates |
| `mactop_thermal_state` | | 0 nominal … 3 critical |

Run `curl -s mac-mini:9101/metrics | grep '^mactop_'` for the authoritative
list on the installed version.

## Why not an exporter in silicon-top

- One source of truth: the dashboard and the TUI read the same mactop sampler.
- No duplicate IOReport subscriptions on the Mac.
- silicon-top can run remotely over ssh with nothing listening on the Mac.
