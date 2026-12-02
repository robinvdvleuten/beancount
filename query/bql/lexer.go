package bql

import (
	"bytes"
	"strings"
	"unicode"
	"unicode/utf8"
)

// lexer scans BQL query text into tokens. Whitespace (including newlines) is
// insignificant; queries may span multiple lines in the interactive shell.
type lexer struct {
	source []byte
	pos    int
}

// next scans and returns the next token, or an EOF token at end of input.
func (l *lexer) next() token {
	l.skipWhitespace()

	start := l.pos
	if start >= len(l.source) {
		return token{typ: EOF, start: start, end: start}
	}
	c := l.source[start]

	switch {
	case isLetter(c) || c == '_':
		return l.scanIdent(start)
	case isDigit(c):
		return l.scanNumberOrDate(start)
	case c == '.' && start+1 < len(l.source) && isDigit(l.source[start+1]):
		// A leading dot belongs to the number, as in beanquery's
		// [0-9]*\.[0-9]+ rule. Numbers carry no sign: - and + are
		// operators, so 1 -2 is a subtraction.
		return l.scanNumber(start)
	case c == '"' || c == '\'':
		return l.scanString(c, start)
	case c == '#':
		return l.scanTable(start)
	}

	l.pos++
	tok := func(t TokenType) token {
		return token{typ: t, start: start, end: l.pos}
	}
	// followedBy consumes c when it is the next byte.
	followedBy := func(c byte) bool {
		if l.pos < len(l.source) && l.source[l.pos] == c {
			l.pos++
			return true
		}
		return false
	}

	switch c {
	case '(':
		return tok(LPAREN)
	case ')':
		return tok(RPAREN)
	case ',':
		return tok(COMMA)
	case ';':
		return tok(SEMICOLON)
	case '*':
		return tok(ASTERISK)
	case '/':
		return tok(SLASH)
	case '+':
		return tok(PLUS)
	case '-':
		return tok(MINUS)
	case '~':
		return tok(TILDE)
	case '.':
		// A dot before a digit starts a number, above.
		return tok(DOT)
	case '[':
		return tok(LBRACKET)
	case ']':
		return tok(RBRACKET)
	case '=':
		return tok(EQ)
	case '%':
		return tok(PERCENT)
	case '!':
		if followedBy('=') {
			return tok(NE)
		}
		if followedBy('~') {
			return tok(NOTTILDE)
		}
	case '?':
		if followedBy('~') {
			return tok(QTILDE)
		}
	case '<':
		if followedBy('=') {
			return tok(LTE)
		}
		return tok(LT)
	case '>':
		if followedBy('=') {
			return tok(GTE)
		}
		return tok(GT)
	}

	return tok(ILLEGAL)
}

// scanName advances over the rest of beanquery's [a-zA-Z_][a-zA-Z0-9_]*
// rule.
func (l *lexer) scanName() {
	for l.pos < len(l.source) && (isLetter(l.source[l.pos]) || isDigit(l.source[l.pos]) || l.source[l.pos] == '_') {
		l.pos++
	}
}

func (l *lexer) scanIdent(start int) token {
	l.scanName()
	typ := IDENT
	if kw, ok := keywords[strings.ToUpper(string(l.source[start:l.pos]))]; ok {
		typ = kw
	}
	return token{typ: typ, start: start, end: l.pos}
}

// scanTable scans beanquery's #([a-zA-Z_][a-zA-Z0-9_]*)? rule: a # and the
// name of a Table, if one follows it at once.
func (l *lexer) scanTable(start int) token {
	l.pos++ // #
	if l.pos < len(l.source) && (isLetter(l.source[l.pos]) || l.source[l.pos] == '_') {
		l.scanName()
	}
	return token{typ: TABLE, start: start, end: l.pos}
}

// scanNumberOrDate scans an INTEGER, DECIMAL, or DATE token. Date literals
// are detected by shape, beanquery's \d\d\d\d-\d\d-\d\d rule; the parser
// checks the date exists.
func (l *lexer) scanNumberOrDate(start int) token {
	if isDateShape(l.source[start:]) {
		l.pos = start + dateLen
		return token{typ: DATE, start: start, end: l.pos}
	}
	return l.scanNumber(start)
}

