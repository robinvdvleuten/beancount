package telemetry

import (
	"bytes"
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"
)

// durations replaces each reported duration, which varies by run.
var durations = regexp.MustCompile(`: ~?[0-9.]+(µs|ms|s)\n`)

func report(c Collector) string {
	var buf bytes.Buffer
	c.Report(&buf)
	return durations.ReplaceAllString(buf.String(), ": T\n")
}

func TestFromContextWithoutCollectorCollectsNothing(t *testing.T) {
	collector := FromContext(context.Background())
	collector.Start("anything").End()
	collector.StartCounted("anything", 3, "items").End()
	assert.Equal(t, "", report(collector))
}

func TestFromContextReturnsTheCollector(t *testing.T) {
	collector := NewTimingCollector()
	ctx := WithCollector(context.Background(), collector)
	assert.Equal[Collector](t, collector, FromContext(ctx))
}

func TestTimersNestUnderTheOneStillRunning(t *testing.T) {
	collector := NewTimingCollector()

	root := collector.Start("check")
	load := collector.Start("load")
	collector.Start("parse").End()
	collector.Start("merge").End()
	load.End()
	collector.Start("process").End()
	root.End()
	collector.Start("second root").End()

	assert.Equal(t, `check: T
├─ load: T
│  ├─ parse: T
│  └─ merge: T
└─ process: T
second root: T
`, report(collector))
}

func TestCountedTimerReportsItsRate(t *testing.T) {
	collector := NewTimingCollector()
	root := collector.Start("root")
	counted := collector.StartCounted("validate", 4, "transactions")
	time.Sleep(time.Millisecond)
	counted.End()
	root.End()

	assert.True(t, regexp.MustCompile(`└─ validate \(4 transactions, [0-9.]+/ms, \S+ avg\): T\n`).MatchString(report(collector)), report(collector))
}

func TestFormatDuration(t *testing.T) {
	tests := []struct {
		duration time.Duration
		want     string
	}{
		// Microsecond precision for < 1ms
		{100 * time.Microsecond, "100µs"},
		{500 * time.Microsecond, "500µs"},
		{999 * time.Microsecond, "999µs"},
		// Exact milliseconds (no rounding indicator)
		{1 * time.Millisecond, "1ms"},
		{10 * time.Millisecond, "10ms"},
		{100 * time.Millisecond, "100ms"},
		{999 * time.Millisecond, "999ms"},
		// Rounded milliseconds (with ~ indicator when precision lost >= 50µs)
		{1*time.Millisecond + 50*time.Microsecond, "~1ms"},
		{1*time.Millisecond + 100*time.Microsecond, "~1ms"},
		{1*time.Millisecond + 142*time.Microsecond, "~1ms"},
		{5*time.Millisecond + 500*time.Microsecond, "~6ms"}, // 5.5ms rounds up to 6ms
		// Below rounding threshold (no ~ indicator)
		{1*time.Millisecond + 49*time.Microsecond, "1ms"},
		{1*time.Millisecond + 25*time.Microsecond, "1ms"},
		// Seconds
		{1 * time.Second, "1.00s"},
		{1500 * time.Millisecond, "1.50s"},
		{2 * time.Second, "2.00s"},
	}

	for _, tt := range tests {
		got := formatDuration(tt.duration)
		assert.Equal(t, tt.want, got, "formatDuration mismatch")
	}
}
