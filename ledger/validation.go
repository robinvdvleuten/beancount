package ledger

import (
	"fmt"
	"os"
	"slices"

	"github.com/robinvdvleuten/beancount/ast"
	"github.com/shopspring/decimal"
)

// Validation checks a booked directive and computes its delta without
// mutating ledger state; the handlers apply the delta, errors or not.

// validator is a separate type from Ledger so that validation cannot mutate
// state: it reads the opened accounts and the opens' index.
type validator struct {
	accounts map[string]*Account
	opens    openIndex
}

func newValidator(accounts map[string]*Account, opens openIndex) *validator {
	return &validator{accounts: accounts, opens: opens}
}

// accountNotOpenError reports a reference to an account outside its open
// interval. Like v2's validate_active_accounts, the account is inactive when
// the ledger opens it anywhere, before or after the directive, and unknown
// otherwise.
func (v *validator) accountNotOpenError(d ast.Directive, account ast.Account) error {
	if v.opens.first[string(account)] != nil {
		return newInactiveAccountError(d, account)
	}
	return newAccountNotOpenError(d, account)
}

// validateAccountsOpen reports each posting to an account that is not open
// on the transaction's date: never opened, not opened yet, or closed before
// it.
func (v *validator) validateAccountsOpen(txn *ast.Transaction) []error {
	var errs []error
	for _, posting := range txn.Postings {
		if !v.isAccountOpen(posting.Account, txn.Date()) {
			errs = append(errs, v.accountNotOpenError(txn, posting.Account))
		}
	}
	return errs
}

// validateTransaction checks a transaction that Booking kept, with only the
// Currency groups it booked. Booking has already reported the transactions
// and groups it dropped (a malformed number, cost or
// price, postings it cannot sort into groups, missing numbers that cannot be
// interpolated, a reduction that matches no lot or several).
//
// A transaction without a booking result, which only a Plugin that adds one
// after Booking can produce, is reported as an UnbookedTransactionError and
// not applied.
//
// Like beancount, which books every transaction before it checks it, the
// booked transaction is returned for Apply even when it is reported for
// posting to an unopened or inactive account, not balancing, zero units or a negative cost at cost, or a currency its account
// does not allow; later directives then see its effects instead of reporting
// follow-on errors.
func (v *validator) validateTransaction(txn *ast.Transaction, booked *bookedTransaction) ([]error, *bookedTransaction) {
	if booked == nil {
		return []error{newUnbookedTransactionError(txn)}, nil
	}

	var errs []error
	errs = append(errs, v.validateAccountsOpen(txn)...)
	if len(booked.residuals) > 0 {
		errs = append(errs, newTransactionNotBalancedError(txn, booked.residuals))
	}
	errs = append(errs, v.validateBookedCosts(txn, booked)...)
	errs = append(errs, v.validateConstraintCurrencies(txn)...)
	return errs, booked
}

// validateBalance checks that a balance directive's amount and tolerance
// parse; checkBalance checks the assertion itself.
func (v *validator) validateBalance(balance *ast.Balance) []error {
	if _, err := ParseAmount(balance.Amount); err != nil {
		return []error{newInvalidAmountError(balance, balance.Account, balance.Amount.Value, err)}
	}
	if balance.Tolerance != nil {
		if _, err := ParseAmount(balance.Tolerance); err != nil {
			return []error{newInvalidAmountError(balance, balance.Account, balance.Tolerance.Value, err)}
		}
	}
	return nil
}

