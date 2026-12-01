package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"

	"github.com/alecthomas/kong"

	"github.com/robinvdvleuten/beancount/diagnostic"
	"github.com/robinvdvleuten/beancount/ledgerload"
	"github.com/robinvdvleuten/beancount/parser"
)

type CheckCmd struct {
	File FileOrStdin `help:"Beancount input filename (use '-' for stdin, or omit for stdin)." arg:"" optional:""`
	JSON bool        `name:"json" help:"Output errors as JSON."`
}

func (cmd *CheckCmd) Run(ctx *kong.Context, globals *Globals) error {
	src, err := cmd.File.Source()
	if err != nil {
		if cmd.JSON && errors.Is(err, fs.ErrNotExist) {
			return writeJSONErrors(ctx.Stdout, []error{newMissingFileError(cmd.File.path())})
		}
		return err
	}

	runCtx, done := globals.start(ctx.Stderr)
	defer done()

	result, err := ledgerload.Load(runCtx, src)
	if cmd.JSON {
		return writeJSONErrors(ctx.Stdout, checkJSONErrors(result, err))
	}
	if err != nil {
		return cmd.File.reportLoadFailure(ctx.Stderr, loadFailureLabelled, err)
	}
	if errorCount := checkLedger(ctx.Stderr, result); errorCount > 0 {
		return ErrCommandFailed
	}

	printSuccess(ctx.Stdout, "Check passed")

	return nil
}

// checkLedger prints the load diagnostics and the validation errors of a
// loaded ledger, each in the context of the loaded file its position names.
// It returns how many errors it printed.
func checkLedger(stderr io.Writer, result *ledgerload.Result) int {
	for _, warning := range diagnostic.Warnings(result.LoadDiagnostics) {
		printInfof(stderr, "%s", warning)
	}
	// The load's errors are printed plain; the ledger's, each with its
	// directive or source lines, and counted.
	loadErrors, validationErrors := diagnostic.Errors(result.LoadDiagnostics), result.Ledger.Diagnostics()
	renderer := newLedgerErrorRenderer(result)
	for _, loadErr := range loadErrors {
		// A syntax error in the main file is shown in its source context,
		// like a failed load.
		if syntaxErr, ok := loadErr.(*parser.ParseError); ok && syntaxErr.Pos.Filename == result.Root {
			_, _ = fmt.Fprintln(stderr, renderer.Render(syntaxErr))
			continue
		}
		// A positioned error already starts with "path:line:", which editors
		// jump to only when it starts the line.
		if _, ok := loadErr.(diagnostic.Positioned); ok {
			_, _ = fmt.Fprintln(stderr, errorStyle.Render(loadErr.Error()))
			continue
		}
		printError(stderr, loadErr.Error())
	}

	if len(validationErrors) > 0 {
		_, _ = fmt.Fprintln(stderr, renderer.RenderAll(validationErrors))

		_, _ = fmt.Fprintln(stderr)
		total := len(validationErrors) + len(loadErrors)
		printError(stderr, fmt.Sprintf("%d validation error(s) found", total))
		return total
	}
	return len(loadErrors)
}
