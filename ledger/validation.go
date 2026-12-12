package ledger

import (
	"errors"
	"strings"
	"time"
)

type Validatable interface{ Validate() error }

func CheckValid(v Validatable) error { return v.Validate() }
func (t Transaction) Validate() error {
	if t.Amount <= 0 {
		return errors.New("amount must be positive")
	}
	if strings.TrimSpace(t.Category) == "" {
		return errors.New("category is required")
	}
	if _, err := time.Parse(time.DateOnly, t.Date); err != nil {
		return errors.New("expected date YYYY-MM-DD")
	}
	return nil
}
func (b Budget) Validate() error {
	if b.Limit <= 0 {
		return errors.New("limit must be positive")
	}
	if strings.TrimSpace(b.Category) == "" {
		return errors.New("category is required")
	}
	return nil
}
