package main

import (
	"fmt"
	"github.com/artparve/go-finance/ledger"
)

func main() {
	fmt.Println("Ledger started")
	s := ledger.New()
	for _, amount := range []int64{450, 550, 1} {
		tx := ledger.Transaction{Amount: amount, Category: "food", Date: "2026-12-12"}
		if _, err := s.AddTransaction(tx); err != nil {
			fmt.Println(err)
		}
	}
	fmt.Println(s.ListTransactions())
}
