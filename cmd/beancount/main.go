package main

import (
	"cmp"
	"errors"
	"fmt"
	"os"

	"github.com/alecthomas/kong"
	"github.com/robinvdvleuten/beancount/cli"
)

var (
	// Version contains the application version number. It's set via ldflags
	// when building.
	Version = ""

	// CommitSHA contains the SHA of the commit that this application was built
	// against. It's set via ldflags when building.
	CommitSHA = ""

	cliStruct struct {
		Version kong.VersionFlag `help:"Show version information"`
		cli.Commands
	}
)

func main() {
	cliStruct.BuildVersion = cmp.Or(Version, "dev")
	cliStruct.BuildCommit = cmp.Or(CommitSHA, "local")

	version := cliStruct.BuildVersion
	if CommitSHA != "" {
		version = fmt.Sprintf("%s (%s)", version, CommitSHA)
	}

	ctx := kong.Parse(&cliStruct,
		kong.Vars{
			"version": version,
		},
		kong.Name("beancount"),
		kong.Description("A beancount file parser and formatter."),
		kong.UsageOnError(),
		kong.Bind(&cliStruct.Globals),
	)

	err := ctx.Run()

	// The command has reported its failure already.
	if errors.Is(err, cli.ErrCommandFailed) {
		os.Exit(1)
	}

	ctx.FatalIfErrorf(err)
}
