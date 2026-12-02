// Package money is the payments view of an amount (minor units + code).
package money

// Money keeps money out of floats.
type Money struct {
	MinorUnits int64
	Currency   string
}
