package main

import (
	"fmt"
	"github.com/artparve/go-finance/ledger"
	"strings"
)

func main() {
	fmt.Println("Ledger started")
	s := ledger.New()
	for _, v := range []ledger.Validatable{ledger.Transaction{}, ledger.Budget{}} {
		fmt.Println("Validation:", ledger.CheckValid(v))
	}
	if err := s.LoadBudgets(strings.NewReader(`[{"category":"food","limit":1000},{"category":"travel","limit":5000}]`)); err != nil {
		panic(err)
	}
	for _, amount := range []int64{450, 550, 1} {
		tx := ledger.Transaction{Amount: amount, Category: "food", Date: "2026-12-12"}
		if _, err := s.AddTransaction(tx); err != nil {
			fmt.Println(err)
		}
	}
	fmt.Println(s.ListTransactions())
}
