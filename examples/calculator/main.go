package main

import (
	"context"
	"log"
	"net/http"

	"waypay_dedicated/sdk"
)

func main() {
	if err := sdk.ServeExtension(context.Background(), http.NotFoundHandler()); err != nil {
		log.Fatal(err)
	}
}
