package mactop

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"
)

// MaxLineBytes bounds a single NDJSON line. mactop lines carry up to 100
// listening ports plus the Thunderbolt tree, so they can run to a few hundred
// kilobytes on busy machines. 4 MiB leaves ample headroom.
const MaxLineBytes = 4 << 20

// ErrEmptyLine is returned for blank lines; callers normally skip these.
var ErrEmptyLine = errors.New("mactop: empty line")

// Decode parses one NDJSON line into a Sample. Lines that are not a JSON
// object (for example mactop's JSON-array wrapper when --count is used, or a
// stray stderr line) fail with a descriptive error.
func Decode(line []byte, received time.Time) (*Sample, error) {
	line = bytes.TrimSpace(line)
	if len(line) == 0 {
		return nil, ErrEmptyLine
	}
	// Tolerate array framing in case someone pipes `--count N` output through.
	line = bytes.TrimPrefix(line, []byte("["))
	line = bytes.TrimSuffix(line, []byte("]"))
	line = bytes.TrimSuffix(bytes.TrimSpace(line), []byte(","))
	if len(line) == 0 || line[0] != '{' {
		return nil, fmt.Errorf("mactop: line is not a JSON object: %q", truncate(line, 60))
	}
	var s Sample
	if err := json.Unmarshal(line, &s); err != nil {
		return nil, fmt.Errorf("mactop: decode: %w", err)
	}
	s.Received = received
	if err := s.Validate(); err != nil {
		return nil, err
	}
	return &s, nil
}

// Validate applies the structural invariants silicon-top relies on. It is
// deliberately lenient: it rejects only lines that cannot be rendered at all.
func (s *Sample) Validate() error {
	if s.Timestamp == "" {
		return errors.New("mactop: sample has no timestamp")
	}
	if s.SystemInfo.CoreCount == 0 && len(s.CoreUsages) == 0 {
		return errors.New("mactop: sample has no cores")
	}
	for name, v := range map[string][]float64{"ecpu_usage": s.ECPUUsage, "pcpu_usage": s.PCPUUsage, "scpu_usage": s.SCPUUsage} {
		if len(v) != 0 && len(v) != 2 {
			return fmt.Errorf("mactop: %s must be [freq_mhz, active_pct], got %d elements", name, len(v))
		}
	}
	return nil
}

// NewScanner returns a bufio.Scanner sized for mactop lines.
func NewScanner(r io.Reader) *bufio.Scanner {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64<<10), MaxLineBytes)
	return sc
}

// ReadAll decodes every line of r. Bad lines are collected rather than
// aborting the read; the returned error is non-nil only if the reader itself
// failed. Useful for tests and fixture inspection.
func ReadAll(r io.Reader) (samples []*Sample, bad []error, err error) {
	sc := NewScanner(r)
	now := time.Now()
	for sc.Scan() {
		s, derr := Decode(sc.Bytes(), now)
		if errors.Is(derr, ErrEmptyLine) {
			continue
		}
		if derr != nil {
			bad = append(bad, derr)
			continue
		}
		samples = append(samples, s)
	}
	return samples, bad, sc.Err()
}

func truncate(b []byte, n int) string {
	if len(b) <= n {
		return string(b)
	}
	return string(b[:n]) + "…"
}
