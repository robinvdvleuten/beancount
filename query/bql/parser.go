package bql

import (
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"time"

	"github.com/robinvdvleuten/beancount/ast"
	"github.com/shopspring/decimal"
)

// Parse parses a BQL statement from the given query string.
func Parse(query string) (Statement, error) {
	source := []byte(query)
	p := &parser{source: source, lex: &lexer{source: source}}
	p.next()
	stmt, err := p.parseStatement()
	if err != nil {
		return nil, err
	}
	p.accept(SEMICOLON)
	if p.cur.typ != EOF {
		return nil, syntaxError(p.cur.start)
	}
	return stmt, nil
}

type parser struct {
	source []byte
	lex    *lexer
	cur    token
	// prevEnd is the end offset of the last consumed token, where the
	// node being built ends.
	prevEnd int
}

func (p *parser) next() {
	p.prevEnd = p.cur.end
	p.cur = p.lex.next()
}

// expect consumes the current token if it has the given type, or fails
// there.
func (p *parser) expect(t TokenType) (token, error) {
	if p.cur.typ != t {
		return token{}, syntaxError(p.cur.start)
	}
	tok := p.cur
	p.next()
	return tok, nil
}

// accept consumes the current token if it has the given type.
func (p *parser) accept(t TokenType) bool {
	if p.cur.typ == t {
		p.next()
		return true
	}
	return false
}

// node positions a node whose source text runs from start to the end of
// the last consumed token.
func (p *parser) node(start int) position {
	return position{start: start, end: p.prevEnd}
}

// syntaxError reports that beanquery's parser fails at offset.
func syntaxError(offset int) *ParseError {
	return &ParseError{Offset: offset}
}

// nameError reports tok where a name or an expression was expected.
// beanquery's parser reads a reserved keyword there as a name before
// rejecting it, so it fails after the keyword.
func nameError(tok token) *ParseError {
	if _, ok := reservedKeywords[tok.typ]; ok {
		return syntaxError(tok.end)
	}
	return syntaxError(tok.start)
}

// isName reports whether tok can be a name: an identifier, or a keyword
// beanquery does not reserve (AT, OPEN, CLOSE, CLEAR, ON and NULL), which
// the parser reads as a clause only where one starts, or, for NULL, as a
// literal where an expression takes one.
func isName(tok token) bool {
	_, unreserved := unreservedKeywords[tok.typ]
	return tok.typ == IDENT || unreserved
}

func (p *parser) parseStatement() (Statement, error) {
	switch p.cur.typ {
	case SELECT:
		return p.parseSelect()
	case BALANCES:
		return p.parseBalances()
	case JOURNAL:
		return p.parseJournal()
	case PRINT:
		return p.parsePrint()
	default:
		return nil, syntaxError(p.cur.start)
	}
}

