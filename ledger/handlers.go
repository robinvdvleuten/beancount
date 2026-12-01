package ledger

import (
	"context"
	"slices"

	"github.com/robinvdvleuten/beancount/ast"
)

// handler defines the interface for processing directives.
// Each directive type has a corresponding handler that validates and applies mutations.
//
// validate reports every error it finds and returns a delta describing the
// mutations to apply, or nil when nothing can be applied. The two are
// independent: like beancount, a directive can be reported and still applied
// (an unbalanced transaction, a posting to a closed account), so later
// directives see its effects instead of reporting follow-on errors.
//
// apply runs whenever validate returned a delta, errors or not.
type handler interface {
	// validate checks a directive without mutating state. It returns the
	// errors found and the delta to apply (nil when the directive must not
	// be applied). The delta type is specific to each handler (openDelta,
	// balanceDelta, etc.).
	validate(ctx context.Context, l *Ledger, d ast.Directive) ([]error, any)

	// apply mutates ledger state with the delta validate returned.
	apply(ctx context.Context, l *Ledger, d ast.Directive, delta any)
}

// deltaOf returns d as a handler delta, keeping a nil pointer nil rather
// than a non-nil interface holding one.
func deltaOf[T any](d *T) any {
	if d == nil {
		return nil
	}
	return d
}

// openHandler processes Open directives.
type openHandler struct{}

func (h *openHandler) validate(ctx context.Context, l *Ledger, d ast.Directive) ([]error, any) {
	errs, delta := newValidator(l.accounts, l.opens).validateOpen(d.(*ast.Open))
	return errs, deltaOf(delta)
}

func (h *openHandler) apply(ctx context.Context, l *Ledger, d ast.Directive, delta any) {
	l.applyOpen(delta.(*openDelta))
}

// closeHandler processes Close directives.
type closeHandler struct{}

func (h *closeHandler) validate(ctx context.Context, l *Ledger, d ast.Directive) ([]error, any) {
	errs, delta := newValidator(l.accounts, l.opens).validateClose(d.(*ast.Close))
	return errs, deltaOf(delta)
}

func (h *closeHandler) apply(ctx context.Context, l *Ledger, d ast.Directive, delta any) {
	l.applyClose(delta.(*closeDelta))
}

// transactionHandler processes Transaction directives.
type transactionHandler struct{}

func (h *transactionHandler) validate(ctx context.Context, l *Ledger, d ast.Directive) ([]error, any) {
	txn := d.(*ast.Transaction)
	errs, booked := newValidator(l.accounts, l.opens).validateTransaction(txn, l.booked[txn])
	return errs, deltaOf(booked)
}

func (h *transactionHandler) apply(ctx context.Context, l *Ledger, d ast.Directive, delta any) {
	l.applyTransaction(d.(*ast.Transaction), delta.(*bookedTransaction))
}

// balanceHandler processes Balance directives.
type balanceHandler struct{}

func (h *balanceHandler) validate(ctx context.Context, l *Ledger, d ast.Directive) ([]error, any) {
	balance := d.(*ast.Balance)
	v := newValidator(l.accounts, l.opens)

	errs := v.validateBalance(balance)
	if len(errs) == 0 {
		// validateBalance has parsed what the tolerance is read from.
		tolerance, _ := l.tolerances.balance(balance)
		// The paddings are applied at their pads, so the subtree holds
		// them by now.
		held := l.subtree(balance.Account, balance.Amount.Currency)
		errs = append(slices.Clone(l.pads.costErrs[balance]), v.checkBalance(balance, held, tolerance)...)
	}
	if l.duplicateBalances[balance] {
		errs = append(errs, newDuplicateBalanceError(balance))
	}
	return errs, nil
}

// apply does nothing: an assertion changes no state.
func (h *balanceHandler) apply(ctx context.Context, l *Ledger, d ast.Directive, delta any) {}

// padHandler processes Pad directives.
type padHandler struct{}

func (h *padHandler) validate(ctx context.Context, l *Ledger, d ast.Directive) ([]error, any) {
	pad := d.(*ast.Pad)
	// Like any directive, a pad on accounts outside their interval is
	// reported and still pads.
	return newValidator(l.accounts, l.opens).validatePad(pad), pad
}

// apply applies the paddings planPads planned for the pad, which take
// effect at the pad.
func (h *padHandler) apply(ctx context.Context, l *Ledger, d ast.Directive, delta any) {
	for _, padding := range l.pads.planned[delta.(*ast.Pad)] {
		l.pads.padding = append(l.pads.padding, padding)
		l.applyPadding(ctx, padding)
	}
}

// noteHandler processes Note directives.
type noteHandler struct{}

func (h *noteHandler) validate(ctx context.Context, l *Ledger, d ast.Directive) ([]error, any) {
	return newValidator(l.accounts, l.opens).validateNote(d.(*ast.Note)), nil
}

func (h *noteHandler) apply(ctx context.Context, l *Ledger, d ast.Directive, delta any) {}

// documentHandler processes Document directives.
type documentHandler struct{}

func (h *documentHandler) validate(ctx context.Context, l *Ledger, d ast.Directive) ([]error, any) {
	return newValidator(l.accounts, l.opens).validateDocument(d.(*ast.Document)), nil
}

func (h *documentHandler) apply(ctx context.Context, l *Ledger, d ast.Directive, delta any) {}

// priceHandler processes Price directives.
type priceHandler struct{}

func (h *priceHandler) validate(ctx context.Context, l *Ledger, d ast.Directive) ([]error, any) {
	price := d.(*ast.Price)
	if errs := validatePrice(price); len(errs) > 0 {
		return errs, nil
	}
	return nil, price
}

func (h *priceHandler) apply(ctx context.Context, l *Ledger, d ast.Directive, delta any) {
	l.applyPrice(delta.(*ast.Price))
}

// commodityHandler processes Commodity directives, recording the declared
// commodity. The parser leaves nothing else to check on one.
type commodityHandler struct{}

func (h *commodityHandler) validate(ctx context.Context, l *Ledger, d ast.Directive) ([]error, any) {
	commodity := d.(*ast.Commodity)
	// Like beancount, a currency may be declared only once.
	if l.commodities[commodity.Currency] {
		return []error{newDuplicateCommodityError(commodity)}, nil
	}
	return nil, &commodityDelta{commodityID: commodity.Currency}
}

func (h *commodityHandler) apply(ctx context.Context, l *Ledger, d ast.Directive, delta any) {
	l.applyCommodity(delta.(*commodityDelta))
}

// handlerRegistry maps directive kinds to their handlers. A kind without
// one (event, query, custom) neither reports nor changes anything.
var handlerRegistry = map[ast.DirectiveKind]handler{
	ast.KindOpen:        &openHandler{},
	ast.KindClose:       &closeHandler{},
	ast.KindTransaction: &transactionHandler{},
	ast.KindBalance:     &balanceHandler{},
	ast.KindPad:         &padHandler{},
	ast.KindNote:        &noteHandler{},
	ast.KindDocument:    &documentHandler{},
	ast.KindPrice:       &priceHandler{},
	ast.KindCommodity:   &commodityHandler{},
}
