// Package telemetry times operations as a tree, for --telemetry.
//
// A Collector travels in the context, so instrumented code needs no extra
// parameter and costs nothing when no collector is set:
//
//	timer := telemetry.FromContext(ctx).Start("loader.parse main.beancount")
//	defer timer.End()
//
// A timer started while another is running nests under it, so timers end in
// the reverse of the order they started in, and one collector times one
// goroutine's work.
package telemetry

import (
	"context"
	"io"
	"sync"
	"time"
)

// Collector times operations.
type Collector interface {
	// Start begins timing an operation, nested under the one still running.
	Start(name string) Timer

	// StartCounted is Start for an operation over count items, which the
	// report states with their rate (unit names the items: "directives").
	StartCounted(name string, count int, unit string) Timer

	// Report writes the timings collected so far.
	Report(w io.Writer)
}

// Timer is a running operation.
type Timer interface {
	// End stops the timer.
	End()
}

type collectorKey struct{}

// WithCollector returns a context whose FromContext is collector.
func WithCollector(ctx context.Context, collector Collector) context.Context {
	return context.WithValue(ctx, collectorKey{}, collector)
}

// FromContext returns the context's collector, or one that does nothing.
func FromContext(ctx context.Context) Collector {
	if collector, ok := ctx.Value(collectorKey{}).(Collector); ok {
		return collector
	}
	return noOp{}
}

type noOp struct{}

func (noOp) Start(string) Timer                     { return noOp{} }
func (noOp) StartCounted(string, int, string) Timer { return noOp{} }
func (noOp) Report(io.Writer)                       {}
func (noOp) End()                                   {}

// TimingCollector collects timings as a tree and reports them nested.
type TimingCollector struct {
	mu      sync.Mutex
	roots   []*timerNode
	current *timerNode
}

// timerNode is one timed operation. It is its own Timer.
type timerNode struct {
	collector *TimingCollector
	name      string
	count     int
	unit      string
	start     time.Time
	end       time.Time
	parent    *timerNode
	children  []*timerNode
}

// NewTimingCollector returns an empty collector.
func NewTimingCollector() *TimingCollector {
	return &TimingCollector{}
}

func (c *TimingCollector) Start(name string) Timer {
	return c.StartCounted(name, 0, "")
}

func (c *TimingCollector) StartCounted(name string, count int, unit string) Timer {
	c.mu.Lock()
	defer c.mu.Unlock()

	node := &timerNode{collector: c, name: name, count: count, unit: unit, start: time.Now(), parent: c.current}
	if c.current == nil {
		c.roots = append(c.roots, node)
	} else {
		c.current.children = append(c.current.children, node)
	}
	c.current = node
	return node
}

func (n *timerNode) End() {
	n.collector.mu.Lock()
	defer n.collector.mu.Unlock()

	n.end = time.Now()
	n.collector.current = n.parent
}

func (c *TimingCollector) Report(w io.Writer) {
	c.mu.Lock()
	defer c.mu.Unlock()

	for _, root := range c.roots {
		formatTimingTree(w, root)
	}
}
