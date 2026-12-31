package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"

	"waypay_dedicated/sdk"
)

type check struct {
	Input struct {
		Investor string `json:"investor_id"`
		Lines    []struct {
			Due string `json:"due"`
		} `json:"lines"`
	} `json:"input"`
	Records map[string]*struct {
		Investor string `json:"investor_id"`
		Until    string `json:"until"`
	} `json:"investor_records"`
	Errors []string `json:"errors"`
}

func deadline(w http.ResponseWriter, r *http.Request) {
	var c check
	if r.Header.Get("X-WayPay-Hook") != "sales.v1.BeforeCheckContract" || json.NewDecoder(r.Body).Decode(&c) != nil {
		w.WriteHeader(400)
		return
	}
	agreement, loaded := c.Records["agreements"]
	if !loaded || c.Errors == nil || (agreement != nil && agreement.Investor != c.Input.Investor) {
		w.WriteHeader(400)
		return
	}
	if agreement == nil || agreement.Until == "" {
		w.WriteHeader(204)
		return
	}
	until, err := time.Parse(time.DateOnly, agreement.Until)
	if err != nil || len(c.Input.Lines) == 0 {
		w.WriteHeader(400)
		return
	}
	var last time.Time
	for _, line := range c.Input.Lines {
		due, err := time.Parse(time.DateOnly, line.Due)
		if err != nil {
			w.WriteHeader(400)
			return
		}
		if due.After(last) {
			last = due
		}
	}
	if !last.After(until) {
		w.WriteHeader(204)
		return
	}
	const layout = "02.01.2006"
	c.Errors = append(c.Errors, fmt.Sprintf("Последний платёж по графику — %s. Договор с инвестором действует до %s включительно. Сократите срок рассрочки или выберите другого инвестора.", last.Format(layout), until.Format(layout)))
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string][]string{"errors": c.Errors})
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /hooks", deadline)
	if err := sdk.ServeExtension(context.Background(), mux); err != nil {
		log.Fatal(err)
	}
}
