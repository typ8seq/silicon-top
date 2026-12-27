package widgets

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

var plain = lipgloss.NewStyle()

func TestBar(t *testing.T) {
	if got := Bar(0.5, 10, plain, plain); got != "█████░░░░░" {
		t.Errorf("Bar(0.5) = %q", got)
	}
	if got := Bar(2, 4, plain, plain); got != "████" {
		t.Errorf("Bar(>1) = %q", got)
	}
	if got := Bar(-1, 4, plain, plain); got != "░░░░" {
		t.Errorf("Bar(<0) = %q", got)
	}
	if Bar(0.5, 0, plain, plain) != "" {
		t.Error("zero width")
	}
}

func TestSpark(t *testing.T) {
	got := Spark([]float64{0, 50, 100}, 5, 0, 100, plain)
	if ansi.StringWidth(got) != 5 {
		t.Errorf("width = %d", ansi.StringWidth(got))
	}
	if !strings.HasPrefix(got, "  ") || !strings.HasSuffix(got, "█") {
		t.Errorf("Spark = %q; expected left padding and full block last", got)
	}
	if r := []rune(got); r[2] != '▁' || r[3] != '▅' {
		t.Errorf("levels wrong: %q", got)
	}
	// autoscale anchors at zero and uses the data max
	got = Spark([]float64{5, 10}, 2, 0, 0, plain)
	if got != "▅█" {
		t.Errorf("autoscale = %q", got)
	}
	// longer than width keeps the newest
	got = Spark([]float64{100, 0, 0}, 2, 0, 100, plain)
	if got != "▁▁" {
		t.Errorf("truncate oldest = %q", got)
	}
	if Spark(nil, 3, 0, 0, plain) != "   " {
		t.Error("empty data should render blanks")
	}
}

func TestSparkRange(t *testing.T) {
	got := SparkRange([]float64{40, 41, 42}, 3, plain)
	if got != "▁▅█" {
		t.Errorf("range-scaled = %q", got)
	}
	if got := SparkRange([]float64{40, 40}, 4, plain); got != "  ▄▄" {
		t.Errorf("flat = %q", got)
	}
	if SparkRange(nil, 2, plain) != "  " {
		t.Error("empty")
	}
}

func TestStackShape(t *testing.T) {
	layers := [][]float64{
		{1, 2, 4}, // bottom
		{1, 2, 4}, // top
	}
	lines := Stack(layers, 5, 4, []lipgloss.Style{plain, plain}, plain)
	if len(lines) != 4 {
		t.Fatalf("lines = %d", len(lines))
	}
	for i, l := range lines {
		if ansi.StringWidth(l) != 5 {
			t.Errorf("line %d width %d: %q", i, ansi.StringWidth(l), l)
		}
	}
	// newest column (rightmost) is the peak: fully filled top to bottom
	for i, l := range lines {
		if r := []rune(l); r[4] != '█' {
			t.Errorf("peak column row %d = %q, want full", i, string(r[4]))
		}
	}
	// oldest two columns are blank (no data)
	for _, l := range lines {
		if r := []rune(l); r[0] != ' ' || r[1] != ' ' {
			t.Errorf("history padding missing: %q", l)
		}
	}
	// the first data column (total 2 of peak 8) fills a quarter: bottom row only
	top := []rune(lines[0])
	bottom := []rune(lines[3])
	if top[2] != ' ' || bottom[2] == ' ' {
		t.Errorf("quarter column wrong: top=%q bottom=%q", string(top[2]), string(bottom[2]))
	}
}

func TestStackHandlesZeroAndNegative(t *testing.T) {
	lines := Stack([][]float64{{0, 0}, {-1, 0}}, 3, 2, []lipgloss.Style{plain}, plain)
	for _, l := range lines {
		if strings.TrimSpace(l) != "" {
			t.Errorf("all-zero stack should be blank: %q", l)
		}
	}
	if Stack(nil, 0, 0, nil, plain) != nil {
		t.Error("zero size")
	}
}

func TestUnits(t *testing.T) {
	cases := []struct{ got, want string }{
		{Bytes(512), "512 B"},
		{Bytes(1536), "1.5 KB"},
		{Bytes(11889805), "11.3 MB"},
		{Bytes(17179869184), "16.0 GB"},
		{BytesRate(574003), "561 KB/s"},
		{KBRate(308.49), "308 KB/s"},
		{Watts(3.8173), "3.82W"},
		{Watts(50.91), "50.9W"},
		{Watts(140), "140W"},
		{MHz(2394), "2.39GHz"},
		{MHz(832), "832MHz"},
		{Celsius(37.9), "38°C"},
		{Pct(9.8043), "  9.8%"},
		{GBs(16.66), "16.7 GB/s"},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("got %q want %q", c.got, c.want)
		}
	}
}

func TestTextHelpers(t *testing.T) {
	if got := Fit("abc", 5); got != "abc  " {
		t.Errorf("Fit pad = %q", got)
	}
	if got := Fit("abcdef", 4); got != "abc…" {
		t.Errorf("Fit trunc = %q", got)
	}
	if got := Right("ab", 4); got != "  ab" {
		t.Errorf("Right = %q", got)
	}
	if got := Join("l", "r", 5); got != "l   r" {
		t.Errorf("Join = %q", got)
	}
	styled := lipgloss.NewStyle().Bold(true).Render("xy")
	if ansi.StringWidth(Fit(styled, 4)) != 4 {
		t.Error("Fit must be ANSI aware")
	}
	ls := Lines("a\nb", 3, 3)
	if len(ls) != 3 || ls[0] != "a  " || ls[2] != "   " {
		t.Errorf("Lines = %q", ls)
	}
}
