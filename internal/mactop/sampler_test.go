package mactop

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMactopArgsArePinned(t *testing.T) {
	got := strings.Join(MactopArgs(1500*time.Millisecond), " ")
	want := "--headless --format json --interval 1500"
	if got != want {
		t.Errorf("args = %q, want %q", got, want)
	}
	if strings.Contains(got, "--count") || strings.Contains(got, "--pretty") || strings.Contains(got, "-p") {
		t.Errorf("forbidden flag present: %q", got)
	}
	if !strings.Contains(strings.Join(MactopArgs(0), " "), "--interval 1000") {
		t.Error("zero interval should default to 1000ms")
	}
}

func TestRemoteScript(t *testing.T) {
	s := RemoteScript(Options{Interval: time.Second})
	for _, want := range []string{"uname -m", ctlIntel, "command -v mactop", "/opt/homebrew/bin/mactop", ctlNoMactop, ctlVersion, `exec "$M" --headless --format json --interval 1000`} {
		if !strings.Contains(s, want) {
			t.Errorf("script missing %q:\n%s", want, s)
		}
	}
	if strings.Contains(s, "sudo") {
		t.Error("sudo must be off by default")
	}
	s = RemoteScript(Options{Interval: time.Second, Sudo: true, Path: "/x/y's/mactop"})
	if !strings.Contains(s, `exec sudo -n "$M"`) {
		t.Errorf("sudo variant wrong:\n%s", s)
	}
	if !strings.Contains(s, `M='/x/y'\''s/mactop'`) {
		t.Errorf("explicit path not quoted:\n%s", s)
	}
}

func TestSSHArgs(t *testing.T) {
	args := SSHArgs("me@mini", "echo hi")
	joined := strings.Join(args, " ")
	for _, want := range []string{"BatchMode=yes", "ConnectTimeout=5", "ServerAliveInterval=10", "-T", "me@mini", "sh -c 'echo hi'"} {
		if !strings.Contains(joined, want) {
			t.Errorf("ssh args missing %q: %v", want, args)
		}
	}
	if args[len(args)-2] != "me@mini" {
		t.Errorf("host must precede the command: %v", args)
	}
}

func TestVersionParsing(t *testing.T) {
	cases := map[string]string{
		"mactop version v2.1.6":       "2.1.6",
		"mactop 2.0.0 (darwin/arm64)": "2.0.0",
		"garbage":                     "",
	}
	for in, want := range cases {
		if got := ParseVersion(in); got != want {
			t.Errorf("ParseVersion(%q) = %q, want %q", in, got, want)
		}
	}
	if !VersionAtLeast("2.1.6", "2.1.0") || VersionAtLeast("2.0.9", "2.1.0") || !VersionAtLeast("", "2.1.0") || !VersionAtLeast("3.0.0", "2.1.0") {
		t.Error("VersionAtLeast comparisons wrong")
	}
}

func collect(t *testing.T, src Source, want int, timeout time.Duration) []Event {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	out := make(chan Event, 64)
	done := make(chan struct{})
	go func() { src.Run(ctx, out); close(done) }()
	var evs []Event
	samples := 0
	for samples < want {
		select {
		case ev := <-out:
			evs = append(evs, ev)
			if ev.Sample != nil {
				samples++
			}
		case <-ctx.Done():
			t.Fatalf("timed out with %d samples; events: %+v", samples, evs)
		}
	}
	cancel()
	<-done
	return evs
}

func TestReplayLoopsAndRewritesTimestamps(t *testing.T) {
	path := fixturePath(t, "mactop-m4.ndjson")
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	tick := 0
	r := &Replay{
		Path: path, Interval: time.Second, Loop: true, Label: "fixture",
		Clock: func() time.Time { tick++; return base.Add(time.Duration(tick) * time.Second) },
		Sleep: func(ctx context.Context, d time.Duration) bool { return ctx.Err() == nil },
	}
	evs := collect(t, r, 6, 5*time.Second) // more than the 4 fixture lines: proves looping
	var prev time.Time
	n := 0
	for _, ev := range evs {
		if ev.Host != "fixture" {
			t.Errorf("host = %q", ev.Host)
		}
		if ev.Sample == nil {
			continue
		}
		n++
		ts := ev.Sample.Time()
		if !ts.After(prev) {
			t.Errorf("timestamps must be rewritten monotonic: %v then %v", prev, ts)
		}
		prev = ts
	}
	if n < 6 {
		t.Errorf("got %d samples", n)
	}
}

