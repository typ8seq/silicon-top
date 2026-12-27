package mactop

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
)

// Event is one message from a Source to the UI. Exactly one of Sample, Err
// or Status is meaningful per event; Host is always set.
type Event struct {
	Host    string
	Sample  *Sample
	Extra   *Extra // full process list and network settings
	Status  string // human-readable state change ("connecting", "reconnecting in 4s")
	Err     error  // a failure; the Source keeps retrying unless ctx is done
	BadLine bool   // true when a line failed to decode (Err holds the reason)

	// Set on the first event that discovers these.
	Version string // mactop version string, if discovered
	Intel   bool   // the host is an Intel Mac; data comes from the fallback probe
}

// Source produces Events until ctx is cancelled.
type Source interface {
	Name() string
	Run(ctx context.Context, out chan<- Event)
}

// Options control how mactop is launched.
type Options struct {
	Interval time.Duration // mactop --interval
	Sudo     bool          // prefix sudo -n
	Path     string        // explicit mactop path ("" = resolve)
	Fallback bool          // use the Intel probe when the host is x86_64
	Probe    []byte        // the probe script (see internal/probe)
	Extras   string        // the extras script; "" = rely on mactop alone
}

// MinVersion is the lowest mactop release whose headless schema has the
// fields silicon-top renders (fans, temperatures, power_supply, battery,
// network_links, processes, cluster arrays).
const MinVersion = "2.1.0"

// Control lines are printed by the remote shell snippet to stdout before
// mactop takes over. They never collide with JSON because they start with
// an underscore.
const (
	ctlIntel    = "__SILICON_TOP_INTEL__"
	ctlNoMactop = "__SILICON_TOP_NO_MACTOP__"
	ctlVersion  = "__SILICON_TOP_VERSION__ "
)

// intelRefusal is the message mactop prints before exiting 1 on Intel.
const intelRefusal = "requires an Apple Silicon Mac"

var versionRe = regexp.MustCompile(`v?(\d+\.\d+\.\d+)`)

// ParseVersion extracts a semver triple from mactop --version output.
func ParseVersion(s string) string {
	m := versionRe.FindStringSubmatch(s)
	if m == nil {
		return ""
	}
	return m[1]
}

// VersionAtLeast reports whether have >= want, both "x.y.z". Unknown
// versions ("") compare as satisfied so a missing --version never blocks.
func VersionAtLeast(have, want string) bool {
	if have == "" {
		return true
	}
	var h, w [3]int
	fmt.Sscanf(have, "%d.%d.%d", &h[0], &h[1], &h[2])
	fmt.Sscanf(want, "%d.%d.%d", &w[0], &w[1], &w[2])
	for i := range 3 {
		if h[i] != w[i] {
			return h[i] > w[i]
		}
	}
	return true
}

// MactopArgs are the pinned headless flags. --count is deliberately absent
// (0 = infinite, which makes the json writer emit NDJSON) and --pretty is
// never passed.
func MactopArgs(interval time.Duration) []string {
	ms := int(interval / time.Millisecond)
	if ms <= 0 {
		ms = 1000
	}
	return []string{"--headless", "--format", "json", "--interval", fmt.Sprint(ms)}
}

