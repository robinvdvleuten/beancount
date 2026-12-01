package ledger

import (
	"context"
	"testing"

	"github.com/alecthomas/assert/v2"
	"github.com/robinvdvleuten/beancount/ast"
	"github.com/robinvdvleuten/beancount/parser"
)

// processed returns the ledger of source, whatever it reports.
func processed(t *testing.T, source string) *Ledger {
	t.Helper()
	ctx := context.Background()
	l := New()
	_, err := l.Process(ctx, parser.MustParseString(ctx, source))
	assert.NoError(t, err)
	return l
}

// treeLines renders each node as "name balance" for comparing tree shapes.
func treeLines(nodes []*BalanceNode) []string {
	var lines []string
	var walk func(node *BalanceNode)
	walk = func(node *BalanceNode) {
		lines = append(lines, node.Name+" "+node.Balance.Get("USD").String())
		for _, child := range node.Children {
			walk(child)
		}
	}
	for _, node := range nodes {
		walk(node)
	}
	return lines
}

// An intermediate account with a single descendant must still be linked to
// its own parent, so the descendant counts toward the root.
func TestBalanceTreeSingleLeafUnderIntermediates(t *testing.T) {
	l := processed(t, `
2024-01-01 * "t"
  Expenses:Health:Dental:Insurance  7 USD
  Expenses:Food                     3 USD
  Liabilities:US:Chase:Slate      -10 USD
`)

	tree, err := l.GetBalanceTree(nil, nil, nil, ValuationUnits, false)
	assert.NoError(t, err)
	assert.Equal(t, []string{
		"Liabilities -10",
		"Liabilities:US -10",
		"Liabilities:US:Chase -10",
		"Liabilities:US:Chase:Slate -10",
		"Expenses 10",
		"Expenses:Food 3",
		"Expenses:Health 7",
		"Expenses:Health:Dental 7",
		"Expenses:Health:Dental:Insurance 7",
	}, treeLines(tree.Roots))
	assert.Equal(t, []string{"USD"}, tree.Currencies)
}

func TestBalanceTreeTypeWithoutAccounts(t *testing.T) {
	l := processed(t, `
2024-01-01 * "t"
  Assets:Cash     5 USD
  Income:Salary  -5 USD
`)

	tree, err := l.GetBalanceTree([]ast.AccountType{ast.AccountTypeAssets, ast.AccountTypeLiabilities}, nil, nil, ValuationUnits, false)
	assert.NoError(t, err)
	assert.Equal(t, []string{"Assets 5", "Assets:Cash 5"}, treeLines(tree.Roots))
}

// The types select the roots the options name: an account under a default
// name the ledger has renamed is under no root.
func TestBalanceTreeConfiguredTypeNames(t *testing.T) {
	l := processed(t, `
option "name_assets" "Vermoegen"

2024-01-01 * "t"
  Vermoegen:Kasse   5 USD
  Assets:Cash       7 USD
  Income:Salary   -12 USD
`)

	tree, err := l.GetBalanceTree([]ast.AccountType{ast.AccountTypeAssets}, nil, nil, ValuationUnits, false)
	assert.NoError(t, err)
	assert.Equal(t, []string{"Vermoegen 5", "Vermoegen:Kasse 5"}, treeLines(tree.Roots))
}

func TestBalanceTreeDateRange(t *testing.T) {
	l := processed(t, `
2024-01-05 * "t"
  Expenses:Food  10 USD
  Assets:Cash

2024-02-05 * "t"
  Expenses:Food  20 USD
  Assets:Cash

2024-03-05 * "t"
  Expenses:Food  40 USD
  Assets:Cash
`)
	expenses := []ast.AccountType{ast.AccountTypeExpenses}

	tree, err := l.GetBalanceTree(expenses, newTestDate("2024-02-01"), newTestDate("2024-02-29"), ValuationUnits, false)
	assert.NoError(t, err)
	assert.Equal(t, []string{"Expenses 20", "Expenses:Food 20"}, treeLines(tree.Roots))
	assert.Equal(t, "2024-02-01", *tree.StartDate)
	assert.Equal(t, "2024-02-29", *tree.EndDate)

	tree, err = l.GetBalanceTree(expenses, newTestDate("2024-02-05"), newTestDate("2024-02-05"), ValuationUnits, false)
	assert.NoError(t, err)
	assert.Equal(t, []string{"Expenses 20", "Expenses:Food 20"}, treeLines(tree.Roots))

	tree, err = l.GetBalanceTree(expenses, nil, newTestDate("2024-02-05"), ValuationUnits, false)
	assert.NoError(t, err)
	assert.Equal(t, []string{"Expenses 30", "Expenses:Food 30"}, treeLines(tree.Roots))
	assert.Equal(t, (*string)(nil), tree.StartDate)
	assert.Equal(t, "2024-02-05", *tree.EndDate)
}