// checkBalance checks a balance assertion against the amount its account
// holds, padding included. An assertion on an account the ledger never
// opens is reported as an unknown account, once, and one on an account
// outside its open interval as inactive; either is still checked, against
// the postings made before the open too (assertions are allowed after
// close).
func (v *validator) checkBalance(balance *ast.Balance, held, tolerance decimal.Decimal) []error {
	// Like beancount, an assertion on an account never opened is reported
	// for the account and still checked.
	var errs []error
	if v.opens.first[string(balance.Account)] == nil {
		errs = append(errs, newAccountNotOpenError(balance, balance.Account))
	} else if !v.isAccountActiveAllowingClose(balance.Account, balance.Date()) {
		errs = append(errs, newInactiveAccountError(balance, balance.Account))
	}
	if err := v.validateBalanceCurrency(balance); err != nil {
		errs = append(errs, err)
	}
	expected, _ := ParseAmount(balance.Amount)
	if !amountEqual(expected, held, tolerance) {
		errs = append(errs, newBalanceMismatchError(balance, expected, held))
	}
	return errs
}

// validateBalanceCurrency reports a balance assertion in a currency its
// account's open does not allow. Like beancount, the constraints are the
// open's wherever it is dated, and the assertion is still checked.
func (v *validator) validateBalanceCurrency(balance *ast.Balance) error {
	open := v.opens.first[string(balance.Account)]
	if open == nil || len(open.ConstraintCurrencies) == 0 || slices.Contains(open.ConstraintCurrencies, balance.Amount.Currency) {
		return nil
	}
	return newBalanceCurrencyError(balance)
}

// balanceKey is what makes two balance assertions assert the same thing.
type balanceKey struct {
	account  ast.Account
	currency string
	date     string
}

func balanceKeyOf(balance *ast.Balance) balanceKey {
	return balanceKey{balance.Account, balance.Amount.Currency, balance.Date().String()}
}

// openIndex holds, for every account an open directive names, the opens
// beancount's validations look up wherever the ledger dates them.
type openIndex struct {
	// first is the account's earliest open, as beancount's
	// get_account_open_close takes it, which tells an inactive account from
	// an unknown one.
	first map[string]*ast.Open
	// currencies are the constraint currencies of the account's last open
	// naming any, in directive order, which like beancount's
	// validate_currency_constraints constrain every posting to the account,
	// before or after it opens.
	currencies map[string][]string
	// firstClose is the account's first close in directive order, opened
	// or not: like beancount's validate_open_close, every close after it
	// is a duplicate.
	firstClose map[string]*ast.Close
}

func newOpenIndex(directives []ast.Directive) openIndex {
	opens := openIndex{first: make(map[string]*ast.Open), currencies: make(map[string][]string), firstClose: make(map[string]*ast.Close)}
	for _, directive := range directives {
		if closed, ok := directive.(*ast.Close); ok && opens.firstClose[string(closed.Account)] == nil {
			opens.firstClose[string(closed.Account)] = closed
		}
		open, ok := directive.(*ast.Open)
		if !ok {
			continue
		}
		if first := opens.first[string(open.Account)]; first == nil || open.Date().Before(first.Date().Time) {
			opens.first[string(open.Account)] = open
		}
		if len(open.ConstraintCurrencies) > 0 {
			opens.currencies[string(open.Account)] = open.ConstraintCurrencies
		}
	}
	return opens
}

// balancesByKey groups the balance assertions by account, currency and
// date, each group in directive order.
func balancesByKey(directives []ast.Directive) map[balanceKey][]*ast.Balance {
	balances := make(map[balanceKey][]*ast.Balance)
	for _, directive := range directives {
		if balance, ok := directive.(*ast.Balance); ok {
			k := balanceKeyOf(balance)
			balances[k] = append(balances[k], balance)
		}
	}
	return balances
}

// duplicateBalances returns the balance assertions whose account, currency
// and date repeat an earlier one's with a different number, like beancount's
// validate_duplicate_balances: each is compared with the first assertion
// for its key, in directive order, whatever else is reported about either.
// The tolerance is not compared.
func duplicateBalances(balances map[balanceKey][]*ast.Balance) map[*ast.Balance]bool {
	duplicates := make(map[*ast.Balance]bool)
	for _, group := range balances {
		for _, balance := range group[1:] {
			if !sameNumber(group[0].Amount, balance.Amount) {
				duplicates[balance] = true
			}
		}
	}
	return duplicates
}

