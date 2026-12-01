// Package config owns Beancount option parsing and typed processing configuration.
package config

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/robinvdvleuten/beancount/ast"
	"github.com/robinvdvleuten/beancount/internal/pydecimal"
	"github.com/robinvdvleuten/beancount/internal/pyrepr"
	"github.com/shopspring/decimal"
)

// AccountNames holds the customizable account root names.
type AccountNames struct {
	Assets      string
	Liabilities string
	Equity      string
	Income      string
	Expenses    string
}

// root returns the name of an account type's root, to read or to set.
func (n *AccountNames) root(accountType ast.AccountType) *string {
	switch accountType {
	case ast.AccountTypeAssets:
		return &n.Assets
	case ast.AccountTypeLiabilities:
		return &n.Liabilities
	case ast.AccountTypeEquity:
		return &n.Equity
	case ast.AccountTypeIncome:
		return &n.Income
	case ast.AccountTypeExpenses:
		return &n.Expenses
	default:
		panic(fmt.Sprintf("invalid account type: %v", accountType))
	}
}

// AccountTypes lists the account types in beancount's order.
var AccountTypes = [...]ast.AccountType{
	ast.AccountTypeAssets, ast.AccountTypeLiabilities, ast.AccountTypeEquity,
	ast.AccountTypeIncome, ast.AccountTypeExpenses,
}

// Tolerance holds tolerance-inference options.
type Tolerance struct {
	Defaults      map[string]decimal.Decimal
	Multiplier    decimal.Decimal
	InferFromCost bool

	// PreciseInterpolation is use_precise_interpolation: interpolated
	// numbers are rounded to the finest tolerance a transaction's numbers
	// imply, not the coarsest.
	PreciseInterpolation bool
}

// NewTolerance returns the official default tolerance configuration.
func NewTolerance() *Tolerance {
	return &Tolerance{
		Defaults:   make(map[string]decimal.Decimal),
		Multiplier: decimal.NewFromFloat(0.5),
	}
}

// Config holds the options consumed while processing a ledger.
type Config struct {
	Tolerance     *Tolerance
	BookingMethod string
	AccountNames  *AccountNames

	// Title names the ledger, "Beancount" unless the title option says otherwise.
	Title string

	// AllowPipeSeparator silences the error on a deprecated pipe between a
	// transaction's strings, which the parser reports.
	AllowPipeSeparator bool

	// OperatingCurrencies accumulates every operating_currency option in
	// declaration order, matching beancount's list semantics (the option
	// may be declared multiple times; duplicates are preserved).
	OperatingCurrencies []string

	// DisplayPrecision maps a currency to the display_precision number
	// whose exponent fixes its fractional digits in the ledger's display
	// context, which BQL renders amounts with.
	DisplayPrecision map[string]decimal.Decimal

	// ConversionCurrency (conversion_currency) is the imaginary currency
	// the conversion entries of a closed period are priced in, at zero.
	ConversionCurrency string

	// SummaryAccounts are the leaf accounts, under the equity root, that
	// summarizing a period posts to (BQL's FROM OPEN ON, CLOSE and
	// CLEAR). PreviousAccounts and CurrentAccounts join them to the root.
	SummaryAccounts SummaryAccounts
}

// SummaryAccounts holds the account_previous_* and account_current_*
// options, each a leaf account under the equity root.
type SummaryAccounts struct {
	// PreviousBalances (account_previous_balances) holds the balances
	// brought forward from before a period.
	PreviousBalances string
	// PreviousEarnings (account_previous_earnings) holds the income and
	// expenses of before a period.
	PreviousEarnings string
	// PreviousConversions (account_previous_conversions) holds the
	// conversions of before a period.
	PreviousConversions string
	// CurrentEarnings (account_current_earnings) holds the income and
	// expenses of a period that is cleared.
	CurrentEarnings string
	// CurrentConversions (account_current_conversions) holds the
	// conversions of a period that is closed.
	CurrentConversions string
}

