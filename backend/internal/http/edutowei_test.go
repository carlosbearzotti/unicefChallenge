package http

import (
	"math/big"
	"testing"
)

func mustBig(t *testing.T, s string) *big.Int {
	t.Helper()
	n, ok := new(big.Int).SetString(s, 10)
	if !ok {
		t.Fatalf("big.Int invalido: %q", s)
	}
	return n
}

func TestEduToWei(t *testing.T) {
	wei := big.NewInt(1e18)
	cases := []struct {
		in   string
		want *big.Int
		err  bool
	}{
		{"0", big.NewInt(0), false},
		{"50", new(big.Int).Mul(wei, big.NewInt(50)), false},
		{"50.00000000", new(big.Int).Mul(wei, big.NewInt(50)), false},
		{"1.5", new(big.Int).Add(wei, new(big.Int).Div(wei, big.NewInt(2))), false},
		{"0.00000001", big.NewInt(10000000000), false},
		{"1000000.123456789012345678", mustBig(t, "1000000123456789012345678"), false},
		{"", big.NewInt(0), false},
		{"-1", new(big.Int).Neg(wei), false},
		{"abc", nil, true},
		{"50..0", nil, true},
	}
	for _, c := range cases {
		got, err := eduToWei(c.in)
		if c.err {
			if err == nil {
				t.Errorf("eduToWei(%q): esperava erro, obteve %v", c.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("eduToWei(%q): erro inesperado: %v", c.in, err)
			continue
		}
		if got.Cmp(c.want) != 0 {
			t.Errorf("eduToWei(%q) = %s, esperava %s", c.in, got, c.want)
		}
	}
}