// RemoteScript is the shell snippet executed on the ssh host. It resolves
// mactop even when the non-interactive PATH lacks Homebrew, announces the
// version, and signals Intel or a missing binary with control lines so the
// client can react without parsing localized error text.
func RemoteScript(o Options) string {
	var b strings.Builder
	b.WriteString(`if [ "$(uname -m)" = x86_64 ]; then echo ` + ctlIntel + `; exit 3; fi; `)
	if o.Path != "" {
		b.WriteString(`M=` + shellQuote(o.Path) + `; `)
	} else {
		b.WriteString(`M=$(command -v mactop 2>/dev/null || ls /opt/homebrew/bin/mactop /usr/local/bin/mactop 2>/dev/null | head -n 1); `)
	}
	b.WriteString(`[ -n "$M" ] && [ -x "$M" ] || { echo ` + ctlNoMactop + `; exit 4; }; `)
	b.WriteString(`echo "` + ctlVersion + `$("$M" --version 2>&1 | head -n 1)"; `)
	if o.Sudo {
		b.WriteString(`exec sudo -n "$M" `)
	} else {
		b.WriteString(`exec "$M" `)
	}
	b.WriteString(strings.Join(MactopArgs(o.Interval), " "))
	return b.String()
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// SSHArgs builds the ssh command line for host.
func SSHArgs(host string, script string) []string {
	return []string{
		"-o", "BatchMode=yes",
		"-o", "ConnectTimeout=5",
		"-o", "ServerAliveInterval=10",
		"-o", "ServerAliveCountMax=3",
		"-T",
		host,
		"sh -c " + shellQuote(script),
	}
}

// ---------------------------------------------------------------------------
// Stream runner shared by Local and SSH

type streamResult struct {
	intel      bool
	noMactop   bool
	stderrTail string
	exitErr    error
}

// runStream starts cmd, forwards decoded samples to out and returns when the
// process exits or ctx is cancelled. stdin, if non-nil, is written to the
// process (used to feed the probe script over ssh).
func runStream(ctx context.Context, host string, cmd *exec.Cmd, stdin []byte, out chan<- Event) streamResult {
	var res streamResult
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		res.exitErr = err
		return res
	}
	var stderr tailBuffer
	cmd.Stderr = &stderr
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	if err := cmd.Start(); err != nil {
		res.exitErr = err
		return res
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		sc := NewScanner(stdout)
		for sc.Scan() {
			line := sc.Bytes()
			switch {
			case bytes.HasPrefix(line, []byte(ctlIntel)):
				res.intel = true
				continue
			case bytes.HasPrefix(line, []byte(ctlNoMactop)):
				res.noMactop = true
				continue
			case bytes.HasPrefix(line, []byte(ctlVersion)):
				v := ParseVersion(string(line[len(ctlVersion):]))
				send(ctx, out, Event{Host: host, Version: v, Status: "mactop " + v})
				if !VersionAtLeast(v, MinVersion) {
					send(ctx, out, Event{Host: host, Err: fmt.Errorf("mactop %s is older than %s; some panels will be empty", v, MinVersion)})
				}
				continue
			}
			s, derr := Decode(line, time.Now())
			if errors.Is(derr, ErrEmptyLine) {
				continue
			}
			if derr != nil {
				send(ctx, out, Event{Host: host, Err: derr, BadLine: true})
				continue
			}
			send(ctx, out, Event{Host: host, Sample: s})
		}
	}()

	select {
	case <-ctx.Done():
		_ = cmd.Process.Kill()
		<-done
		_ = cmd.Wait()
		res.exitErr = ctx.Err()
	case <-done:
		res.exitErr = cmd.Wait()
	}
	res.stderrTail = stderr.String()
	if strings.Contains(res.stderrTail, intelRefusal) {
		res.intel = true
	}
	return res
}

func send(ctx context.Context, out chan<- Event, ev Event) {
	select {
	case out <- ev:
	case <-ctx.Done():
	}
}

// tailBuffer keeps the last few KB written to it.
type tailBuffer struct {
	mu  sync.Mutex
	buf []byte
}

const tailMax = 4 << 10

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if len(t.buf) > tailMax {
		t.buf = t.buf[len(t.buf)-tailMax:]
	}
	return len(p), nil
}

func (t *tailBuffer) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.TrimSpace(string(t.buf))
}

// supervise runs attempt repeatedly with exponential backoff until ctx ends.
// attempt returns true when the failure is permanent (no point retrying).
func supervise(ctx context.Context, host string, out chan<- Event, attempt func(ctx context.Context) (permanent bool, err error)) {
	backoff := 2 * time.Second
	for {
		permanent, err := attempt(ctx)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			send(ctx, out, Event{Host: host, Err: err})
		}
		if permanent {
			send(ctx, out, Event{Host: host, Status: "stopped"})
			<-ctx.Done()
			return
		}
		send(ctx, out, Event{Host: host, Status: fmt.Sprintf("reconnecting in %s", backoff)})
		select {
		case <-time.After(backoff):
		case <-ctx.Done():
			return
		}
		backoff = min(backoff*2, 60*time.Second)
	}
}