// PreviousAccounts returns the accounts summarizing before a period, under
// the equity root, like beancount's options.get_previous_accounts.
func (c *Config) PreviousAccounts() (earnings, balances, conversions string) {
	return c.equityAccount(c.SummaryAccounts.PreviousEarnings),
		c.equityAccount(c.SummaryAccounts.PreviousBalances),
		c.equityAccount(c.SummaryAccounts.PreviousConversions)
}

// CurrentAccounts returns the accounts summarizing a period, under the
// equity root, like beancount's options.get_current_accounts.
func (c *Config) CurrentAccounts() (earnings, conversions string) {
	return c.equityAccount(c.SummaryAccounts.CurrentEarnings),
		c.equityAccount(c.SummaryAccounts.CurrentConversions)
}

func (c *Config) equityAccount(leaf string) string {
	return c.AccountNames.Equity + ":" + leaf
}

// New returns configuration populated with official defaults.
func New() *Config {
	return &Config{
		Tolerance:          NewTolerance(),
		BookingMethod:      "STRICT",
		Title:              "Beancount",
		ConversionCurrency: "NOTHING",
		SummaryAccounts: SummaryAccounts{
			PreviousBalances:    "Opening-Balances",
			PreviousEarnings:    "Earnings:Previous",
			PreviousConversions: "Conversions:Previous",
			CurrentEarnings:     "Earnings:Current",
			CurrentConversions:  "Conversions:Current",
		},
		DisplayPrecision: make(map[string]decimal.Decimal),
		AccountNames: &AccountNames{
			Assets:      "Assets",
			Liabilities: "Liabilities",
			Equity:      "Equity",
			Income:      "Income",
			Expenses:    "Expenses",
		},
	}
}

// ParseOptions builds the configuration from an AST's option directives.
// Like beancount, each option is applied on its own, in order: a scalar
// option's last valid value wins, and an unknown name or invalid value is
// reported at its directive while every other option still applies. An
// option written under a name beancount renamed is reported and still
// applied, under its current name.
func ParseOptions(tree *ast.AST) (*Config, []error) {
	cfg := New()
	var errs []error
	for _, option := range tree.Options {
		errs = append(errs, cfg.ApplyOption(option)...)
	}
	return cfg, errs
}

// CheckOption returns the errors beancount reports for an option directive
// without applying it anywhere, as for an option in an included file, which
// beancount checks and then ignores.
func CheckOption(option *ast.Option) []error {
	return New().ApplyOption(option)
}

// ApplyOption applies one option directive and returns its errors, in
// beancount's order: an unknown or reserved name, a deprecation (a rename
// included), then an invalid value. The parser applies each option as it
// reads it, as beancount's does, to hold the options in effect on a line.
func (c *Config) ApplyOption(option *ast.Option) []error {
	if err := validateOptionName(option); err != nil {
		return []error{err}
	}
	var errs []error
	name := option.Name.Value
	if current, renamed := renamedOptions[name]; renamed {
		errs = append(errs, &RenamedOptionError{Option: option})
		name = current
	}
	if message, deprecated := deprecatedOptions[name]; deprecated {
		errs = append(errs, &DeprecatedOptionError{Option: option, Msg: message})
	}
	if set := options[name]; set != nil {
		if err := set(c, option.Value.Value); err != nil {
			errs = append(errs, &OptionValueError{Option: option, Err: err})
		}
	}
	return errs
}

