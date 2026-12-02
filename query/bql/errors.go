package bql

import "fmt"

// ParseError is a statement beanquery's parser rejects as a syntax error.
// Offset is the byte offset where beanquery's parser fails, which is not
// always the offending token (see the parser's nameError).
type ParseError struct {
	Offset int
}

func (e *ParseError) Error() string {
	return fmt.Sprintf("syntax error at offset %d", e.Offset)
}

// ValueError is a statement beanquery's parser rejects with a Python
// exception rather than a syntax error: a date literal naming no date. It
// names no place in the statement.
type ValueError struct {
	Message string
}

func (e *ValueError) Error() string {
	return e.Message
}