const dateLen = len("2006-01-02")

// isDateShape reports whether b starts with four digits, a dash, two
// digits, a dash and two digits.
func isDateShape(b []byte) bool {
	if len(b) < dateLen {
		return false
	}
	for i, c := range b[:dateLen] {
		if i == 4 || i == 7 {
			if c != '-' {
				return false
			}
		} else if !isDigit(c) {
			return false
		}
	}
	return true
}

// scanNumber scans the digits of an INTEGER, or a DECIMAL when a dot
// follows; either side of the dot may be empty (2. and .5).
func (l *lexer) scanNumber(start int) token {
	digits := func() {
		for l.pos < len(l.source) && isDigit(l.source[l.pos]) {
			l.pos++
		}
	}
	digits()
	typ := INTEGER
	if l.pos < len(l.source) && l.source[l.pos] == '.' {
		typ = DECIMAL
		l.pos++
		digits()
	}
	return token{typ: typ, start: start, end: l.pos}
}

// scanString scans a quoted string, beanquery's string rule:
//
//	"[^"]*"|'(?:[^']|'')*'
//
// A single-quoted string runs on over a doubled quote, a double-quoted one
// ends at its first closing quote. There are no escape sequences, and the
// token keeps the raw text, doubled quotes included, which is the string's
// value. A doubled quote in a quoted identifier ("a""b") lexes as adjacent
// strings, which the parser joins (parser.quotedIdent).
func (l *lexer) scanString(quote byte, start int) token {
	l.pos++ // opening quote
	for l.pos < len(l.source) {
		if l.source[l.pos] != quote {
			l.pos++
			continue
		}
		if quote == '\'' && l.pos+1 < len(l.source) && l.source[l.pos+1] == '\'' {
			l.pos += 2
			continue
		}
		l.pos++ // closing quote
		return token{typ: STRING, start: start, end: l.pos}
	}
	// Unterminated string; report the whole remainder as illegal.
	return token{typ: ILLEGAL, start: start, end: l.pos}
}

// skipWhitespace skips white space, what beanquery's \s matches (IsSpace),
// an end-of-line comment and a block comment, in any order.
func (l *lexer) skipWhitespace() {
	for l.pos < len(l.source) {
		if end := l.blockCommentEnd(); end > 0 {
			l.pos = end
			continue
		}
		if l.source[l.pos] == ';' {
			if !l.atComment() {
				return
			}
			for l.pos < len(l.source) && l.source[l.pos] != '\n' {
				l.pos++
			}
			continue
		}
		r, size := utf8.DecodeRune(l.source[l.pos:])
		if !IsSpace(r) {
			return
		}
		l.pos += size
	}
}

// IsSpace reports whether r is white space to Python: what str.isspace
// and a str pattern's \s match, which adds \x1c to \x1f to Go's white
// space.
func IsSpace(r rune) bool {
	return unicode.IsSpace(r) || r >= '\x1c' && r <= '\x1f'
}

// blockCommentEnd returns the offset just past the block comment at the
// current position, or 0 when none starts there. beanquery's comments
// pattern, /\*([^*]|[\r\n]|(\*+([^*\/]|[\r\n])))*\*+/, ends a comment at
// the first */ after its /*, across lines; an unterminated /* is no
// comment, so its / is a token and the parser reports the syntax error.
func (l *lexer) blockCommentEnd() int {
	if !bytes.HasPrefix(l.source[l.pos:], []byte("/*")) {
		return 0
	}
	end := bytes.Index(l.source[l.pos+2:], []byte("*/"))
	if end < 0 {
		return 0
	}
	return l.pos + 2 + end + 2
}

// atComment reports whether the ; at the current position starts
// beanquery's end-of-line comment, ;[^\n]*?$ without re.MULTILINE: one that
// runs to the end of the text, or to a newline that ends it. Any other ;
// is a token, which may end the statement.
func (l *lexer) atComment() bool {
	newline := bytes.IndexByte(l.source[l.pos:], '\n')
	return newline < 0 || l.pos+newline == len(l.source)-1
}

func isLetter(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func isDigit(c byte) bool {
	return c >= '0' && c <= '9'
}
