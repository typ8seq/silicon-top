package ring

import (
	"math/rand"
	"testing"
	"time"
)

func TestBufferFillAndWrap(t *testing.T) {
	b := New[int](3)
	if b.Len() != 0 || b.Cap() != 3 {
		t.Fatalf("fresh buffer len=%d cap=%d", b.Len(), b.Cap())
	}
	if _, ok := b.Latest(); ok {
		t.Fatal("empty buffer should report no latest")
	}
	for i := 1; i <= 5; i++ {
		b.Push(i)
	}
	if b.Len() != 3 {
		t.Fatalf("len after wrap = %d", b.Len())
	}
	got := b.Last(10)
	want := []int{3, 4, 5}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("Last = %v, want %v", got, want)
		}
	}
	if v, _ := b.Latest(); v != 5 {
		t.Errorf("Latest = %d", v)
	}
	if b.At(0) != 3 {
		t.Errorf("At(0) = %d, want oldest (3)", b.At(0))
	}
	b.Reset()
	if b.Len() != 0 {
		t.Error("Reset did not empty buffer")
	}
}

func TestBufferMinimumCapacity(t *testing.T) {
	b := New[string](0)
	b.Push("a")
	b.Push("b")
	if b.Cap() != 1 || b.Len() != 1 {
		t.Fatalf("cap=%d len=%d", b.Cap(), b.Len())
	}
	if v, _ := b.Latest(); v != "b" {
		t.Errorf("Latest = %q", v)
	}
}

func TestBufferEachStops(t *testing.T) {
	b := New[int](5)
	for i := range 5 {
		b.Push(i)
	}
	seen := 0
	b.Each(func(i int, v int) bool {
		if i != v {
			t.Errorf("index %d holds %d", i, v)
		}
		seen++
		return seen < 2
	})
	if seen != 2 {
		t.Errorf("Each visited %d, want 2", seen)
	}
}

func TestBufferAtPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("At out of range should panic")
		}
	}()
	New[int](2).At(0)
}

// Property: after any sequence of pushes, Last(cap) equals the tail of the
// pushed sequence.
func TestBufferMatchesSliceModel(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	for trial := range 200 {
		capacity := 1 + rng.Intn(20)
		b := New[int](capacity)
		var model []int
		for range rng.Intn(100) {
			v := rng.Int()
			b.Push(v)
			model = append(model, v)
			if len(model) > capacity {
				model = model[1:]
			}
		}
		got := b.Last(capacity)
		if len(got) != len(model) {
			t.Fatalf("trial %d: len %d != %d", trial, len(got), len(model))
		}
		for i := range model {
			if got[i] != model[i] {
				t.Fatalf("trial %d: mismatch at %d", trial, i)
			}
		}
	}
}

func TestSeriesStatsAndWindow(t *testing.T) {
	s := NewSeries(100)
	if lo, hi, mean := s.Stats(); lo != 0 || hi != 0 || mean != 0 {
		t.Errorf("empty stats = %v %v %v", lo, hi, mean)
	}
	if s.Window(time.Second) != nil {
		t.Error("empty window should be nil")
	}
	t0 := time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC)
	for i := range 10 {
		s.Add(t0.Add(time.Duration(i)*time.Second), float64(i))
	}
	lo, hi, mean := s.Stats()
	if lo != 0 || hi != 9 || mean != 4.5 {
		t.Errorf("stats = %v %v %v", lo, hi, mean)
	}
	if s.LatestValue() != 9 {
		t.Errorf("LatestValue = %v", s.LatestValue())
	}
	w := s.Window(3 * time.Second)
	if len(w) != 4 || w[0] != 6 {
		t.Errorf("Window(3s) = %v", w)
	}
	vals := s.Values(3)
	if len(vals) != 3 || vals[0] != 7 {
		t.Errorf("Values(3) = %v", vals)
	}
}
