package domain

import (
	"fmt"
	"time"
)

type Period struct {
	From string
	To   string
}

func ParsePeriod(from, to string) (Period, error) {
	start, startErr := time.Parse(time.DateOnly, from)
	end, endErr := time.Parse(time.DateOnly, to)
	if startErr != nil || endErr != nil || start.Year() < 1 || start.After(end) {
		return Period{}, fmt.Errorf("%w: expected from and to in YYYY-MM-DD order", ErrInvalidInput)
	}
	return Period{From: from, To: to}, nil
}