// sameNumber reports whether two amounts have equal numbers, comparing
// their text when either does not parse.
func sameNumber(a, b *ast.Amount) bool {
	x, errA := ParseAmount(a)
	y, errB := ParseAmount(b)
	if errA != nil || errB != nil {
		return a.Value == b.Value
	}
	return x.Equal(y)
}

// validatePad reports each of a pad's two accounts, the padded one and the
// one the padding comes from, that is not open on the pad's date.
func (v *validator) validatePad(pad *ast.Pad) []error {
	var errs []error
	if !v.isAccountOpen(pad.Account, pad.Date()) {
		errs = append(errs, v.accountNotOpenError(pad, pad.Account))
	}
	if !v.isAccountOpen(pad.AccountPad, pad.Date()) {
		errs = append(errs, v.accountNotOpenError(pad, pad.AccountPad))
	}
	return errs
}

// validateNote reports a note on an account not opened by its date. Like
// bean-check, any description is accepted, including an empty string.
func (v *validator) validateNote(note *ast.Note) []error {
	if !v.isAccountActiveAllowingClose(note.Account, note.Date()) {
		return []error{v.accountNotOpenError(note, note.Account)}
	}
	return nil
}

// validateDocument reports a document on an account not opened by its date,
// and one whose file does not exist.
func (v *validator) validateDocument(doc *ast.Document) []error {
	var errs []error
	if !v.isAccountActiveAllowingClose(doc.Account, doc.Date()) {
		errs = append(errs, v.accountNotOpenError(doc, doc.Account))
	}

	// Like beancount's verify_document_files_exist plugin. Relative paths
	// resolve against the directory of the file declaring the directive, so
	// an empty path names that directory and passes, as in bean-check.
	if _, err := os.Stat(doc.ResolvedPath()); err != nil {
		errs = append(errs, newDocumentFileError(doc))
	}

	return errs
}

// isAccountOpen reports whether an account is opened and open on date.
func (v *validator) isAccountOpen(account ast.Account, date *ast.Date) bool {
	acc, ok := v.accounts[string(account)]
	return ok && acc.isOpen(date)
}

// isAccountActiveAllowingClose checks that an account exists and was opened
// on or before the date, ignoring its close date. Beancount allows Balance,
// Document, and Note directives after an account closes (ALLOW_AFTER_CLOSE
// in ops/validation.py) — statements and assertions may arrive well after
// closure — but never before the account opens.
func (v *validator) isAccountActiveAllowingClose(account ast.Account, date *ast.Date) bool {
	acc, ok := v.accounts[string(account)]
	if !ok || acc.OpenDate == nil {
		return false
	}
	return !acc.OpenDate.After(date.Time)
}

// validateOpen reports an open of an account already opened: like
// beancount, any duplicate open is an error, and one of a closed account
// still makes the account active again.
func (v *validator) validateOpen(open *ast.Open) ([]error, *openDelta) {
	if existing, ok := v.accounts[string(open.Account)]; ok {
		errs := []error{newAccountAlreadyOpenError(open, existing.OpenDate)}
		// Like beancount's validate_active_accounts, which adds the
		// account of every open to its active set, a duplicate open
		// after a close makes the account active again.
		if existing.isClosed() {
			return errs, &openDelta{account: open.Account, reopen: true}
		}
		return errs, nil
	}
	return nil, &openDelta{account: open.Account, openDate: open.Date()}
}

// validateClose reports a close of an account never opened or already
// closed, and returns the delta that closes an open one.
func (v *validator) validateClose(close *ast.Close) ([]error, *closeDelta) {
	var errs []error
	accountName := string(close.Account)

	// Like beancount, every close of an account after its first is a
	// duplicate, whether or not the account was open for the first; and the
	// first is an error on an account never opened before it.
	account, ok := v.accounts[accountName]
	switch first := v.opens.firstClose[accountName]; {
	case first != nil && first != close:
		errs = append(errs, newAccountAlreadyClosedError(close, first.Date()))
	case ok && account.isClosed():
		errs = append(errs, newAccountAlreadyClosedError(close, account.CloseDate))
	case !ok:
		errs = append(errs, newAccountNotClosedError(close))
	}
	// A duplicate close still closes an account a duplicate open made
	// active again.
	if !ok || account.isClosed() {
		return errs, nil
	}

	return errs, &closeDelta{accountName: accountName, closeDate: close.Date()}
}

