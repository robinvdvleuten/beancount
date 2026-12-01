// Package ledger provides accounting ledger validation and processing for Beancount files.
// It validates transactions, maintains account states, tracks inventory with lot-based cost
// basis, and performs balance assertions.
//
// The ledger validates that:
//   - All transactions balance to zero across all currencies
//   - Accounts are opened before use and closed accounts are not used
//   - Balance assertions match actual inventory balances
//   - Pad directives correctly balance accounts
//
// The ledger tracks inventory using lot-based accounting with support for different booking
// methods (FIFO, LIFO). It uses decimal arithmetic for all monetary amounts to avoid floating
// point precision issues.
//
// A tree is loaded with package ledgerload, which reads the files, applies
// pushed tags and metadata (the loader's job, per file) and processes it.
package ledger

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"iter"
	"maps"
	"slices"
	"strings"

	"github.com/robinvdvleuten/beancount/ast"
	sharedconfig "github.com/robinvdvleuten/beancount/config"
	"github.com/robinvdvleuten/beancount/diagnostic"
	"github.com/robinvdvleuten/beancount/internal/pydecimal"
	"github.com/robinvdvleuten/beancount/telemetry"
	"github.com/shopspring/decimal"
)

// Ledger represents the state of the accounting ledger with account balances,
// transaction validation, and error tracking. It processes directives in date order
// and maintains the complete state of all accounts including their inventory positions.
//
// The ledger validates all transactions for balance, ensures accounts are opened before
// use, verifies balance assertions, and processes pad directives. All validation errors
// are collected and returned together after processing.
type Ledger struct {
	accounts map[string]*Account
	// Prices by currency pair, for GetPrice
	prices priceIndex
	// Currencies declared by a commodity directive
	commodities map[string]bool
	config      *sharedconfig.Config
	// The tolerances Booking and balance assertions check against, from
	// the config's tolerance options; Process sets them
	tolerances tolerances
	errors     []error
	// The paddings Process planned (planPads) and those applied so far
	pads *pads
	// Every balance assertion, passing or not, by account, currency and
	// date, in directive order
	balances map[balanceKey][]*ast.Balance
	// Balance assertions repeating an earlier one with a different amount
	duplicateBalances map[*ast.Balance]bool
	// The first applied transaction per Import ID; a Dropped transaction
	// is not in it
	importIDs map[string]*ast.Transaction
	// The positions each booked posting holds, Booking's published record
	bookedPositions map[*ast.Posting][]BookedPosition
	booker          *booker
	booked          map[*ast.Transaction]*bookedTransaction
	unopened        map[string]*Account // Accounts posted to before any open
	opens           openIndex           // The opens of every account an open directive names, at any date
	display         *DisplayContext
	// The number of postings applied, which orders them across accounts
	appliedPostings int
}

// New creates a new empty ledger, with beancount's default options until
// Process reads the tree's.
func New() *Ledger {
	return &Ledger{
		accounts:        make(map[string]*Account),
		config:          sharedconfig.New(),
		errors:          make([]error, 0),
		commodities:     make(map[string]bool),
		bookedPositions: make(map[*ast.Posting][]BookedPosition),
		booked:          make(map[*ast.Transaction]*bookedTransaction),
		unopened:        make(map[string]*Account),
		importIDs:       make(map[string]*ast.Transaction),
		display:         newDisplayContext(),
	}
}

// Process processes an AST and builds the ledger state. It leaves tree as
// it is and returns the processed tree: sorted, with booked postings,
// Dropped transactions left out, and the directives Plugins and pads add. Everything the ledger keys by directive
// or posting (BookedPositions, a Diagnostic's directive) is a node of the
// processed tree. Diagnostics, errors and warnings alike, are read from
// Diagnostics; the error is a failure to process at all: a cancelled
// context. Pushed tags and metadata are the loader's to apply
// (ast.ApplyPushPopDirectives), per file, before the tree gets here.
func (l *Ledger) Process(ctx context.Context, tree *ast.AST) (*ast.AST, error) {
	collector := telemetry.FromContext(ctx)

	prepareTimer := collector.Start("ledger.prepare_ast")
	tree = copyTree(tree)
	l.errors = append(l.errors, resolveMetadataKeys(tree)...)
	tree.Directives.Sort()
	prepareTimer.End()

	// Parse configuration from AST options; an invalid option is reported
	// and keeps its default while the others apply.
	cfg, optionErrs := sharedconfig.ParseOptions(tree)
	l.errors = append(l.errors, optionErrs...)
	l.config = cfg
	l.tolerances = newTolerances(cfg.Tolerance)
	l.display.fixPrecisions(cfg.DisplayPrecision)

	// Process directives in semantic date order.
	processTimer := collector.StartCounted("ledger.processing", len(tree.Directives), "directives")
	defer processTimer.End()

	// Count transactions, and record the source amounts' precisions before
	// interpolation writes inferred amounts into the AST.
	transactionCount := 0
	for _, directive := range tree.Directives {
		if _, ok := directive.(*ast.Transaction); ok {
			transactionCount++
		}
		l.display.updateFromDirective(directive)
	}
	for _, amount := range tree.DroppedAmounts {
		l.display.update(amount)
	}

	if err := l.book(ctx, tree); err != nil {
		return nil, err
	}
	l.runPlugins(ctx, tree)
	l.opens = newOpenIndex(tree.Directives)
	l.balances = balancesByKey(tree.Directives)
	l.duplicateBalances = duplicateBalances(l.balances)
	l.pads = planPads(tree.Directives, l.booked, l.tolerances.balance)

	validationTimer := collector.StartCounted("validation.transactions", transactionCount, "transactions")

	for _, directive := range tree.Directives {
		select {
		case <-ctx.Done():
			validationTimer.End()
			return nil, ctx.Err()
		default:
		}

		l.processDirective(ctx, directive)
	}

	validationTimer.End()

	// The padding transactions join the AST at their pads' dates.
	if len(l.pads.padding) > 0 {
		for _, padding := range l.pads.padding {
			tree.Directives = append(tree.Directives, padding)
		}
		tree.Directives.Sort()
	}
	for _, pad := range l.pads.unusedPads() {
		l.errors = append(l.errors, newUnusedPadWarning(pad))
	}

	return tree, nil
}