func (p *parser) parseSelect() (*Select, error) {
	tok := p.cur
	p.next() // SELECT

	sel := &Select{position: position{start: tok.start}}
	sel.Distinct = p.accept(DISTINCT)

	if p.accept(ASTERISK) {
		sel.Wildcard = true
	} else {
		for {
			target, err := p.parseTarget()
			if err != nil {
				return nil, err
			}
			sel.Targets = append(sel.Targets, target)
			if !p.accept(COMMA) {
				break
			}
		}
	}

	if p.cur.typ == FROM {
		from, err := p.parseSelectFrom()
		if err != nil {
			return nil, err
		}
		sel.From = from
	}

	if p.accept(WHERE) {
		expr, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		sel.Where = expr
	}

	if p.cur.typ == GROUP {
		clause := p.cur
		p.next()
		if !p.accept(BY) {
			return nil, syntaxError(clause.start)
		}
		for {
			item, err := p.parseClauseItem()
			if err != nil {
				return nil, err
			}
			sel.GroupBy = append(sel.GroupBy, item)
			if !p.accept(COMMA) {
				break
			}
		}
		if p.accept(HAVING) {
			having, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			sel.Having = having
		}
	}

	if p.cur.typ == ORDER {
		clause := p.cur
		p.next()
		if !p.accept(BY) {
			return nil, syntaxError(clause.start)
		}
		for {
			item, err := p.parseClauseItem()
			if err != nil {
				return nil, err
			}
			desc := p.accept(DESC)
			if !desc {
				p.accept(ASC)
			}
			sel.OrderBy = append(sel.OrderBy, OrderTerm{Expr: item, Desc: desc})
			if !p.accept(COMMA) {
				break
			}
		}
	}

	if p.cur.typ == PIVOT {
		clause := p.cur
		p.next()
		if !p.accept(BY) {
			return nil, syntaxError(clause.start)
		}
		// Like beanquery's grammar, PIVOT BY takes exactly two items, each
		// an integer or a column name.
		for i := range 2 {
			if i > 0 {
				if _, err := p.expect(COMMA); err != nil {
					return nil, err
				}
			}
			item, err := p.parsePivotItem()
			if err != nil {
				return nil, err
			}
			sel.PivotBy = append(sel.PivotBy, item)
		}
	}

	if p.cur.typ == LIMIT {
		clause := p.cur
		p.next()
		// Numbers carry no sign, so a negative limit never reaches the
		// executor: LIMIT -1 is a syntax error, as in beanquery.
		tok := p.cur
		if tok.typ == DECIMAL && isDigit(p.source[tok.start]) {
			// The integer rule takes the digits before the dot, and the
			// statement fails at the dot: LIMIT 1.5 is a syntax error there.
			return nil, dotError(p.source, tok)
		}
		if tok.typ != INTEGER {
			return nil, syntaxError(clause.start)
		}
		p.next()
		// Like beanquery's parser, LIMIT takes any integer; one beyond
		// int64 fails the statement when it runs.
		limit, ok := new(big.Int).SetString(tok.text(p.source), 10)
		if !ok {
			return nil, syntaxError(tok.start)
		}
		sel.Limit = limit
	}

	sel.end = p.prevEnd
	return sel, nil
}

func (p *parser) parseTarget() (Target, error) {
	expr, err := p.parseExpr()
	if err != nil {
		return Target{}, err
	}
	start, end := expr.Span()
	target := Target{Expr: expr, Text: strings.TrimSpace(string(p.source[start:end]))}
	if p.accept(AS) {
		// Like bean-query, a double-quoted alias is kept as written and
		// any other is lowercased.
		if p.atQuotedIdent() {
			name, err := p.quotedIdent()
			if err != nil {
				return Target{}, err
			}
			target.As = name
			return target, nil
		}
		tok := p.cur
		if !isName(tok) {
			return Target{}, nameError(tok)
		}
		p.next()
		target.As = strings.ToLower(tok.text(p.source))
	}
	return target, nil
}

// parseSelectFrom parses SELECT's FROM clause. Like beanquery's grammar, it
// tries a Table reference first, #name, # or a quoted name, which ends the
// clause, and a FROM filter otherwise.
func (p *parser) parseSelectFrom() (*From, error) {
	tok := p.cur
	p.next() // FROM

	table := p.cur
	var name string
	switch {
	case table.typ == TABLE:
		p.next()
		name = table.text(p.source)[1:]
	case p.atQuotedIdent():
		// An empty quoted name is the string "", a FROM filter.
		var err error
		if name, err = p.quotedIdent(); err != nil {
			return p.parseFromFilter(tok)
		}
	default:
		return p.parseFromFilter(tok)
	}
	return &From{position: p.node(tok.start), Table: &Table{position: p.node(table.start), Name: name}}, nil
}

// parseFrom parses a FROM clause that holds a FROM filter.
func (p *parser) parseFrom() (*From, error) {
	tok := p.cur
	p.next() // FROM
	return p.parseFromFilter(tok)
}

