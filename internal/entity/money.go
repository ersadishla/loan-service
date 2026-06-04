package entity

import "github.com/shopspring/decimal"

// Money holds a Rupiah amount as a fixed-point decimal to keep arithmetic exact
// (no float rounding). Compared by value.
type Money struct {
	amount decimal.Decimal
}

func Rupiah(amount int64) Money { return Money{amount: decimal.NewFromInt(amount)} }

// NewMoney builds Money from a decimal (e.g. decoded from a request body).
func NewMoney(amount decimal.Decimal) Money { return Money{amount: amount} }

func (m Money) Add(o Money) Money        { return Money{m.amount.Add(o.amount)} }
func (m Money) Equal(o Money) bool       { return m.amount.Equal(o.amount) }
func (m Money) IsZero() bool             { return m.amount.IsZero() }
func (m Money) GreaterThan(o Money) bool { return m.amount.GreaterThan(o.amount) }
func (m Money) Decimal() decimal.Decimal { return m.amount }

func (m Money) String() string { return "Rp " + m.amount.String() }
