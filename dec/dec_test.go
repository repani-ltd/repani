package dec

import (
	"strings"
	"testing"

	"repani.com/row"
)

func d(m int64, s int) Big { return Of(row.Decimal{Mantissa: m, Scale: s}) }

// TestKnown: answers worked by hand.
func TestKnown(t *testing.T) {
	div := func(a, b Big, s int) Big {
		q, err := a.Div(b, s)
		if err != nil {
			t.Fatal(err)
		}
		return q
	}
	for _, c := range []struct {
		got  Big
		want string
	}{
		{d(9000, 2).Add(d(15, 1)), "91.50"},
		{d(15, 1).Sub(d(9000, 2)), "-88.50"},
		{d(9000, 2).Mul(d(1725, 1)), "15525.000"},
		{d(15525000, 3).Round(0), "15525"},
		{d(9000, 2).Mul(Int(172)).Round(0), "15480"}, // 90.00 EUR at 172
		{div(Int(9000), Int(7), 2), "1285.71"},
		{div(Int(1), Int(3), 4), "0.3333"},
		{div(Int(2), Int(3), 4), "0.6667"},
		{div(d(-2, 0), Int(3), 4), "-0.6667"},
		{div(d(9000, 2), d(58, 4), 0), "15517"}, // 90.00 at 1 JPY = 0.0058 EUR
		{d(25, 1).Round(0), "3"},
		{d(-25, 1).Round(0), "-3"},
		{d(125, 3).Round(2), "0.13"},
		{d(-125, 3).Round(2), "-0.13"},
		{d(124, 3).Round(2), "0.12"},
		{d(5, 2).Round(4), "0.0500"},
		{Sum(), "0"},
		{Sum(d(1, 1), d(2, 2), Int(3)), "3.12"},
		{d(5, 2).Neg(), "-0.05"},
		{Int(1500), "1500"},
		// ₩100,000,000 x ₩100,000,000: 10^16, past ROW, exact in between
		{Int(100000000).Mul(Int(100000000)), "10000000000000000"},
		{div(Int(100000000).Mul(Int(100000000)), Int(100000000), 0), "100000000"},
	} {
		if s := c.got.String(); s != c.want {
			t.Errorf("got %s, want %s", s, c.want)
		}
	}
	if d(900, 1).Cmp(d(9000, 2)) != 0 || d(1, 0).Cmp(d(99, 2)) != 1 || Int(-1).Cmp(Int(0)) != -1 {
		t.Error("Cmp")
	}
	if _, err := Int(1).Div(Int(0), 2); err != ErrZero {
		t.Errorf("division by zero: %v", err)
	}
	if v, err := d(1<<53-1, 15).Decimal(); err != nil || v.Mantissa != 1<<53-1 {
		t.Errorf("the largest: %v %v", v, err)
	}
	for _, c := range []struct {
		b    Big
		want string
	}{
		{Int(1 << 53), "is beyond ROW's range"},
		{Int(100000000).Mul(Int(100000000)), "is beyond ROW's range"},
		{d(1, 15).Mul(d(1, 1)), "scale 16, beyond ROW's 15"},
	} {
		if _, err := c.b.Decimal(); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", c.b, err, c.want)
		}
	}
}
