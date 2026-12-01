// Package cli provides common utilities for building command-line interfaces.
package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/alecthomas/kong"
	"github.com/charmbracelet/huh"
	"github.com/charmbracelet/lipgloss"
	"golang.org/x/term"

	"github.com/robinvdvleuten/beancount/loader"
)

var (
	successSymbol = "✓"
	errorSymbol   = "✗"
	infoSymbol    = "→"

	successStyle = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#00D787", Dark: "#00D787"})
	errorStyle   = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#FF5F87", Dark: "#FF5F87"})
	infoStyle    = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#5FAFFF", Dark: "#5FAFFF"})
	pathStyle    = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#00D7D7", Dark: "#00D7D7"})
)

func printSuccess(w io.Writer, message string) {
	_, _ = fmt.Fprintf(w, "%s %s\n",
		successStyle.Render(successSymbol),
		message,
	)
}

func printError(w io.Writer, message string) {
	_, _ = fmt.Fprintf(w, "%s %s\n",
		errorStyle.Render(errorSymbol),
		errorStyle.Render(message),
	)
}

func printInfof(w io.Writer, format string, args ...any) {
	formatted := fmt.Sprintf(format, args...)
	_, _ = fmt.Fprintf(w, "%s %s\n",
		infoStyle.Render(infoSymbol),
		formatted,
	)
}

// promptYesNo prompts the user with a yes/no question.
// Returns false by default if stdin is not a terminal.
func promptYesNo(question string) (bool, error) {
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return false, nil
	}

	var confirm bool

	form := huh.NewConfirm().
		Title(question).
		WithButtonAlignment(lipgloss.Left).
		Value(&confirm)

	err := form.Run()
	if err != nil {
		return false, fmt.Errorf("failed to read response: %w", err)
	}

	return confirm, nil
}

// FileOrStdin is a ledger argument: a file path, or stdin when it is "-"
// or left out.
type FileOrStdin struct {
	// Filename is the argument as given.
	Filename string

	stdin     []byte
	stdinRead bool
}

// Decode implements kong.MapperValue.
func (f *FileOrStdin) Decode(ctx *kong.DecodeContext) error {
	return ctx.Scan.PopValueInto("filename", &f.Filename)
}

// IsStdin reports whether the ledger is read from stdin.
func (f *FileOrStdin) IsStdin() bool {
	return f.Filename == "" || f.Filename == "-"
}

// path returns the file the ledger loads as: its absolute path, or for
// stdin /dev/stdin (loader.Stdin).
func (f *FileOrStdin) path() string {
	if f.IsStdin() {
		return loader.Stdin(nil).Path
	}
	absPath, err := filepath.Abs(f.Filename)
	if err != nil {
		return f.Filename
	}
	return absPath
}

// Source returns what the loader reads: the file at its absolute path, or
// stdin, read on the first call, which loads like bean-check /dev/stdin
// (loader.Stdin). Its error is a file that does not exist or stdin that
// cannot be read.
func (f *FileOrStdin) Source() (loader.Source, error) {
	if !f.IsStdin() {
		if _, err := os.Stat(f.Filename); err != nil {
			return loader.Source{}, err
		}
		return loader.Source{Path: f.path()}, nil
	}
	contents, err := f.readStdin()
	if err != nil {
		return loader.Source{}, err
	}
	return loader.Stdin(contents), nil
}

// readStdin returns all of stdin, read on the first call.
func (f *FileOrStdin) readStdin() ([]byte, error) {
	if !f.stdinRead {
		contents, err := io.ReadAll(os.Stdin)
		if err != nil {
			return nil, fmt.Errorf("failed to read from stdin: %w", err)
		}
		f.stdin, f.stdinRead = contents, true
	}
	return f.stdin, nil
}

// content returns the ledger's text: stdin, or the file.
func (f *FileOrStdin) content() ([]byte, error) {
	if f.IsStdin() {
		return f.readStdin()
	}
	return os.ReadFile(f.Filename)
}

// errorRenderer returns a renderer that shows errors in content, the text
// of this file, under the filename LoadResult gives its positions.
func (f *FileOrStdin) errorRenderer(content []byte) *ErrorRenderer {
	return NewErrorRenderer(map[string][]byte{f.path(): content})
}
