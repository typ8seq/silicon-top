// Command silicon-top is an nvtop-style TUI for Apple Silicon Macs built on
// mactop's headless NDJSON stream.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/typ8seq/silicon-top/internal/mactop"
	"github.com/typ8seq/silicon-top/internal/model"
	"github.com/typ8seq/silicon-top/internal/probe"
	"github.com/typ8seq/silicon-top/internal/ui"
)

// Set by goreleaser via -ldflags.
var (
	version = "dev"
	commit  = ""
	date    = ""
)

type multiFlag []string

func (m *multiFlag) String() string     { return strings.Join(*m, ",") }
func (m *multiFlag) Set(v string) error { *m = append(*m, v); return nil }

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "silicon-top:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("silicon-top", flag.ContinueOnError)
	var (
		remotes    multiFlag
		interval   = fs.Duration("interval", time.Second, "sample interval passed to mactop --interval")
		window     = fs.Duration("history", 300*time.Second, "ring buffer history window")
		theme      = fs.String("theme", ui.DefaultTheme, "colour theme: "+strings.Join(ui.ThemeNames(), ", "))
		sudo       = fs.Bool("sudo", false, "run mactop under sudo -n (needs NOPASSWD; improves some channels)")
		mactopPath = fs.String("mactop", "", "explicit mactop binary path (local and remote)")
		replay     = fs.String("replay", "", "replay an NDJSON fixture instead of running mactop")
		loop       = fs.Bool("loop", false, "with --replay: loop forever")
		noFallback = fs.Bool("no-fallback", false, "disable the Intel fallback probe")
		tempWarn   = fs.Float64("temp-warn", model.DefaultThresholds.TempWarn, "temperature warning threshold (°C)")
		tempCrit   = fs.Float64("temp-crit", model.DefaultThresholds.TempCrit, "temperature critical threshold (°C)")
		local      = fs.Bool("local", false, "with --remote: also monitor this Mac")
		showVer    = fs.Bool("version", false, "print version and exit")
	)
	fs.Var(&remotes, "remote", "user@host to stream mactop from over ssh (repeatable)")
	fs.Usage = func() {
		fmt.Fprintf(fs.Output(), "usage: silicon-top [flags]\n\n")
		fmt.Fprintf(fs.Output(), "Runs `mactop --headless --format json --interval <ms>` (locally or over ssh)\nand renders the stream. Install mactop with: brew install mactop\n\n")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *showVer {
		fmt.Printf("silicon-top %s", version)
		if commit != "" {
			fmt.Printf(" (%s %s)", commit, date)
		}
		fmt.Println()
		return nil
	}
	th, ok := ui.LoadTheme(*theme)
	if !ok {
		return fmt.Errorf("unknown theme %q (have: %s)", *theme, strings.Join(ui.ThemeNames(), ", "))
	}
	if *interval < 100*time.Millisecond {
		return errors.New("--interval must be at least 100ms")
	}
	if *window < 10*time.Second {
		return errors.New("--history must be at least 10s")
	}

	opts := mactop.Options{
		Interval: *interval,
		Sudo:     *sudo,
		Path:     *mactopPath,
		Fallback: !*noFallback,
		Probe:    probe.Intel,
		Extras:   probe.Extras,
	}

	var sources []mactop.Source
	if *replay != "" {
		sources = append(sources, &mactop.Replay{Path: *replay, Interval: *interval, Loop: *loop, Label: "replay"})
	} else {
		sources = liveSources(*local, remotes, opts)
	}
	var hosts []string
	for _, s := range sources {
		hosts = append(hosts, s.Name())
	}

	thr := model.DefaultThresholds
	thr.TempWarn, thr.TempCrit = *tempWarn, *tempCrit
	cfg := ui.Config{Theme: th, Thresholds: thr, Window: *window, Interval: *interval, Hosts: hosts}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return ui.Run(ctx, cfg, sources)
}

// liveSources lists the hosts to monitor. This Mac comes first, and is included
// when asked for or when there are no remotes.
func liveSources(local bool, remotes []string, opts mactop.Options) []mactop.Source {
	var sources []mactop.Source
	if local || len(remotes) == 0 {
		sources = append(sources, &mactop.Local{Opts: opts})
	}
	for _, r := range remotes {
		sources = append(sources, &mactop.SSH{Host: r, Opts: opts})
	}
	return sources
}