// parseFromFilter parses a FROM filter, after the FROM keyword tok: an
// optional entry filter expression followed by optional OPEN ON, CLOSE
// [ON], and CLEAR transforms, in that order (matching the official
// grammar).
func (p *parser) parseFromFilter(tok token) (*From, error) {
	from := &From{position: position{start: tok.start}}

	if p.startsExpr() {
		expr, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		from.Expr = expr
	}

	if p.cur.typ == OPEN {
		clause := p.cur
		p.next()
		if !p.accept(ON) || p.cur.typ != DATE {
			// With no expression before it, beanquery has committed to
			// the OPEN transform (a cut) and fails at what follows OPEN.
			if from.Expr == nil {
				return nil, syntaxError(p.cur.start)
			}
			return nil, syntaxError(clause.start)
		}
		date, err := p.parseDate()
		if err != nil {
			return nil, err
		}
		from.OpenOn = date
	}

	if p.cur.typ == CLOSE {
		p.next()
		from.Close = true
		if p.cur.typ == ON {
			clause := p.cur
			p.next()
			if p.cur.typ != DATE {
				return nil, syntaxError(clause.start)
			}
			date, err := p.parseDate()
			if err != nil {
				return nil, err
			}
			from.CloseOn = date
		}
	}

	if p.cur.typ == CLEAR {
		p.next()
		from.Clear = true
	}

	if from.Expr == nil && from.OpenOn == nil && !from.Close && !from.Clear {
		return nil, nameError(p.cur)
	}

	from.end = p.prevEnd
	return from, nil
}

func (p *parser) parseBalances() (*Balances, error) {
	tok := p.cur
	p.next() // BALANCES

	stmt := &Balances{position: position{start: tok.start}}
	summary, err := p.parseAtSummary()
	if err != nil {
		return nil, err
	}
	stmt.Summary = summary

	if p.cur.typ == FROM {
		from, err := p.parseFrom()
		if err != nil {
			return nil, err
		}
		stmt.From = from
	}

	// Unlike JOURNAL, the official grammar gives BALANCES a WHERE clause.
	if p.accept(WHERE) {
		expr, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		stmt.Where = expr
	}
	stmt.end = p.prevEnd
	return stmt, nil
}

func (p *parser) parseJournal() (*Journal, error) {
	tok := p.cur
	p.next() // JOURNAL

	stmt := &Journal{position: position{start: tok.start}}
	if p.cur.typ == STRING {
		stmt.Account = stripQuotes(p.cur.text(p.source))
		p.next()
	}

	summary, err := p.parseAtSummary()
	if err != nil {
		return nil, err
	}
	stmt.Summary = summary

	if p.cur.typ == FROM {
		from, err := p.parseFrom()
		if err != nil {
			return nil, err
		}
		stmt.From = from
	}
	stmt.end = p.prevEnd
	return stmt, nil
}

func (p *parser) parsePrint() (*Print, error) {
	tok := p.cur
	p.next() // PRINT

	stmt := &Print{position: position{start: tok.start}}
	if p.cur.typ == FROM {
		from, err := p.parseFrom()
		if err != nil {
			return nil, err
		}
		stmt.From = from
	}
	stmt.end = p.prevEnd
	return stmt, nil
}

func (p *parser) parseAtSummary() (string, error) {
	if !p.accept(AT) {
		return "", nil
	}
	tok := p.cur
	if !isName(tok) {
		return "", syntaxError(tok.start)
	}
	p.next()
	return tok.text(p.source), nil
}

func (p *parser) parseExprList() ([]Expr, error) {
	var exprs []Expr
	for {
		expr, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		exprs = append(exprs, expr)
		if !p.accept(COMMA) {
			break
		}
	}
	return exprs, nil
}

// parsePivotItem parses a PIVOT BY item: a column index or a name.
func (p *parser) parsePivotItem() (Expr, error) {
	tok := p.cur
	switch {
	case tok.typ == INTEGER, tok.typ == DECIMAL && isDigit(p.source[tok.start]):
		return p.parseClauseItem() // a decimal fails at the dot
	case isName(tok):
		p.next()
		return &Ident{position: p.node(tok.start), Name: strings.ToLower(tok.text(p.source))}, nil
	case p.atQuotedIdent():
		// beanquery's identifier rule takes a double-quoted name too.
		name, err := p.quotedIdent()
		if err != nil {
			return nil, err
		}
		return &Ident{position: p.node(tok.start), Name: name}, nil
	}
	return nil, nameError(tok)
}