// copyTree returns a copy of tree that Process can work on without touching
// tree: its own directive list, and its own copy of every transaction,
// whose postings Booking replaces and whose numbers, costs and prices it
// fills in. Booking only ever replaces a posting's amount, cost or price,
// so a posting's copy shares them with the original. (resolveMetadataKeys
// copies any other directive it rewrites.)
func copyTree(tree *ast.AST) *ast.AST {
	copied := *tree
	copied.Directives = slices.Clone(tree.Directives)
	for i, directive := range copied.Directives {
		if txn, ok := directive.(*ast.Transaction); ok {
			copied.Directives[i] = copyTransaction(txn)
		}
	}
	return &copied
}

// copyTransaction copies a transaction and its postings, keeping its body
// items pointing at its own postings.
func copyTransaction(txn *ast.Transaction) *ast.Transaction {
	copied := *txn
	copied.Postings = make([]*ast.Posting, len(txn.Postings))
	postings := make(map[*ast.Posting]*ast.Posting, len(txn.Postings))
	for i, posting := range txn.Postings {
		p := *posting
		copied.Postings[i] = &p
		postings[posting] = &p
	}
	if len(txn.BodyItems) > 0 {
		copied.BodyItems = slices.Clone(txn.BodyItems)
		for i, item := range copied.BodyItems {
			if item.Posting != nil {
				copied.BodyItems[i].Posting = postings[item.Posting]
			}
		}
	}
	return &copied
}

// MustProcess processes an AST and returns the processed tree, panicking
// when processing fails or reports any diagnostic. It is for tests and
// examples.
func (l *Ledger) MustProcess(ctx context.Context, tree *ast.AST) *ast.AST {
	processed, err := l.Process(ctx, tree)
	if err != nil {
		panic(err)
	}
	if len(l.errors) > 0 {
		panic(errors.Join(l.errors...))
	}
	return processed
}

// Errors returns the diagnostics of severity error collected while
// processing.
func (l *Ledger) Errors() []error {
	return diagnostic.Errors(l.errors)
}

// Diagnostics returns all diagnostics in processing order.
func (l *Ledger) Diagnostics() []error {
	return slices.Clone(l.errors)
}

// BookedPositions returns the positions a posting of an Applied transaction
// booked. A reduction booked one per lot it was booked against, in booking
// order, as beancount replaces it with one booked posting per lot; any
// other posting booked its own: at its per-unit cost and lot date, or its
// units alone without cost. A posting of a Dropped group has none.
func (l *Ledger) BookedPositions(posting *ast.Posting) []BookedPosition {
	return l.bookedPositions[posting]
}

// Config returns the options the processed tree sets, beancount's defaults
// for the ones it does not.
func (l *Ledger) Config() *sharedconfig.Config {
	return l.config
}

// DisplayContext returns the per-currency display precision of the
// ledger's source amounts.
func (l *Ledger) DisplayContext() *DisplayContext {
	return l.display
}

// GetAccount returns an account by name
func (l *Ledger) GetAccount(name string) (*Account, bool) {
	account, ok := l.accounts[name]
	return account, ok
}

// Accounts returns all accounts in the ledger
func (l *Ledger) Accounts() map[string]*Account {
	result := make(map[string]*Account, len(l.accounts))
	for name, account := range l.accounts {
		result[name] = account
	}
	return result
}

// GetPrice returns the exchange rate from one currency to another at a given
// date, using forward-fill semantics (most recent price on or before the
// date). Like beancount's get_price, only the pair itself or its inverse
// counts: prices are not chained through other currencies. found is false
// when neither exists.
//
// Same-currency conversions always return 1.0.
func (l *Ledger) GetPrice(date *ast.Date, fromCurrency, toCurrency string) (decimal.Decimal, bool) {
	return l.prices.rate(date, fromCurrency, toCurrency)
}

