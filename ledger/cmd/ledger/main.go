package main

import (
	"bufio"
	"fmt"
	"github.com/artparve/go-finance/ledger"
	"log"
	"os"
)

func main() {
	fmt.Println("Ledger started")
	s := ledger.New()
	for _, v := range []ledger.Validatable{ledger.Transaction{}, ledger.Budget{}} {
		fmt.Println("Validation:", ledger.CheckValid(v))
	}
	f, err := os.Open("budgets.json")
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	if err := s.LoadBudgets(bufio.NewReader(f)); err != nil {
		panic(err)
	}
	for _, amount := range []ledger.Money{45000, 55000, 100} {
		tx := ledger.Transaction{Amount: amount, Category: "food", Date: "2026-12-12"}
		if _, err := s.AddTransaction(tx); err != nil {
			fmt.Println(err)
		}
	}
	fmt.Println(s.ListTransactions())
}