// parseClauseItem parses a GROUP BY or ORDER BY item. Like beanquery's
// grammar, which tries its integer rule first, an item that starts with an
// integer is a column index and ends there: GROUP BY 1 + 1 is a syntax
// error at the +.
func (p *parser) parseClauseItem() (Expr, error) {
	tok := p.cur
	switch {
	case tok.typ == INTEGER:
		p.next()
		value, err := strconv.ParseInt(tok.text(p.source), 10, 64)
		if err != nil {
			return nil, syntaxError(tok.start)
		}
		return &ColumnIndex{position: p.node(tok.start), Value: value}, nil
	case tok.typ == DECIMAL && isDigit(p.source[tok.start]):
		// The integer rule takes the digits before the dot, and the item
		// fails at the dot: GROUP BY 1.0 is a syntax error.
		return nil, dotError(p.source, tok)
	}
	return p.parseExpr()
}

// dotError reports the decimal tok, which starts with digits, at its dot,
// where beanquery's integer rule leaves off.
func dotError(source []byte, tok token) *ParseError {
	return syntaxError(tok.start + strings.IndexByte(tok.text(source), '.'))
}

// Expression precedence, low to high: OR, AND, NOT, comparison, additive,
// multiplicative, unary, primary.

func (p *parser) parseExpr() (Expr, error) {
	return p.parseOr()
}

func (p *parser) parseOr() (Expr, error) {
	start := p.cur.start
	left, err := p.parseAnd()
	if err != nil {
		return nil, err
	}
	for p.cur.typ == OR {
		p.next()
		right, err := p.parseAnd()
		if err != nil {
			return nil, err
		}
		left = &Binary{position: p.node(start), Op: OR, L: left, R: right}
	}
	return left, nil
}

func (p *parser) parseAnd() (Expr, error) {
	start := p.cur.start
	left, err := p.parseNot()
	if err != nil {
		return nil, err
	}
	for p.cur.typ == AND {
		p.next()
		right, err := p.parseNot()
		if err != nil {
			return nil, err
		}
		left = &Binary{position: p.node(start), Op: AND, L: left, R: right}
	}
	return left, nil
}

func (p *parser) parseNot() (Expr, error) {
	if p.cur.typ == NOT {
		tok := p.cur
		p.next()
		x, err := p.parseNot()
		if err != nil {
			return nil, err
		}
		return &Unary{position: p.node(tok.start), Op: NOT, X: x}, nil
	}
	return p.parseComparison()
}

// parseComparison parses a non-associative comparison: at most one comparison
// operator between two additive expressions. Like beanquery, BETWEEN is
// not a reserved word, so it is a name everywhere else.
func (p *parser) parseComparison() (Expr, error) {
	start := p.cur.start
	left, err := p.parseAdditive()
	if err != nil {
		return nil, err
	}
	op := p.cur.typ
	if op == NOT {
		// Only IN may follow a NOT here; beanquery fails after the NOT.
		p.next()
		if p.cur.typ != IN {
			return nil, syntaxError(p.cur.start)
		}
		op = NOTIN
	}
	if p.cur.typ == IDENT && strings.EqualFold(p.cur.text(p.source), "between") {
		p.next()
		lower, err := p.parseAdditive()
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(AND); err != nil {
			return nil, err
		}
		upper, err := p.parseAdditive()
		if err != nil {
			return nil, err
		}
		return &Between{position: p.node(start), X: left, Lower: lower, Upper: upper}, nil
	}
	switch op {
	case EQ, NE, LT, LTE, GT, GTE, TILDE, NOTTILDE, QTILDE, IN, NOTIN:
		p.next()
		right, err := p.parseAdditive()
		if err != nil {
			return nil, err
		}
		return &Binary{position: p.node(start), Op: op, L: left, R: right}, nil
	case IS:
		p.next()
		negated := p.accept(NOT)
		if _, err := p.expect(NULL); err != nil {
			return nil, err
		}
		return &IsNull{position: p.node(start), X: left, Not: negated}, nil
	}
	return left, nil
}

