package ledger

import "sync"

type Transaction struct {
	ID                          int
	Amount                      int64
	Category, Description, Date string
}

type Store struct {
	mu           sync.RWMutex
	transactions []Transaction
}

func New() *Store { return &Store{} }
func (s *Store) AddTransaction(tx Transaction) (Transaction, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx.ID = len(s.transactions) + 1
	s.transactions = append(s.transactions, tx)
	return tx, nil
}
func (s *Store) ListTransactions() []Transaction {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]Transaction{}, s.transactions...)
}
