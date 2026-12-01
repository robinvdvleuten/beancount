package cli

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/robinvdvleuten/beancount/telemetry"
)

// ErrCommandFailed is what a command returns once it has reported its
// failure on stderr: main exits with status 1 and prints nothing more.
var ErrCommandFailed = errors.New("command failed")

// Globals defines global flags available to all commands.
type Globals struct {
	Telemetry bool `help:"Show timing telemetry for operations."`

	// BuildVersion and BuildCommit name the build, which main sets and the
	// web interface shows.
	BuildVersion string `kong:"-"`
	BuildCommit  string `kong:"-"`
}

// start returns the context a command runs in and the function it defers.
// With --telemetry the context collects timings, which the function
// reports on stderr.
func (g *Globals) start(stderr io.Writer) (context.Context, func()) {
	ctx := context.Background()
	if !g.Telemetry {
		return ctx, func() {}
	}
	collector := telemetry.NewTimingCollector()
	return telemetry.WithCollector(ctx, collector), func() {
		_, _ = fmt.Fprintln(stderr)
		collector.Report(stderr)
	}
}

type Commands struct {
	Globals

	Check  CheckCmd  `cmd:"" help:"Parse, check and realize a beancount input file."`
	Doctor DoctorCmd `cmd:"" help:"Doctor utilities for debugging beancount files."`
	Format FormatCmd `cmd:"" help:"Format a beancount file to align numbers and currencies."`
	Import ImportCmd `cmd:"" help:"Run an Importer on a statement and print the directives it extracts."`
	Query  QueryCmd  `cmd:"" help:"Run a BQL query against a beancount input file."`
	Web    WebCmd    `cmd:"" help:"Start a web server."`
}
