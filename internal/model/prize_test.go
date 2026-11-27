package model

import "testing"

func TestMonetaryPrize(t *testing.T) {
	for _, c := range []struct {
		pool, status, currency string
		amount                 float64
		known                  bool
	}{
		{"$10,000", "known", "USD", 10000, true}, {"1,5 млн ₽", "known", "RUB", 1500000, true}, {"10 000 EUR", "known", "EUR", 10000, true}, {"₹500,000", "known", "INR", 500000, true}, {"$0", "known", "USD", 0, true}, {"Призы и мерч", "unknown", "", 0, false}, {"", "none", "", 0, true},
	} {
		a, currency, k := MonetaryPrize(c.pool, c.status)
		if a != c.amount || currency != c.currency || k != c.known {
			t.Fatalf("%s: %v %s %v", c.pool, a, currency, k)
		}
	}
}
