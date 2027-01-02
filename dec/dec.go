// Package dec is exact decimal arithmetic over ROW's decimals
// (repani.com/row): add, subtract, multiply, divide to a scale, round,
// compare. It knows no currencies and no units: a decimal is a number.
//
// A Big is a decimal of any size, M x 10^-Scale, for the arithmetic in
// between; Decimal narrows it to a row.Decimal and refuses one beyond
// ROW's range (a mantissa past ±(2^53-1), a scale past 15), never rounding
// to make it fit: rounding is always asked for, by Round or Div, half away
// from zero. dec.js is its JavaScript twin, word for word.
package dec

import (
	"errors"
	"fmt"
	"math/big"

	"repani.com/row"
)

// Big is the decimal M x 10^-Scale, M of any size, Scale 0 or more.
type Big struct {
	M     *big.Int
	Scale int
}

const maxScale = 15

var maxMantissa = big.NewInt(1<<53 - 1)

// ErrZero is a division by zero.
var ErrZero = errors.New("dec: division by zero")

// Of is a row.Decimal as a Big.
func Of(d row.Decimal) Big { return Big{big.NewInt(d.Mantissa), d.Scale} }

// Int is an integer as a Big.
func Int(n int64) Big { return Big{big.NewInt(n), 0} }

func pow10(n int) *big.Int { return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil) }

// at is a's mantissa at the larger scale s (s >= a.Scale).
func (a Big) at(s int) *big.Int { return new(big.Int).Mul(a.M, pow10(s-a.Scale)) }

// Add is a + b, at the larger of their scales.
func (a Big) Add(b Big) Big {
	s := max(a.Scale, b.Scale)
	return Big{new(big.Int).Add(a.at(s), b.at(s)), s}
}

// Sub is a - b, at the larger of their scales.
func (a Big) Sub(b Big) Big {
	s := max(a.Scale, b.Scale)
	return Big{new(big.Int).Sub(a.at(s), b.at(s)), s}
}

// Mul is a x b, exact: its scale is theirs added.
func (a Big) Mul(b Big) Big { return Big{new(big.Int).Mul(a.M, b.M), a.Scale + b.Scale} }

// Neg is -a.
func (a Big) Neg() Big { return Big{new(big.Int).Neg(a.M), a.Scale} }

// Cmp compares a and b by value, across scales: -1, 0 or +1.
func (a Big) Cmp(b Big) int {
	s := max(a.Scale, b.Scale)
	return a.at(s).Cmp(b.at(s))
}

// Sign is -1, 0 or +1.
func (a Big) Sign() int { return a.M.Sign() }

// Round is a at scale s, rounded half away from zero; to a larger scale it
// is exact.
func (a Big) Round(s int) Big {
	if s >= a.Scale {
		return Big{a.at(s), s}
	}
	return Big{divRound(a.M, pow10(a.Scale-s)), s}
}

// Div is a / b at scale s, rounded half away from zero.
func (a Big) Div(b Big, s int) (Big, error) {
	if b.M.Sign() == 0 {
		return Big{}, ErrZero
	}
	// a/b = (a.M / 10^a.Scale) / (b.M / 10^b.Scale); at scale s its mantissa
	// is a.M x 10^(s + b.Scale) / (b.M x 10^a.Scale).
	num := new(big.Int).Mul(a.M, pow10(s+b.Scale))
	den := new(big.Int).Mul(b.M, pow10(a.Scale))
	return Big{divRound(num, den), s}, nil
}

// divRound is n / d rounded half away from zero.
func divRound(n, d *big.Int) *big.Int {
	q, r := new(big.Int).QuoRem(n, d, new(big.Int))
	if new(big.Int).Abs(new(big.Int).Mul(r, big.NewInt(2))).Cmp(new(big.Int).Abs(d)) >= 0 {
		if (n.Sign() < 0) != (d.Sign() < 0) {
			q.Sub(q, big.NewInt(1))
		} else {
			q.Add(q, big.NewInt(1))
		}
	}
	return q
}

// Sum is the sum of xs, 0 when there are none.
func Sum(xs ...Big) Big {
	s := Int(0)
	for _, x := range xs {
		s = s.Add(x)
	}
	return s
}

// Decimal is a as a row.Decimal, at its own scale: an error when that is
// beyond ROW's range. Nothing is rounded to make it fit.
func (a Big) Decimal() (row.Decimal, error) {
	if a.Scale > maxScale {
		return row.Decimal{}, fmt.Errorf("dec: %s has scale %d, beyond ROW's %d", a, a.Scale, maxScale)
	}
	if new(big.Int).Abs(a.M).Cmp(maxMantissa) > 0 {
		return row.Decimal{}, fmt.Errorf("dec: %s is beyond ROW's range", a)
	}
	return row.Decimal{Mantissa: a.M.Int64(), Scale: a.Scale}, nil
}

// String is a as decimal text, digits then a point then Scale digits:
// 90.00, -0.05, 1500.
func (a Big) String() string {
	neg := a.M.Sign() < 0
	s := new(big.Int).Abs(a.M).String()
	if a.Scale > 0 {
		if len(s) <= a.Scale {
			s = fmt.Sprintf("%0*s", a.Scale+1, s)
		}
		s = s[:len(s)-a.Scale] + "." + s[len(s)-a.Scale:]
	}
	if neg {
		s = "-" + s
	}
	return s
}
