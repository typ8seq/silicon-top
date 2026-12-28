package main

import (
	"testing"

	"github.com/typ8seq/silicon-top/internal/mactop"
)

func TestLiveSources(t *testing.T) {
	remotes := []string{"me@mini", "me@studio"}
	for name, tc := range map[string]struct {
		local     bool
		remotes   []string
		wantLocal bool
	}{
		"no flags":         {false, nil, true},
		"local only":       {true, nil, true},
		"remotes only":     {false, remotes, false},
		"local and remote": {true, remotes, true},
	} {
		t.Run(name, func(t *testing.T) {
			got := liveSources(tc.local, tc.remotes, mactop.Options{})
			if tc.wantLocal {
				if len(got) == 0 {
					t.Fatal("no sources")
				}
				if _, ok := got[0].(*mactop.Local); !ok {
					t.Fatalf("first source is %T, want *mactop.Local", got[0])
				}
				got = got[1:]
			}
			if len(got) != len(tc.remotes) {
				t.Fatalf("got %d remote sources, want %d", len(got), len(tc.remotes))
			}
			for i, s := range got {
				if r, ok := s.(*mactop.SSH); !ok || r.Host != tc.remotes[i] {
					t.Errorf("remote %d = %T %q, want %q", i, s, s.Name(), tc.remotes[i])
				}
			}
		})
	}
}