func (p *parser) parseAdditive() (Expr, error) {
	start := p.cur.start
	left, err := p.parseMultiplicative()
	if err != nil {
		return nil, err
	}
	for p.cur.typ == PLUS || p.cur.typ == MINUS {
		tok := p.cur
		p.next()
		right, err := p.parseMultiplicative()
		if err != nil {
			return nil, err
		}
		left = &Binary{position: p.node(start), Op: tok.typ, L: left, R: right}
	}
	return left, nil
}

func (p *parser) parseMultiplicative() (Expr, error) {
	start := p.cur.start
	left, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	for p.cur.typ == ASTERISK || p.cur.typ == SLASH || p.cur.typ == PERCENT {
		tok := p.cur
		p.next()
		right, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		left = &Binary{position: p.node(start), Op: tok.typ, L: left, R: right}
	}
	return left, nil
}

// parseUnary parses beanquery's factor: a unary minus applies to a factor,
// so -(1 + 2) and - -1 are negations, while a unary plus takes only an
// atom (no parenthesized expression) and leaves no node of its own.
// Numbers carry no sign, so number -1 is a subtraction.
func (p *parser) parseUnary() (Expr, error) {
	switch p.cur.typ {
	case MINUS:
		tok := p.cur
		p.next()
		x, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return &Unary{position: p.node(tok.start), Op: MINUS, X: x}, nil
	case PLUS:
		p.next()
		if p.cur.typ == LPAREN && !p.listAhead() {
			// A unary plus takes an atom, of which only a list constant
			// starts with (, so beanquery fails where the list does:
			// after a first literal it expects a comma behind.
			p.next()
			if _, ok := literalTypes[p.cur.typ]; ok {
				p.next()
			}
			return nil, syntaxError(p.cur.start)
		}
		// Nor does it take attribute or subscript access.
		return p.parseAtom()
	}
	return p.parsePrimary()
}

// listAhead reports whether the ( at the current token starts a list
// constant: beanquery's list rule looks ahead for a literal and a comma
// after it, and a parenthesized expression is read otherwise.
func (p *parser) listAhead() bool {
	ahead := *p.lex
	if _, ok := literalTypes[ahead.next().typ]; !ok {
		return false
	}
	return ahead.next().typ == COMMA
}

// quotedCallAhead reports whether the current token starts a quoted
// identifier followed by the ( of a function call.
func (p *parser) quotedCallAhead() bool {
	if !p.atQuotedIdent() {
		return false
	}
	end, after := p.quotedIdentAhead()
	return after.typ == LPAREN && end-p.cur.start > 2
}

// quotedIdentAhead looks past the quoted identifier at the current token,
// beanquery's "((?:[^"]|"")+)": the lexer scans "a""b" as the adjacent
// strings "a" and "b", so the identifier runs on over every double-quoted
// string that starts where the last one ends. It returns where the
// identifier ends, and the token after it. One of two bytes, "", is empty,
// which beanquery's rule does not match.
func (p *parser) quotedIdentAhead() (end int, after token) {
	ahead := *p.lex
	end = p.cur.end
	after = ahead.next()
	for after.typ == STRING && after.start == end && p.source[after.start] == '"' {
		end = after.end
		after = ahead.next()
	}
	return end, after
}

// callAhead reports whether the token after the current one is the ( of
// a function call.
func (p *parser) callAhead() bool {
	ahead := *p.lex
	return ahead.next().typ == LPAREN
}