// options are the options official beancount lets a ledger set
// (transcribed from beancount/parser/options.py), each with how its value
// is applied: a scalar option takes the latest value, a list option
// accumulates. One without a setter is accepted and ignored, exactly like
// official beancount; a renamed one is applied under its current name.
var options = map[string]func(c *Config, value string) error{
	"title": func(c *Config, value string) error {
		c.Title = value
		return nil
	},
	"name_assets":                  rootName(ast.AccountTypeAssets),
	"name_liabilities":             rootName(ast.AccountTypeLiabilities),
	"name_equity":                  rootName(ast.AccountTypeEquity),
	"name_income":                  rootName(ast.AccountTypeIncome),
	"name_expenses":                rootName(ast.AccountTypeExpenses),
	"account_previous_balances":    leafAccount(func(c *Config) *string { return &c.SummaryAccounts.PreviousBalances }),
	"account_previous_earnings":    leafAccount(func(c *Config) *string { return &c.SummaryAccounts.PreviousEarnings }),
	"account_previous_conversions": leafAccount(func(c *Config) *string { return &c.SummaryAccounts.PreviousConversions }),
	"account_current_earnings":     leafAccount(func(c *Config) *string { return &c.SummaryAccounts.CurrentEarnings }),
	"account_current_conversions":  leafAccount(func(c *Config) *string { return &c.SummaryAccounts.CurrentConversions }),
	// Checked like beancount checks it, and not used: the balance tree
	// names its unrealized gains account itself (ledger/balance_tree.go).
	"account_unrealized_gains": leafAccount(func(*Config) *string { return new(string) }),
	"account_rounding":         nil,
	"conversion_currency": func(c *Config, value string) error {
		c.ConversionCurrency = value
		return nil
	},
	"inferred_tolerance_default": func(c *Config, value string) error {
		currency, tolerance, err := parseCurrencyNumber(value)
		if err != nil {
			return err
		}
		c.Tolerance.Defaults[currency] = tolerance
		return nil
	},
	"tolerance_multiplier": func(c *Config, value string) error {
		multiplier, err := parseNumber(value)
		if err != nil {
			return err
		}
		c.Tolerance.Multiplier = multiplier
		return nil
	},
	"inferred_tolerance_multiplier": nil,
	"infer_tolerance_from_cost": func(c *Config, value string) error {
		// Like beancount's boolean options without a converter.
		lower := strings.ToLower(value)
		c.Tolerance.InferFromCost = lower == "true" || lower == "on" || value == "1"
		return nil
	},
	"use_precise_interpolation": func(c *Config, value string) error {
		c.Tolerance.PreciseInterpolation = validateBoolean(value)
		return nil
	},
	"display_precision": func(c *Config, value string) error {
		currency, example, err := parseCurrencyNumber(value)
		if err != nil {
			return err
		}
		c.DisplayPrecision[currency] = example
		return nil
	},
	"documents": nil,
	"operating_currency": func(c *Config, value string) error {
		c.OperatingCurrencies = append(c.OperatingCurrencies, value)
		return nil
	},
	"render_commas":          nil,
	"plugin_processing_mode": nil,
	"long_string_maxlines":   nil,
	"booking_method": func(c *Config, value string) error {
		if !IsBookingMethod(value) {
			// Like beancount, which quotes the KeyError from its Booking enum.
			return beancountError(pyrepr.String(value))
		}
		c.BookingMethod = value
		return nil
	},
	"allow_pipe_separator": func(c *Config, value string) error {
		c.AllowPipeSeparator = validateBoolean(value)
		return nil
	},
	"allow_deprecated_none_for_tags_and_links": nil,
	"insert_pythonpath":                        nil,
}

// rootName sets an account type's root name, checked like beancount's
// options_validate_root_account.
func rootName(accountType ast.AccountType) func(*Config, string) error {
	return func(c *Config, value string) error {
		if !rootComponentRegex.MatchString(value) {
			return beancountError("Invalid root account name: " + pyrepr.String(value))
		}
		*c.AccountNames.root(accountType) = value
		return nil
	}
}

// leafAccount sets a leaf account option, checked like beancount's
// options_validate_leaf_account.
func leafAccount(field func(*Config) *string) func(*Config, string) error {
	return func(c *Config, value string) error {
		if !isValidLeafAccount(value) {
			return beancountError("Invalid leaf account name: " + pyrepr.String(value))
		}
		*field(c) = value
		return nil
	}
}

// reservedOptions exist in official beancount but are derived outputs (or the
// deprecated plugin option) that may not be set from a ledger file.
var reservedOptions = map[string]bool{
	"filename":    true,
	"include":     true,
	"input_hash":  true,
	"dcontext":    true,
	"commodities": true,
	"plugin":      true,
}

