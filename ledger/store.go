package ledger

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"sync"
)

var ErrBudgetExceeded = errors.New("budget exceeded")

type Budget struct {
	Category string `json:"category"`
	Limit    int64  `json:"limit"`
}

type Transaction struct {
	ID                          int
	Amount                      int64
	Category, Description, Date string
}

type Store struct {
	budgets      map[string]Budget
	spent        map[string]int64
	mu           sync.RWMutex
	transactions []Transaction
}

func New() *Store { return &Store{budgets: make(map[string]Budget), spent: make(map[string]int64)} }
func (s *Store) AddTransaction(tx Transaction) (Transaction, error) {
	if err := tx.Validate(); err != nil {
		return Transaction{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	spent := s.spent[tx.Category]
	if b, ok := s.budgets[tx.Category]; ok && tx.Amount > b.Limit-spent {
		return Transaction{}, ErrBudgetExceeded
	}
	if tx.Amount > 0 && spent > (1<<63-1)-tx.Amount {
		return Transaction{}, errors.New("total overflow")
	}
	s.spent[tx.Category] += tx.Amount
	tx.ID = len(s.transactions) + 1
	s.transactions = append(s.transactions, tx)
	return tx, nil
}
func (s *Store) ListTransactions() []Transaction {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]Transaction{}, s.transactions...)
}
func (s *Store) SetBudget(b Budget) error {
	if err := b.Validate(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.budgets[b.Category] = b
	return nil
}
func (s *Store) ListBudgets() []Budget {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Budget, 0, len(s.budgets))
	for _, b := range s.budgets {
		out = append(out, b)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Category < out[j].Category })
	return out
}
func (s *Store) LoadBudgets(r io.Reader) error {
	var batch []Budget
	dec := json.NewDecoder(r)
	if err := dec.Decode(&batch); err != nil {
		return fmt.Errorf("decode budgets: %w", err)
	}
	if batch == nil || dec.Decode(new(any)) != io.EOF {
		return errors.New("expected one budget array")
	}
	for i, b := range batch {
		if err := b.Validate(); err != nil {
			return fmt.Errorf("budget %d: %w", i, err)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, b := range batch {
		s.budgets[b.Category] = b
	}
	return nil
}