// parseList parses a list constant, its ( the current token: literals and
// empty slots separated by commas, of which beanquery keeps the literals
// but a NULL after the first.
func (p *parser) parseList() (Expr, error) {
	start := p.cur.start
	p.next() // (
	list := &List{}
	for {
		if _, ok := literalTypes[p.cur.typ]; ok {
			item, err := p.parseLiteral()
			if err != nil {
				return nil, err
			}
			if _, null := item.(*Null); !null || len(list.Items) == 0 {
				list.Items = append(list.Items, item)
			}
		}
		if !p.accept(COMMA) {
			break
		}
	}
	if _, err := p.expect(RPAREN); err != nil {
		return nil, err
	}
	list.position = p.node(start)
	return list, nil
}

// literalTypes are the tokens of beanquery's literal rule.
var literalTypes = map[TokenType]struct{}{
	INTEGER: {}, DECIMAL: {}, DATE: {}, STRING: {}, NULL: {}, TRUE: {}, FALSE: {},
}

// parsePrimary parses a parenthesized expression, or beanquery's primary:
// an atom followed by any attribute (.name) and subscript (['key'])
// accesses, which a parenthesized expression does not take.
func (p *parser) parsePrimary() (Expr, error) {
	if p.cur.typ == LPAREN && !p.listAhead() {
		p.next()
		expr, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(RPAREN); err != nil {
			return nil, err
		}
		return expr, nil
	}

	start := p.cur.start
	x, err := p.parseAtom()
	if err != nil {
		return nil, err
	}
	for {
		switch tok := p.cur; {
		case tok.typ == DOT:
			p.next()
			name := p.cur
			switch {
			case isName(name):
				x = &Attribute{X: x, Name: strings.ToLower(name.text(p.source))}
				p.next()
			case p.atQuotedIdent():
				quoted, err := p.quotedIdent()
				if err != nil {
					return nil, err
				}
				x = &Attribute{X: x, Name: quoted}
			default:
				return nil, nameError(name)
			}
			x.(*Attribute).position = p.node(start)
		case tok.typ == DECIMAL && p.source[tok.start] == '.':
			// The dot of .5 starts an attribute, whose name cannot
			// start with a digit.
			return nil, syntaxError(tok.start + 1)
		case tok.typ == LBRACKET:
			p.next()
			key, err := p.expect(STRING)
			if err != nil {
				return nil, err
			}
			if _, err := p.expect(RBRACKET); err != nil {
				return nil, err
			}
			x = &Subscript{position: p.node(start), X: x, Key: stripQuotes(key.text(p.source))}
		default:
			return x, nil
		}
	}
}

// parseAtom parses beanquery's atom: a function call, a constant (a
// literal or a list) or a column name. Like beanquery's grammar, which
// tries a function call first, NULL followed by ( names a function, and so
// does a quoted identifier, kept as written.
func (p *parser) parseAtom() (Expr, error) {
	tok := p.cur
	if p.quotedCallAhead() {
		name, err := p.quotedIdent()
		if err != nil {
			return nil, err
		}
		return p.parseCall(tok.start, name)
	}
	if _, ok := literalTypes[tok.typ]; ok && (tok.typ != NULL || !p.callAhead()) {
		return p.parseLiteral()
	}
	switch {
	case tok.typ == LPAREN && p.listAhead():
		return p.parseList()

	case isName(tok):
		p.next()
		// Identifiers are case-insensitive: bean-query lower-cases them.
		name := strings.ToLower(tok.text(p.source))
		if p.cur.typ != LPAREN {
			return &Ident{position: p.node(tok.start), Name: name}, nil
		}
		return p.parseCall(tok.start, name)
	}

	return nil, nameError(tok)
}

// parseCall parses a function call's arguments, its ( the current token,
// for the function name that starts at start.
func (p *parser) parseCall(start int, name string) (Expr, error) {
	p.next() // (
	call := &Call{Func: name}
	if p.cur.typ == ASTERISK {
		// Like beanquery's grammar, any function takes * as its only
		// argument; the compiler decides which accept it.
		star := p.cur
		p.next()
		if p.cur.typ != RPAREN {
			// beanquery backs out of the * alternative to the start
			// of the *.
			return nil, syntaxError(star.start)
		}
		call.Args = []Expr{&Asterisk{position: p.node(star.start)}}
	} else if p.cur.typ != RPAREN {
		args, err := p.parseExprList()
		if err != nil {
			return nil, err
		}
		call.Args = args
	}
	if _, err := p.expect(RPAREN); err != nil {
		return nil, err
	}
	call.position = p.node(start)
	return call, nil
}

