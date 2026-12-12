package main

import (
	"fmt"
	"os"
	"runtime"
)

func main() {
	user := os.Getenv("USERNAME")
	if user == "" {
		user = os.Getenv("USER")
	}
	fmt.Printf("User: %s\nArgs: %q\nGo: %s\n", user, os.Args[1:], runtime.Version())
}