// processDirective validates a directive, records its errors, and applies
// its delta if validate returned one. A directive of a kind no handler
// takes is skipped.
func (l *Ledger) processDirective(ctx context.Context, directive ast.Directive) {
	handler, ok := handlerRegistry[directive.Kind()]
	if !ok {
		return
	}

	errs, delta := handler.validate(ctx, l, directive)
	l.errors = append(l.errors, errs...)
	if delta != nil {
		handler.apply(ctx, l, directive, delta)
	}
}

func (l *Ledger) applyOpen(delta *openDelta) {
	accountName := string(delta.account)
	if delta.reopen {
		l.accounts[accountName].CloseDate = nil
		return
	}

	account := &Account{
		name:      delta.account,
		Type:      delta.account.Root(),
		OpenDate:  delta.openDate,
		inventory: newInventory(),
	}
	// Postings made before the open keep counting, as in beancount.
	if early, ok := l.unopened[accountName]; ok {
		account.inventory = early.inventory
		account.postings = early.postings
		delete(l.unopened, accountName)
	}
	l.accounts[accountName] = account
}

// posted returns the account of that name, opened or only posted to. The
// two are kept apart because validation takes an account in l.accounts as
// opened.
func (l *Ledger) posted(name string) (*Account, bool) {
	if account, ok := l.accounts[name]; ok {
		return account, true
	}
	account, ok := l.unopened[name]
	return account, ok
}

// allAccounts yields every account, opened or only posted to, each once, in
// no order.
func (l *Ledger) allAccounts() iter.Seq[*Account] {
	return func(yield func(*Account) bool) {
		for _, accounts := range []map[string]*Account{l.accounts, l.unopened} {
			for _, account := range accounts {
				if !yield(account) {
					return
				}
			}
		}
	}
}

func byAccountName(a, b *Account) int { return cmp.Compare(a.name, b.name) }

// subtree returns what an account and the accounts under it hold in a
// currency. Like beancount's, a balance assertion sees the whole subtree:
// `balance Assets:Bank` counts Assets:Bank:Checking, opened or not. Like
// beancount's, which adds every account's positions to one inventory, it
// merges the subtree's lots by their key, dropping one that sums to zero,
// and then sums their units: 60.00 USD in one account and -60.00 USD in
// another leave 0, not 0.00.
func (l *Ledger) subtree(account ast.Account, currency string) decimal.Decimal {
	prefix := string(account) + ":"
	var under []*Account
	for acc := range l.allAccounts() {
		if acc.name == account || strings.HasPrefix(string(acc.name), prefix) {
			under = append(under, acc)
		}
	}
	slices.SortFunc(under, byAccountName)
	// Each merged lot keeps the order it entered the inventory in. Like a
	// key leaving a Python dict, a lot summing to zero gives up its place,
	// and one of its key coming back enters last.
	type mergedLot struct {
		sum   decimal.Decimal
		order int
	}
	merged := make(map[lotKey]mergedLot)
	order := 0
	for _, acc := range under {
		for _, lot := range acc.inventory.lots[currency] {
			m, held := merged[lot.key]
			if !held {
				m.order = order
				order++
			}
			if m.sum = pydecimal.Add(m.sum, lot.amount); m.sum.IsZero() {
				delete(merged, lot.key)
			} else {
				merged[lot.key] = m
			}
		}
	}
	lots := slices.SortedFunc(maps.Values(merged), func(a, b mergedLot) int { return a.order - b.order })
	held := pydecimal.Zero
	for _, m := range lots {
		held = pydecimal.Add(held, m.sum)
	}
	return held
}

func (l *Ledger) applyClose(delta *closeDelta) {
	if account, ok := l.accounts[delta.accountName]; ok {
		account.CloseDate = delta.closeDate
	}
}

// applyTransaction replays a booked transaction's positions onto its
// accounts' inventories and records the posting history and Import ID. A
// posting to an account that is not open yet is kept for the account's open.
func (l *Ledger) applyTransaction(txn *ast.Transaction, booked *bookedTransaction) {
	if id, ok := importID(txn); ok && id != "" {
		if _, seen := l.importIDs[id]; !seen {
			l.importIDs[id] = txn
		}
	}
	for _, bp := range booked.postings {
		accountName := string(bp.posting.Account)
		account, ok := l.posted(accountName)
		if !ok {
			account = &Account{name: bp.posting.Account, Type: bp.posting.Account.Root(), inventory: newInventory()}
			l.unopened[accountName] = account
		}
		for _, position := range bp.positions {
			account.inventory.addLot(bp.commodity, position.Units, position.lotSpec())
		}
		account.postings = append(account.postings, &accountPosting{
			transaction: txn,
			posting:     bp.posting,
			seq:         l.appliedPostings,
		})
		l.appliedPostings++
	}
}

func (l *Ledger) applyPrice(price *ast.Price) {
	amount, err := ParseAmount(price.Amount)
	if err != nil {
		panic(fmt.Sprintf("BUG: amount parsing failed after validation: %v", err))
	}
	l.prices.add(price.Date(), string(price.Commodity), price.Amount.Currency, amount)
}

func (l *Ledger) applyCommodity(delta *commodityDelta) {
	l.commodities[delta.commodityID] = true
}