func TestReplayNoLoopFinishes(t *testing.T) {
	r := &Replay{
		Reader:   strings.NewReader(`{"timestamp":"2026-01-01T00:00:00Z","core_usages":[1],"pcpu_usage":[1,1]}` + "\n"),
		Interval: time.Millisecond, Label: "one",
	}
	evs := collect(t, r, 1, 2*time.Second)
	if evs[len(evs)-1].Sample == nil {
		t.Errorf("last event should be the sample, got %+v", evs[len(evs)-1])
	}
}

// writeFakeMactop installs a shell script named mactop in a temp dir and
// returns its path. body runs after the --version branch.
func writeFakeMactop(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "mactop")
	script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'mactop version v2.1.6'; exit 0; fi\n" + body
	if err := os.WriteFile(p, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLocalStreamsFromFakeMactop(t *testing.T) {
	fx, err := filepath.Abs(fixturePath(t, "mactop-m4.ndjson"))
	if err != nil {
		t.Fatal(err)
	}
	p := writeFakeMactop(t, "echo \"$@\" >&2\ncat "+fx+"\nsleep 5\n")
	l := &Local{Opts: Options{Interval: time.Second, Path: p}}
	evs := collect(t, l, 4, 5*time.Second)
	var version string
	for _, ev := range evs {
		if ev.Version != "" {
			version = ev.Version
		}
		if ev.Err != nil {
			t.Errorf("unexpected error event: %v", ev.Err)
		}
	}
	if version != "2.1.6" {
		t.Errorf("version not discovered: %q", version)
	}
}

func TestLocalDetectsIntelRefusalAndFallsBack(t *testing.T) {
	p := writeFakeMactop(t, "echo 'mactop: this tool requires an Apple Silicon Mac (M1 or newer).' >&2\nexit 1\n")
	probe := []byte("#!/bin/sh\necho '{\"timestamp\":\"2026-01-01T00:00:00Z\",\"core_usages\":[7],\"pcpu_usage\":[0,7]}'\nsleep 5\n")
	l := &Local{Opts: Options{Interval: time.Second, Path: p, Fallback: true, Probe: probe}}
	evs := collect(t, l, 1, 5*time.Second)
	var intel bool
	for _, ev := range evs {
		if ev.Intel {
			intel = true
		}
	}
	if !intel {
		t.Errorf("Intel flag never raised: %+v", evs)
	}
	last := evs[len(evs)-1]
	if last.Sample == nil || last.Sample.CoreUsages[0] != 7 {
		t.Errorf("sample should come from the probe: %+v", last)
	}
}

func TestLocalIntelWithoutFallbackIsPermanent(t *testing.T) {
	p := writeFakeMactop(t, "echo 'mactop: this tool requires an Apple Silicon Mac (M1 or newer).' >&2\nexit 1\n")
	l := &Local{Opts: Options{Interval: time.Second, Path: p, Fallback: false}}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out := make(chan Event, 64)
	go l.Run(ctx, out)
	deadline := time.After(2 * time.Second)
	for {
		select {
		case ev := <-out:
			if ev.Status == "stopped" {
				return
			}
			if ev.Err != nil && !strings.Contains(ev.Err.Error(), "Intel") {
				t.Errorf("unexpected error: %v", ev.Err)
			}
		case <-deadline:
			t.Fatal("never reached the permanent 'stopped' state")
		}
	}
}

func TestLocalMissingBinaryIsPermanent(t *testing.T) {
	l := &Local{Opts: Options{Interval: time.Second, Path: filepath.Join(t.TempDir(), "nope")}}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out := make(chan Event, 64)
	go l.Run(ctx, out)
	var sawErr bool
	for {
		select {
		case ev := <-out:
			if ev.Err != nil {
				sawErr = true
			}
			if ev.Status == "reconnecting in 2s" {
				// A missing binary at an explicit path is retried: the user may be installing it.
				if !sawErr {
					t.Error("reconnect without an error event")
				}
				return
			}
		case <-ctx.Done():
			t.Fatal("no reconnect scheduled")
		}
	}
}