// validateBookedCosts reports booked cost postings with zero units or a
// negative cost, like beancount's interpolate_group. A booked cost may be
// zero but never negative; the check applies per unit, after a total or
// compound cost is spread over the units. Beancount books such a posting
// anyway, so this does not stop Apply. A reduction is checked at the cost
// of each lot it was booked against, which its own cost spec may leave out.
func (v *validator) validateBookedCosts(txn *ast.Transaction, booked *bookedTransaction) []error {
	var errs []error
	reduced := map[*ast.Posting]bool{}
	for _, bp := range booked.postings {
		// A posting booked against lots carries their costs: more than
		// one position, or one its own cost spec does not give in full.
		_, _, own := perUnitCost(bp.posting)
		for _, position := range bp.positions {
			if position.Cost == nil || (own && len(bp.positions) == 1 && !position.Reduced) {
				continue
			}
			reduced[bp.posting] = true
			if position.Cost.Number.IsNegative() {
				errs = append(errs, newNegativeCostError(txn, bp.posting, position.Cost.Number, position.Cost.Currency))
			}
		}
	}
	for _, posting := range txn.Postings {
		if posting.Amount == nil || posting.Cost == nil {
			continue
		}
		if units, err := ParseAmount(posting.Amount); err == nil && units.IsZero() {
			errs = append(errs, newZeroAmountError(txn, posting))
		}
		if perUnit, costCurrency, ok := perUnitCost(posting); ok && perUnit.IsNegative() && !reduced[posting] {
			errs = append(errs, newNegativeCostError(txn, posting, perUnit, costCurrency))
		}
	}
	return errs
}

// validateConstraintCurrencies reports postings in a currency their
// account's constraint does not allow, as beancount's
// validate_currency_constraints does: the currencies of the account's last
// open naming any, wherever it is dated. It checks the booked postings, so
// inferred amounts are checked too.
func (v *validator) validateConstraintCurrencies(txn *ast.Transaction) []error {
	var errs []error
	for _, posting := range txn.Postings {
		allowed := v.opens.currencies[string(posting.Account)]
		if len(allowed) == 0 || posting.Amount == nil || slices.Contains(allowed, posting.Amount.Currency) {
			continue
		}
		errs = append(errs, newCurrencyConstraintError(txn, posting.Account, posting.Amount.Currency))
	}
	return errs
}

// validatePrice validates a Price directive. The parser never produces a
// price without a commodity, an amount, a currency or a number, so ledger
// text cannot reach these checks: they guard directives built in Go, a
// hand-built AST or directives added with ledgerload.Result.With. The
// Importer protocol carries no price directives, so its host covers none of
// them.
func validatePrice(price *ast.Price) []error {
	var errs []error
	if price.Commodity == "" {
		errs = append(errs, newInvalidDirectivePriceError("price commodity cannot be empty", price))
	}
	if price.Amount == nil {
		errs = append(errs, newInvalidDirectivePriceError("price amount is required", price))
		return errs
	}
	if price.Amount.Currency == "" {
		errs = append(errs, newInvalidDirectivePriceError("price currency cannot be empty", price))
	}
	if price.Amount.Value == "" {
		errs = append(errs, newInvalidDirectivePriceError("price amount value cannot be empty", price))
		return errs
	}

	// Like beancount, any number is a price, zero and negative included.
	if _, err := ParseAmount(price.Amount); err != nil {
		errs = append(errs, newInvalidDirectivePriceError(fmt.Sprintf("invalid price amount: %v", err), price))
	}

	return errs
}
