package mactop

import (
	"strings"
	"testing"
)

const extrasFrames = `P     1   0.1  0.2  34752 /sbin/launchd
P 45337   0,7  2.0 499712 /Applications/Google Chrome.app/Contents/MacOS/Google Chrome
P   777   0.0  0.0      0 (zombie)
P garbage
D en0
N en0 ip 192.168.1.20
N en0 mask 255.255.255.0
N en0 gateway 192.168.1.1
N en0 dhcp 192.168.1.1
N en0 dns 1.1.1.1
N en0 dns 2606:4700:4700::1111
N en7 ip 10.0.0.5
N en7 dhcp 
E 1
P 1 0.0 0.2 34752 /sbin/launchd
E 0
P 2 0.0 0.0 1 /bin/incomplete
`

func TestParseExtras(t *testing.T) {
	var got []*Extra
	if err := ParseExtras(strings.NewReader(extrasFrames), func(e *Extra) { got = append(got, e) }); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("frames = %d, want 2 (the incomplete one is dropped)", len(got))
	}
	ps := got[0].Processes
	if len(ps) != 3 || ps[1].Command != "Google Chrome" || ps[1].CPUPercent != 0.7 || ps[1].RSSKB != 499712 || ps[2].Command != "(zombie)" {
		t.Fatalf("processes = %+v", ps)
	}
	n := got[0].Net
	en0 := n.Interface("en0")
	if n.Default != "en0" || en0 == nil || en0.IP != "192.168.1.20" || en0.Gateway != "192.168.1.1" || en0.DHCP != "192.168.1.1" || len(en0.DNS) != 2 {
		t.Fatalf("net = %+v", n)
	}
	if en7 := n.Interface("en7"); en7 == nil || en7.DHCP != "" {
		t.Fatalf("en7 = %+v", en7)
	}
	if got[1].Net != nil {
		t.Fatal("a frame without network lines must leave Net nil")
	}
}

func TestMergeProcesses(t *testing.T) {
	all := []Process{{PID: 1, RSSKB: 10}, {PID: 2, RSSKB: 20, CPUPercent: 1}}
	live := []Process{{PID: 2, CPUPercent: 50, GPUMsPerS: 7}, {PID: 0, Command: "kernel_task"}}
	got := MergeProcesses(all, live)
	if len(got) != 3 || got[1].CPUPercent != 50 || got[1].GPUMsPerS != 7 || got[1].RSSKB != 20 {
		t.Fatalf("merged = %+v", got)
	}
	if all[1].CPUPercent != 1 {
		t.Fatal("input was modified")
	}
	if len(MergeProcesses(nil, live)) != 2 {
		t.Fatal("without extras the live list is used")
	}
}
