package cli

import (
	"fmt"

	"github.com/alecthomas/kong"

	"github.com/robinvdvleuten/beancount/ast"
	"github.com/robinvdvleuten/beancount/ledger"
	"github.com/robinvdvleuten/beancount/ledgerload"
	"github.com/robinvdvleuten/beancount/parser"
	"github.com/robinvdvleuten/beancount/printer"
)

// DoctorCmd provides doctor utilities for debugging beancount files.
type DoctorCmd struct {
	Lex         LexCmd         `cmd:"" help:"Show lexical tokens from a beancount file."`
	MissingOpen MissingOpenCmd `cmd:"" name:"missing_open" aliases:"missing-open" help:"Print the open directives a beancount file is missing."`
}

// LexCmd shows lexical tokens from a beancount file.
type LexCmd struct {
	File FileOrStdin `help:"Beancount input filename (use '-' for stdin, or omit for stdin)." arg:"" optional:""`
}

// Run executes the lex command.
func (cmd *LexCmd) Run(ctx *kong.Context, globals *Globals) error {
	if _, err := cmd.File.Source(); err != nil {
		return err
	}
	content, err := cmd.File.content()
	if err != nil {
		return fmt.Errorf("failed to read file: %w", err)
	}

	tokens := parser.NewLexer(content).ScanAll()

	for _, token := range tokens {
		if token.Type == parser.EOF {
			continue
		}

		content := token.String(content)

		_, _ = fmt.Fprintf(ctx.Stdout, "%-10s %d:%d    %q\n",
			token.Type.String(),
			token.Line,
			token.Column,
			content)
	}

	return nil
}

// MissingOpenCmd prints an open directive for every account the ledger uses
// without an open or close directive, like bean-doctor missing_open.
type MissingOpenCmd struct {
	File FileOrStdin `help:"Beancount input filename (use '-' for stdin, or omit for stdin)." arg:"" optional:""`
}

// Run executes the missing_open command.
func (cmd *MissingOpenCmd) Run(ctx *kong.Context, globals *Globals) error {
	src, err := cmd.File.Source()
	if err != nil {
		return err
	}

	runCtx, done := globals.start(ctx.Stderr)
	defer done()
	// Like bean-doctor, the ledger's load and validation errors are not
	// reported: a directive that fails validation is still applied, and so
	// still uses its accounts.
	result, err := ledgerload.Load(runCtx, src)
	if err != nil {
		return cmd.File.reportLoadFailure(ctx.Stderr, loadFailureLabelled, err)
	}

	opens := ledger.MissingOpens(result.AST)
	directives := make(ast.Directives, len(opens))
	for i, open := range opens {
		directives[i] = open
	}
	return printer.Print(runCtx, ctx.Stdout, directives)
}