// renamedOptions maps an option name beancount has renamed to its current
// name (the alias of its descriptor in beancount/parser/options.py).
var renamedOptions = map[string]string{
	"inferred_tolerance_multiplier": "tolerance_multiplier",
}

// deprecatedOptions maps an option beancount deprecates, whatever its
// value, to the message it reports it with.
var deprecatedOptions = map[string]string{
	"allow_pipe_separator":                     "Allowing pipe separator temporarily; this will go away eventually.",
	"allow_deprecated_none_for_tags_and_links": "Allowing None for tags and link will go away eventually.",
}

// currentName returns the name an option goes by: the one it was renamed
// to, or its own.
func currentName(name string) string {
	if renamed, ok := renamedOptions[name]; ok {
		return renamed
	}
	return name
}

// RenamedOptionError reports an option directive written under a name
// beancount has renamed. The option still applies.
type RenamedOptionError struct {
	Option *ast.Option
}

func (e *RenamedOptionError) Error() string { return optionError(e.Option, e.Message()) }

// Kind names the kind of error.
func (e *RenamedOptionError) Kind() string { return "RenamedOptionError" }

// Message is the error's text without its Error line.
func (e *RenamedOptionError) Message() string {
	return fmt.Sprintf("Renamed to '%s'.", currentName(e.Option.Name.Value))
}

// GetPosition returns the source position of the renamed option directive.
func (e *RenamedOptionError) GetPosition() ast.Position { return e.Option.Position() }

// DeprecatedOptionError reports an option directive beancount deprecates,
// in beancount's words. The option is still accepted.
type DeprecatedOptionError struct {
	Option *ast.Option
	Msg    string
}

func (e *DeprecatedOptionError) Error() string { return optionError(e.Option, e.Msg) }

// Kind names the kind of error.
func (e *DeprecatedOptionError) Kind() string { return "DeprecatedOptionError" }

// Message is the error's text without its Error line.
func (e *DeprecatedOptionError) Message() string { return e.Msg }

// GetPosition returns the source position of the deprecated option directive.
func (e *DeprecatedOptionError) GetPosition() ast.Position { return e.Option.Position() }

// InvalidOptionError reports an option directive official beancount rejects.
type InvalidOptionError struct {
	Option   *ast.Option
	Reserved bool
}

func (e *InvalidOptionError) Error() string { return optionError(e.Option, e.Message()) }

// Kind names the kind of error.
func (e *InvalidOptionError) Kind() string { return "InvalidOptionError" }

// Message is the error's text without its Error line.
func (e *InvalidOptionError) Message() string {
	if e.Reserved {
		return fmt.Sprintf("Option '%s' may not be set", e.Option.Name.Value)
	}
	return fmt.Sprintf("Invalid option: '%s'", e.Option.Name.Value)
}

// GetPosition returns the source position of the offending option directive.
func (e *InvalidOptionError) GetPosition() ast.Position { return e.Option.Position() }

func validateOptionName(option *ast.Option) error {
	name := option.Name.Value
	if _, known := options[name]; known {
		return nil
	}
	return &InvalidOptionError{Option: option, Reserved: reservedOptions[name]}
}

// OptionValueError reports an option directive whose value is invalid. Like
// beancount, it names a renamed option by its current name.
type OptionValueError struct {
	Option *ast.Option
	Err    error
}

func (e *OptionValueError) Error() string { return optionError(e.Option, e.Message()) }

// Kind names the kind of error.
func (e *OptionValueError) Kind() string { return "OptionValueError" }

// Message is the error's text without its Error line.
func (e *OptionValueError) Message() string {
	return fmt.Sprintf("Error for option '%s': %v", currentName(e.Option.Name.Value), e.Err)
}

func (e *OptionValueError) Unwrap() error { return e.Err }

// GetPosition returns the source position of the offending option directive.
func (e *OptionValueError) GetPosition() ast.Position { return e.Option.Position() }

// optionError returns an option error's text: the option's Error line, then
// the message.
func optionError(option *ast.Option, message string) string {
	pos := option.Position()
	return fmt.Sprintf("%s:%d: %s", pos.Filename, pos.Line, message)
}