// ---------------------------------------------------------------------------
// Local

// Local runs mactop (or the Intel probe) on this machine.
type Local struct {
	Opts Options
}

// Name implements Source.
func (l *Local) Name() string {
	h, _ := os.Hostname()
	if h == "" {
		h = "local"
	}
	return h
}

// Run implements Source.
func (l *Local) Run(ctx context.Context, out chan<- Event) {
	host := l.Name()
	if l.Opts.Extras != "" && runtime.GOOS == "darwin" {
		go runExtras(ctx, host, func(ctx context.Context) *exec.Cmd {
			return exec.CommandContext(ctx, "sh", "-c", l.Opts.Extras, "sh", l.Opts.extrasPause())
		}, out)
	}
	supervise(ctx, host, out, func(ctx context.Context) (bool, error) {
		if runtime.GOOS == "darwin" && runtime.GOARCH == "amd64" {
			return l.runProbe(ctx, host, out)
		}
		path := l.Opts.Path
		if path == "" {
			var err error
			path, err = resolveMactop()
			if err != nil {
				return true, err
			}
		}
		if v := localVersion(ctx, path); v != "" {
			send(ctx, out, Event{Host: host, Version: v, Status: "mactop " + v})
			if !VersionAtLeast(v, MinVersion) {
				send(ctx, out, Event{Host: host, Err: fmt.Errorf("mactop %s is older than %s; some panels will be empty", v, MinVersion)})
			}
		}
		send(ctx, out, Event{Host: host, Status: "starting " + path})
		var cmd *exec.Cmd
		if l.Opts.Sudo {
			cmd = exec.CommandContext(ctx, "sudo", append([]string{"-n", path}, MactopArgs(l.Opts.Interval)...)...)
		} else {
			cmd = exec.CommandContext(ctx, path, MactopArgs(l.Opts.Interval)...)
		}
		res := runStream(ctx, host, cmd, nil, out)
		if res.intel {
			if l.Opts.Fallback && len(l.Opts.Probe) > 0 {
				return l.runProbe(ctx, host, out)
			}
			return true, errors.New("mactop refused to run: Intel Mac (drop --no-fallback to use the built-in probe)")
		}
		return false, describeExit(res)
	})
}

func (l *Local) runProbe(ctx context.Context, host string, out chan<- Event) (bool, error) {
	if !l.Opts.Fallback || len(l.Opts.Probe) == 0 {
		return true, errors.New("Intel Mac detected and the fallback probe is disabled")
	}
	send(ctx, out, Event{Host: host, Intel: true, Status: "intel · degraded (fallback probe)"})
	cmd := exec.CommandContext(ctx, "sh", "-s", "--", fmt.Sprint(int(l.Opts.Interval/time.Millisecond)))
	if l.Opts.Sudo {
		cmd.Env = append(os.Environ(), "SILICON_TOP_SUDO=1")
	}
	res := runStream(ctx, host, cmd, l.Opts.Probe, out)
	return false, describeExit(res)
}

func describeExit(res streamResult) error {
	if res.noMactop {
		return errors.New("mactop not found on host (checked PATH, /opt/homebrew/bin, /usr/local/bin)")
	}
	if res.exitErr == nil {
		return errors.New("stream ended")
	}
	if res.stderrTail != "" {
		lines := strings.Split(res.stderrTail, "\n")
		return fmt.Errorf("%v: %s", res.exitErr, strings.TrimSpace(lines[len(lines)-1]))
	}
	return res.exitErr
}

func resolveMactop() (string, error) {
	if p, err := exec.LookPath("mactop"); err == nil {
		return p, nil
	}
	for _, p := range []string{"/opt/homebrew/bin/mactop", "/usr/local/bin/mactop"} {
		if st, err := os.Stat(p); err == nil && st.Mode()&0o111 != 0 {
			return p, nil
		}
	}
	return "", errors.New("mactop not found (brew install mactop, or pass --mactop /path)")
}

func localVersion(ctx context.Context, path string) string {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	outb, _ := exec.CommandContext(ctx, path, "--version").CombinedOutput()
	return ParseVersion(string(outb))
}

