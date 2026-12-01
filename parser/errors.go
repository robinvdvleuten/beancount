package parser

import (
	"fmt"
	"strings"

	"github.com/robinvdvleuten/beancount/ast"
)

// ParseError represents an error that occurred during parsing.
type ParseError struct {
	Pos ast.Position
	Msg string // The message without its Error line
	// Kept reports that the directive the error is in stays in the AST,
	// as beancount's parser reports some errors and keeps the directive.
	Kept bool

	// raisedAt is the offset beancount's grammar raises the error at when
	// that is before Pos: the end of a header's line, for a header that
	// goes on on the next line. The tokens read since the last error are
	// counted up to there. Zero means Pos.
	raisedAt int
}

// ParseErrors lists a source's syntax errors in source order. The parser
// drops the directive each one is in, unless the error is Kept, and returns
// it with the AST of the rest.
type ParseErrors []*ParseError

func (e ParseErrors) Error() string {
	var b strings.Builder
	for i, err := range e {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(err.Error())
	}
	return b.String()
}

// FirstDropping returns the first error that drops its directive, nil when
// every one keeps it and the AST holds the whole source.
func (e ParseErrors) FirstDropping() *ParseError {
	for _, err := range e {
		if !err.Kept {
			return err
		}
	}
	return nil
}

// Unwrap lets errors.As find each *ParseError.
func (e ParseErrors) Unwrap() []error {
	errs := make([]error, len(e))
	for i, err := range e {
		errs[i] = err
	}
	return errs
}

func (e *ParseError) Error() string {
	return fmt.Sprintf("%s: %s", e.Pos, e.Msg)
}

// Kind names the kind of error.
func (e *ParseError) Kind() string { return "ParseError" }

// Message is the error's text without its Error line.
func (e *ParseError) Message() string { return e.Msg }

func (e *ParseError) GetPosition() ast.Position {
	return e.Pos
}

func newErrorf(pos ast.Position, format string, args ...any) *ParseError {
	return &ParseError{Pos: pos, Msg: fmt.Sprintf(format, args...)}
}

// kept marks the error as one that leaves its directive in the AST.
func (e *ParseError) kept() *ParseError {
	e.Kept = true
	return e
}

// rejected is the error of a directive beancount's grammar reads to its end
// and then turns down in its rule, such as a transaction with more than two
// strings. It is no syntax error: the directive is dropped, and what follows
// is read as after any other directive.
type rejected struct{ error }

func (r rejected) Unwrap() error { return r.error }