// validateBoolean reads a boolean option like beancount's
// options_validate_boolean, which takes any value.
func validateBoolean(value string) bool {
	switch strings.ToLower(value) {
	case "1", "true", "yes":
		return true
	}
	return false
}

// beancountError is an option error in beancount's own words, which start
// with a capital.
type beancountError string

func (e beancountError) Error() string { return string(e) }

// currencyNumberRegex is beancount's options_validate_tolerance_map
// pattern. Like Python's re.match it anchors at the start only, and its
// greedy currency splits the value at the last colon a number follows.
// Python's \d is any Unicode decimal digit.
var currencyNumberRegex = regexp.MustCompile(`^(.*):([\p{Nd}.]+)`)

// parseCurrencyNumber reads a CURRENCY:NUMBER option value, with
// beancount's error messages.
func parseCurrencyNumber(value string) (string, decimal.Decimal, error) {
	match := currencyNumberRegex.FindStringSubmatch(value)
	if match == nil {
		return "", decimal.Decimal{}, beancountError("Invalid value '" + value + "'")
	}
	number, err := parseNumber(match[2])
	if err != nil {
		return "", decimal.Decimal{}, err
	}
	return match[1], number, nil
}

// numberSeparators are the characters beancount's D() drops from a number
// before reading it: thousands separators and spaces.
var numberSeparators = strings.NewReplacer(",", "", " ", "")

// parseNumber reads an option's number as beancount's D() does: an empty
// value is 0, and commas and spaces are dropped before Python's Decimal
// reads the rest. Unlike D(), it rejects an infinity or a NaN, which
// beancount takes and then fails on in its first tolerance.
func parseNumber(value string) (decimal.Decimal, error) {
	if value == "" {
		return decimal.Zero, nil
	}
	number, err := pydecimal.NewFromString(numberSeparators.Replace(value))
	if err != nil {
		return decimal.Decimal{}, beancountError(fmt.Sprintf("Impossible to create Decimal instance from %s: %v", value, err))
	}
	return number, nil
}

// rootComponentRegex is beancount's ACC_COMP_TYPE_RE, which
// account.is_valid_root matches a root account name against.
var rootComponentRegex = regexp.MustCompile(`^\p{Lu}[\p{L}\p{Nd}-]*$`)

// leafComponentRegex is beancount's ACC_COMP_NAME_RE. Unlike an account
// in a directive, a component may not start with a letter without case.
var leafComponentRegex = regexp.MustCompile(`^[\p{Lu}\p{Nd}][\p{L}\p{Nd}-]*$`)

// isValidLeafAccount reports whether value is a leaf account name, as
// beancount's account.is_valid_leaf checks it: colon-separated components.
func isValidLeafAccount(value string) bool {
	for component := range strings.SplitSeq(value, ":") {
		if !leafComponentRegex.MatchString(component) {
			return false
		}
	}
	return true
}

// IsValidAccountName reports whether an account starts with a configured
// root, as beancount's parser checks every account it reads against the
// names in effect.
func (c *Config) IsValidAccountName(account ast.Account) bool {
	_, ok := c.GetAccountTypeFromName(account.Root())
	return ok
}

// ToAccountTypeName maps a stable account type to its configured root.
func (c *Config) ToAccountTypeName(accountType ast.AccountType) string {
	return *c.AccountNames.root(accountType)
}

// GetAccountTypeFromName maps a configured root to its stable account type.
func (c *Config) GetAccountTypeFromName(name string) (ast.AccountType, bool) {
	for _, accountType := range AccountTypes {
		if *c.AccountNames.root(accountType) == name {
			return accountType, true
		}
	}
	return 0, false
}

// IsBookingMethod reports whether name is one of beancount's booking method
// names, which are case-sensitive: STRICT, STRICT_WITH_SIZE, NONE, FIFO,
// LIFO, HIFO, AVERAGE.
func IsBookingMethod(name string) bool {
	switch name {
	case "STRICT", "STRICT_WITH_SIZE", "NONE", "FIFO", "LIFO", "HIFO", "AVERAGE":
		return true
	}
	return false
}
