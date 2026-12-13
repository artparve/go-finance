package domain

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Money is an amount in hundredths of a ruble. JSON uses decimal rubles.
type Money int64

const MaxMoney Money = 99_999_999_999_999

func (m Money) String() string {
	hundredths := int64(m % 100)
	rubles := int64(m / 100)
	if hundredths < 0 {
		hundredths = -hundredths
	}
	if m < 0 && rubles == 0 {
		return fmt.Sprintf("-0.%02d", hundredths)
	}
	return fmt.Sprintf("%d.%02d", rubles, hundredths)
}

func (m Money) MarshalJSON() ([]byte, error) {
	return []byte(m.String()), nil
}

func (m *Money) UnmarshalJSON(data []byte) error {
	value, err := ParseMoney(string(data))
	if err == nil {
		*m = value
	}
	return err
}

func ParseMoney(raw string) (Money, error) {
	value, negative := strings.CutPrefix(raw, "-")
	whole, fraction, hasFraction := strings.Cut(value, ".")
	badAmount := fmt.Errorf("expected a decimal amount with up to two fractional digits")
	rubles, err := strconv.ParseUint(whole, 10, 64)
	if err != nil || rubles > math.MaxInt64/100 {
		return 0, badAmount
	}
	var kopecks uint64
	if hasFraction {
		if len(fraction) < 1 || len(fraction) > 2 {
			return 0, badAmount
		}
		kopecks, err = strconv.ParseUint(fraction, 10, 8)
		if err != nil {
			return 0, badAmount
		}
		if len(fraction) == 1 {
			kopecks *= 10
		}
	}
	units := rubles*100 + kopecks
	if units > math.MaxInt64 {
		return 0, badAmount
	}
	amount := Money(units)
	if negative {
		amount = -amount
	}
	return amount, nil
}
