package ledger

import (
	"fmt"

	"github.com/robinvdvleuten/beancount/ast"
	"github.com/robinvdvleuten/beancount/internal/pydecimal"
	"github.com/shopspring/decimal"
)

// ParseAmount converts a ast.Amount to a decimal.Decimal.
// Arithmetic expressions are evaluated by the parser before reaching the ledger.
func ParseAmount(amount *ast.Amount) (decimal.Decimal, error) {
	if amount == nil {
		return decimal.Zero, fmt.Errorf("amount is nil")
	}

	d, err := decimal.NewFromString(amount.Value)
	if err != nil {
		return decimal.Zero, fmt.Errorf("invalid amount value %q: %w", amount.Value, err)
	}

	return d, nil
}

// mustParseAmount converts a ast.Amount to a decimal.Decimal and panics on
// error. Use it only where the amount is certain to be valid, as a padding
// transaction's is.
func mustParseAmount(amount *ast.Amount) decimal.Decimal {
	d, err := ParseAmount(amount)
	if err != nil {
		panic(err)
	}
	return d
}

// amountEqual checks if two amounts are equal within tolerance
func amountEqual(a, b decimal.Decimal, tolerance decimal.Decimal) bool {
	diff := pydecimal.Sub(a, b).Abs()
	return diff.LessThanOrEqual(tolerance)
}