// ---------------------------------------------------------------------------
// SSH

// SSH streams mactop from a remote host.
type SSH struct {
	Host string // user@host as given to ssh
	Opts Options
}

// Name implements Source.
func (s *SSH) Name() string { return s.Host }

// Run implements Source.
func (s *SSH) Run(ctx context.Context, out chan<- Event) {
	if s.Opts.Extras != "" {
		go runExtras(ctx, s.Host, func(ctx context.Context) *exec.Cmd {
			script := "set -- " + s.Opts.extrasPause() + "\n" + s.Opts.Extras
			return exec.CommandContext(ctx, "ssh", SSHArgs(s.Host, script)...)
		}, out)
	}
	supervise(ctx, s.Host, out, func(ctx context.Context) (bool, error) {
		send(ctx, out, Event{Host: s.Host, Status: "connecting"})
		cmd := exec.CommandContext(ctx, "ssh", SSHArgs(s.Host, RemoteScript(s.Opts))...)
		res := runStream(ctx, s.Host, cmd, nil, out)
		if res.intel {
			if !s.Opts.Fallback || len(s.Opts.Probe) == 0 {
				return true, errors.New("Intel Mac detected and the fallback probe is disabled")
			}
			send(ctx, out, Event{Host: s.Host, Intel: true, Status: "intel · degraded (fallback probe)"})
			script := "sh -s -- " + fmt.Sprint(int(s.Opts.Interval/time.Millisecond))
			if s.Opts.Sudo {
				script = "SILICON_TOP_SUDO=1 " + script
			}
			pcmd := exec.CommandContext(ctx, "ssh", SSHArgs(s.Host, script)...)
			pres := runStream(ctx, s.Host, pcmd, s.Opts.Probe, out)
			return false, describeExit(pres)
		}
		return false, describeExit(res)
	})
}

// ---------------------------------------------------------------------------
// Replay

// Replay feeds an NDJSON file at a fixed pace. It is the test and screenshot
// source: no Mac required. Timestamps are rewritten to the emit time so the
// history looks live.
type Replay struct {
	Path     string
	Interval time.Duration
	Loop     bool
	Label    string // host name shown in the UI; defaults to the file name
	// Reader overrides Path when set (tests).
	Reader io.Reader
	// Clock overrides time.Now (tests).
	Clock func() time.Time
	// Sleep overrides the pacing wait (tests).
	Sleep func(ctx context.Context, d time.Duration) bool
}

// Name implements Source.
func (r *Replay) Name() string {
	if r.Label != "" {
		return r.Label
	}
	return "replay:" + r.Path
}

// Run implements Source.
func (r *Replay) Run(ctx context.Context, out chan<- Event) {
	host := r.Name()
	now := r.Clock
	if now == nil {
		now = time.Now
	}
	sleep := r.Sleep
	if sleep == nil {
		sleep = func(ctx context.Context, d time.Duration) bool {
			select {
			case <-time.After(d):
				return true
			case <-ctx.Done():
				return false
			}
		}
	}

	var data []byte
	var err error
	if r.Reader != nil {
		data, err = io.ReadAll(r.Reader)
	} else {
		data, err = os.ReadFile(r.Path)
	}
	if err != nil {
		send(ctx, out, Event{Host: host, Err: err})
		return
	}
	send(ctx, out, Event{Host: host, Version: "replay", Status: "replaying " + r.Path})

	lines := bytes.Split(data, []byte("\n"))
	first := true
	for {
		for _, line := range lines {
			if len(bytes.TrimSpace(line)) == 0 {
				continue
			}
			if !first {
				if !sleep(ctx, r.Interval) {
					return
				}
			}
			first = false
			t := now()
			s, derr := Decode(line, t)
			if derr != nil {
				send(ctx, out, Event{Host: host, Err: derr, BadLine: true})
				continue
			}
			s.Timestamp = t.Format(time.RFC3339)
			send(ctx, out, Event{Host: host, Sample: s})
			if ctx.Err() != nil {
				return
			}
		}
		if !r.Loop {
			send(ctx, out, Event{Host: host, Status: "replay finished"})
			<-ctx.Done()
			return
		}
	}
}