// parseLiteral parses the literal at the current token, one of
// literalTypes.
func (p *parser) parseLiteral() (Expr, error) {
	tok := p.cur
	switch tok.typ {
	case STRING:
		p.next()
		return &Str{position: p.node(tok.start), Value: stripQuotes(tok.text(p.source)), DoubleQuoted: p.source[tok.start] == '"'}, nil

	case INTEGER:
		p.next()
		value, err := strconv.ParseInt(tok.text(p.source), 10, 64)
		if err != nil {
			return nil, syntaxError(tok.start)
		}
		return &Int{position: p.node(tok.start), Value: value}, nil

	case DECIMAL:
		p.next()
		value, err := decimal.NewFromString(tok.text(p.source))
		if err != nil {
			return nil, syntaxError(tok.start)
		}
		return &Dec{position: p.node(tok.start), Value: value}, nil

	case DATE:
		date, err := p.parseDate()
		if err != nil {
			return nil, err
		}
		return &DateLit{position: p.node(tok.start), Value: date}, nil

	case TRUE, FALSE:
		p.next()
		return &Bool{position: p.node(tok.start), Value: tok.typ == TRUE}, nil

	case NULL:
		p.next()
		return &Null{position: p.node(tok.start)}, nil
	}
	return nil, syntaxError(tok.start)
}

// parseDate parses a DATE token into an ast.Date. Like beanquery's parser,
// which builds it with Python's datetime.date, it fails with a ValueError
// in Python's words on a date that does not exist.
func (p *parser) parseDate() (*ast.Date, error) {
	tok, err := p.expect(DATE)
	if err != nil {
		return nil, err
	}
	text := tok.text(p.source)
	year, _ := strconv.Atoi(text[0:4])
	month, _ := strconv.Atoi(text[5:7])
	day, _ := strconv.Atoi(text[8:10])
	switch {
	case year < 1:
		return nil, &ValueError{Message: fmt.Sprintf("year %d is out of range", year)}
	case month < 1 || month > 12:
		return nil, &ValueError{Message: "month must be in 1..12"}
	}
	t := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	if day < 1 || t.Day() != day {
		return nil, &ValueError{Message: "day is out of range for month"}
	}
	return &ast.Date{Time: t}, nil
}

// startsExpr reports whether the current token can begin an expression. Used
// to decide whether a FROM clause has a filter expression before its
// OPEN/CLOSE/CLEAR transforms: like beanquery's grammar, which tries the
// transforms first and commits to one once its keyword matches, a FROM
// that starts with OPEN, CLOSE or CLEAR has none, while AT and ON are
// names there.
func (p *parser) startsExpr() bool {
	if _, literal := literalTypes[p.cur.typ]; literal {
		return true
	}
	switch p.cur.typ {
	case LPAREN, IDENT, AT, ON, NOT, MINUS, PLUS:
		return true
	}
	return false
}

// atQuotedIdent reports whether the current token starts a quoted
// identifier: a double-quoted string where beanquery's identifier rule
// applies.
func (p *parser) atQuotedIdent() bool {
	return p.cur.typ == STRING && p.source[p.cur.start] == '"'
}

// quotedIdent consumes the quoted identifier at the current token
// (quotedIdentAhead) and returns its name, kept as written but for each
// doubled quote, which stands for one. An empty one ("") is a syntax error.
func (p *parser) quotedIdent() (string, error) {
	start := p.cur.start
	end, _ := p.quotedIdentAhead()
	if end-start == 2 {
		return "", syntaxError(start)
	}
	for p.cur.start < end {
		p.next()
	}
	return strings.ReplaceAll(string(p.source[start+1:end-1]), `""`, `"`), nil
}

func stripQuotes(s string) string {
	if len(s) >= 2 {
		return s[1 : len(s)-1]
	}
	return s
}
