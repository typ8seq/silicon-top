// Package ring provides a fixed-capacity ring buffer and a time-stamped
// float series built on it. Both are safe for a single writer and readers
// on the same goroutine, which is how Bubble Tea's Update loop uses them.
package ring

import (
	"math"
	"time"
)

// Buffer is a fixed-capacity FIFO. Once full, Push overwrites the oldest
// element. Index 0 in At/Each is always the oldest element.
type Buffer[T any] struct {
	data  []T
	head  int // index of the oldest element
	count int
}

// New returns a Buffer holding at most capacity elements (minimum 1).
func New[T any](capacity int) *Buffer[T] {
	capacity = max(capacity, 1)
	return &Buffer[T]{data: make([]T, capacity)}
}

// Push appends v, evicting the oldest element when full.
func (b *Buffer[T]) Push(v T) {
	if b.count < len(b.data) {
		b.data[(b.head+b.count)%len(b.data)] = v
		b.count++
		return
	}
	b.data[b.head] = v
	b.head = (b.head + 1) % len(b.data)
}

// Len is the number of stored elements.
func (b *Buffer[T]) Len() int { return b.count }

// Cap is the capacity.
func (b *Buffer[T]) Cap() int { return len(b.data) }

// At returns the i-th oldest element. It panics when i is out of range.
func (b *Buffer[T]) At(i int) T {
	if i < 0 || i >= b.count {
		panic("ring: index out of range")
	}
	return b.data[(b.head+i)%len(b.data)]
}

// Latest returns the newest element and false when empty.
func (b *Buffer[T]) Latest() (T, bool) {
	var zero T
	if b.count == 0 {
		return zero, false
	}
	return b.At(b.count - 1), true
}

// Last returns up to n newest elements, oldest first, as a fresh slice.
func (b *Buffer[T]) Last(n int) []T {
	n = min(n, b.count)
	out := make([]T, n)
	for i := range n {
		out[i] = b.At(b.count - n + i)
	}
	return out
}

// Each calls fn for every element, oldest first, stopping when fn returns false.
func (b *Buffer[T]) Each(fn func(i int, v T) bool) {
	for i := range b.count {
		if !fn(i, b.At(i)) {
			return
		}
	}
}

// Reset empties the buffer without reallocating.
func (b *Buffer[T]) Reset() {
	b.head, b.count = 0, 0
}

// Point is one time-stamped float.
type Point struct {
	T time.Time
	V float64
}

// Series is a ring of Points with the statistics panels need.
type Series struct {
	*Buffer[Point]
}

// NewSeries returns a Series holding at most capacity points.
func NewSeries(capacity int) *Series {
	return &Series{Buffer: New[Point](capacity)}
}

// Add pushes (t, v).
func (s *Series) Add(t time.Time, v float64) {
	s.Push(Point{T: t, V: v})
}

// Values returns up to n newest values, oldest first.
func (s *Series) Values(n int) []float64 {
	pts := s.Last(n)
	out := make([]float64, len(pts))
	for i, p := range pts {
		out[i] = p.V
	}
	return out
}

// LatestValue returns the newest value or 0 when empty.
func (s *Series) LatestValue() float64 {
	p, ok := s.Latest()
	if !ok {
		return 0
	}
	return p.V
}

// Window returns values whose timestamp is within d of the newest point.
func (s *Series) Window(d time.Duration) []float64 {
	newest, ok := s.Latest()
	if !ok {
		return nil
	}
	cut := newest.T.Add(-d)
	var out []float64
	s.Each(func(_ int, p Point) bool {
		if !p.T.Before(cut) {
			out = append(out, p.V)
		}
		return true
	})
	return out
}

// Stats returns min, max and mean over all stored points. NaN values are
// skipped. An empty series yields zeros.
func (s *Series) Stats() (lo, hi, mean float64) {
	n := 0
	lo, hi = math.Inf(1), math.Inf(-1)
	var sum float64
	s.Each(func(_ int, p Point) bool {
		if math.IsNaN(p.V) {
			return true
		}
		n++
		sum += p.V
		lo = math.Min(lo, p.V)
		hi = math.Max(hi, p.V)
		return true
	})
	if n == 0 {
		return 0, 0, 0
	}
	return lo, hi, sum / float64(n)
}
