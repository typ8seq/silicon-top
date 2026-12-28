# silicon-top

[![ci](https://github.com/typ8seq/silicon-top/actions/workflows/ci.yml/badge.svg)](https://github.com/typ8seq/silicon-top/actions/workflows/ci.yml)
[![release](https://img.shields.io/github/v/release/typ8seq/silicon-top)](https://github.com/typ8seq/silicon-top/releases/latest)
[![license](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

An nvtop-style terminal monitor for Apple Silicon Macs: CPU clusters, GPU,
power, memory bandwidth, temperatures, fans and processes on one screen, for
this Mac or for several Macs over ssh.

**[Try to overload a pretend one in your browser →](https://typ8seq.github.io/silicon-top/)**

![silicon-top overview](docs/img/overview.gif)

The readings come from [mactop](https://github.com/metaspartan/mactop).
silicon-top runs it in the background, keeps a rolling history and draws the
result. It doesn't need root.

## Install

### Homebrew

```sh
brew tap typ8seq/silicon-top https://github.com/typ8seq/silicon-top
brew trust --formula typ8seq/silicon-top/silicon-top
brew install typ8seq/silicon-top/silicon-top
```

Current Homebrew versions only load formulae from third-party taps you trust;
the second line trusts this one formula. If your Homebrew has no `brew trust`
command, skip that line.

On Apple Silicon this also installs mactop. To upgrade later, run
`brew update && brew upgrade silicon-top`.

If Homebrew says your Command Line Tools are too outdated, update them in
System Settings → Software Update, or use the direct download below.

### Direct download

For Apple Silicon:

```sh
curl -fsSL https://github.com/typ8seq/silicon-top/releases/latest/download/silicon-top_darwin_arm64.tar.gz | tar xz silicon-top
sudo mkdir -p /usr/local/bin && sudo mv silicon-top /usr/local/bin/
brew install mactop
```

On an Intel Mac, use `silicon-top_darwin_amd64.tar.gz` and skip mactop.

Each [release](https://github.com/typ8seq/silicon-top/releases/latest) includes
`checksums.txt`. The binaries are not notarized by Apple, so if you download
the archive in a browser instead, macOS blocks the program until you run
`xattr -d com.apple.quarantine silicon-top`.

### From source

With a current Go toolchain:

```sh
go install github.com/typ8seq/silicon-top/cmd/silicon-top@latest
```

## Use

```sh
silicon-top                                          # this Mac
silicon-top --remote me@mac-mini                     # another Mac, over ssh
silicon-top --local --remote me@mac-mini             # this Mac and another one
silicon-top --remote me@mac-mini --remote me@studio  # several; switch with 1-9
silicon-top --theme nord --interval 500ms --history 10m
```

### Keys

| Key | Action |
|---|---|
| `tab` / `shift+tab` | move focus between panels |
| `p` | all processes, full screen |
| `m` / `c` | sort processes by memory / by CPU |
| `t` | expand temperatures |
| `/` | filter processes by command or PID (`esc` clears) |
| `s` | next process sort: CPU, memory, GPU, PID |
| `↑` `↓`, `pgup` `pgdn`, `g` `G` | scroll the process list |
| `i` | network details, volumes, listening ports, Thunderbolt, RDMA, Neural Engine |
| `1`–`9`, `[`, `]` | switch host |
| `?` | help |
| `q` | quit |

![process list](docs/img/processes.png)

### Options

| Flag | Default | Meaning |
|---|---|---|
| `--remote user@host` | | monitor a Mac over ssh (repeatable) |
| `--local` | off | with `--remote`, also monitor this Mac |
| `--interval` | `1s` | time between samples (minimum `100ms`) |
| `--history` | `5m` | how much history the graphs keep |
| `--theme` | `catppuccin-mocha` | `catppuccin-mocha`, `dracula`, `nord` or `mono` |
| `--temp-warn` / `--temp-crit` | `85` / `95` | temperature alert thresholds, °C |
| `--mactop` | | path to mactop, if it isn't found automatically |
| `--sudo` | off | run mactop with `sudo -n`; see below |
| `--no-fallback` | off | don't use the Intel probe |
| `--replay file [--loop]` | | play back a recorded capture |
| `--version` | | print the version |

## What it shows

- **CPU:** use and frequency per cluster, plus a bar for each core
- **GPU:** use, frequency, power and temperature
- **Power:** whole-machine total, SoC total, and a stacked graph by component.
  "Other" is everything outside the CPU, GPU, Neural Engine and memory.
- **Memory:** use, swap, compression, pressure, and DRAM read/write bandwidth
- **Temperatures and fans:** grouped sensors, with fan speed against target
- **Network and disk:** throughput, the Wi-Fi link, IP address, gateway, DHCP
  server and DNS servers
- **Processes:** every process, by CPU or memory. Terminals at least 120
  columns wide also show the top memory users alongside. Memory is resident
  size (RSS), which can differ from Activity Monitor's "Memory" column. GPU
  time is only known for the 20 busiest processes, the ones mactop reports.

A panel says "not available on this host" when the Mac has no such data.

## Remote Macs

Each Apple Silicon Mac you want to watch needs mactop (`brew install mactop`).
silicon-top itself only runs on the machine you watch from.

### Set up ssh

silicon-top never asks for a password, so it needs an ssh key that the other Mac
accepts. If `ssh me@mac-mini` asks for a password, silicon-top will fail with
"Permission denied" until you do this once:

1. On the Mac you want to watch, turn on **System Settings → General → Sharing →
   Remote Login**.
2. On the machine you watch from, create a key if you don't have one:

   ```sh
   [ -f ~/.ssh/id_ed25519 ] || ssh-keygen -t ed25519 -f ~/.ssh/id_ed25519
   ```

3. Copy the key to the other Mac. This asks for its password one last time:

   ```sh
   ssh-copy-id me@mac-mini
   ```

4. Test it. This should print `ok` without asking for anything:

   ```sh
   ssh -o BatchMode=yes me@mac-mini echo ok
   ```

If your key has a passphrase and the test still fails, load the key first with
`ssh-add --apple-use-keychain ~/.ssh/id_ed25519` (plain `ssh-add` on Linux).

Host aliases from `~/.ssh/config` work too: `silicon-top --remote mini`.

### Watch several Macs

Repeat `--remote` for each Mac, and add `--local` to include the one you're on:

```sh
silicon-top --local --remote me@mac-mini --remote me@studio
```

This Mac is host 1 and the others follow in order. Switch with `1`–`9`, `[` and `]`.

silicon-top opens two ssh connections to each Mac, one for mactop and one for the
process list and network details. If the connection drops, it reconnects.

The Linux builds on the releases page are for watching Macs from a Linux machine.

## Intel Macs

mactop only runs on Apple Silicon. On an Intel Mac, silicon-top uses a small
built-in shell probe instead, which covers CPU, memory, network, processes,
thermal state and battery. GPU, power and temperature panels stay empty.

![silicon-top on an Intel Mac](docs/img/intel.png)

## Running with sudo

You don't normally need this. On some newer chips, root improves the Neural
Engine readings. `--sudo` never prompts, so it needs a sudoers rule such as:

```
%admin ALL=(root) NOPASSWD: /opt/homebrew/bin/mactop
```

Your user account can modify that Homebrew binary, so this rule in effect
gives it root without a password. Leave it out unless you accept that.

## Prometheus

silicon-top doesn't export metrics; mactop does. See
[docs/prometheus.md](docs/prometheus.md).

## Development

```sh
make test       # unit tests
make lint
make run        # play back a recorded M4 capture; works on Linux too
make vhs        # re-render the screenshots (needs vhs, ttyd and ffmpeg)
```

The screenshots use generated data based on an anonymized M4 capture.
[docs/DESIGN.md](docs/DESIGN.md) explains how it works inside.

To release, the maintainer pushes a `v*` tag, then merges the Homebrew formula
pull request linked from the workflow run.

## Contributing

Bug reports, ideas and pull requests are welcome. [CONTRIBUTING.md](CONTRIBUTING.md)
explains how. Report security problems [privately](SECURITY.md).

## License

[MIT](LICENSE).

## Credits

- [mactop](https://github.com/metaspartan/mactop) by Carsen Klock provides all
  the Apple Silicon readings. It is a separate MIT-licensed program that
  silicon-top runs; none of its code is included here.
- [Bubble Tea](https://github.com/charmbracelet/bubbletea),
  [Bubbles](https://github.com/charmbracelet/bubbles) and
  [Lip Gloss](https://github.com/charmbracelet/lipgloss) by Charm draw the interface.

Licenses for all bundled libraries are in
[THIRD_PARTY_LICENSES](THIRD_PARTY_LICENSES).
