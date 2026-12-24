//go:build !demo

package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
)

func main() {
	if err := run(); err != nil && !errors.Is(err, context.Canceled) {
		if len(os.Args) == 3 && os.Args[1] == "--managed-server" {
			fmt.Println("error:", err)
		}
		log.Fatal(err)
	}
}
