package model

import (
	"regexp"
	"strconv"
	"strings"
)

var prizeNumber = regexp.MustCompile(`[0-9]+(?:[.,][0-9]+)*`)

// MonetaryPrize keeps currencies separate: it never invents an exchange rate.
func MonetaryPrize(pool, status string) (amount float64, currency string, known bool) {
	if status == "none" {
		return 0, "", true
	}
	value := strings.ToUpper(strings.NewReplacer("\u00a0", "", "\u202f", "", " ", "").Replace(pool))
	for _, c := range []struct {
		code    string
		markers []string
	}{{"USD", []string{"USD", "US$", "$"}}, {"RUB", []string{"RUB", "₽", "РУБ"}}, {"EUR", []string{"EUR", "€"}}, {"INR", []string{"INR", "₹"}}, {"GBP", []string{"GBP", "£"}}} {
		for _, m := range c.markers {
			if strings.Contains(value, m) {
				currency = c.code
				break
			}
		}
		if currency != "" {
			break
		}
	}
	if currency == "" {
		return 0, "", false
	}
	raw := prizeNumber.FindString(value)
	if raw == "" {
		return 0, currency, false
	}
	// A single comma with one/two decimal digits is decimal; groups of three are thousands.
	if strings.Contains(raw, ",") && !strings.Contains(raw, ".") && strings.Count(raw, ",") == 1 && len(strings.Split(raw, ",")[1]) <= 2 {
		raw = strings.ReplaceAll(raw, ",", ".")
	} else {
		raw = strings.ReplaceAll(raw, ",", "")
	}
	var err error
	amount, err = strconv.ParseFloat(raw, 64)
	if err != nil {
		return 0, currency, false
	}
	lower := strings.ToLower(pool)
	if strings.Contains(lower, "млн") || strings.Contains(lower, "million") {
		amount *= 1e6
	} else if strings.Contains(lower, "тыс") || strings.Contains(lower, "thousand") || regexp.MustCompile(`(?i)[0-9]\s*k\b`).MatchString(pool) {
		amount *= 1e3
	}
	return amount, currency, true
}
