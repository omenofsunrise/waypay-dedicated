package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"regexp"
	"strings"
	"waypay_dedicated/sdk"
)

var valid = regexp.MustCompile(`^[A-Z0-9-]{1,40}$`)

func normalize(code string) string { return strings.ToUpper(strings.TrimSpace(code)) }

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /http/normalize", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Code string `json:"code"`
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil {
			w.WriteHeader(400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"code": normalize(body.Code), "actor": r.Header.Get("X-WayPay-Actor")})
	})
	mux.HandleFunc("POST /rpc", func(w http.ResponseWriter, r *http.Request) {
		var req sdk.RPCRequest
		var data struct {
			Code string `json:"code"`
		}
		if json.NewDecoder(r.Body).Decode(&req) != nil || req.Method != "normalize" || json.Unmarshal(req.Body, &data) != nil {
			w.WriteHeader(400)
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"code": normalize(data.Code)})
	})
	mux.HandleFunc("POST /hooks", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-WayPay-Hook") == "sales.v1.BeforePricing" {
			var price sdk.Pricing
			if json.NewDecoder(r.Body).Decode(&price) != nil {
				w.WriteHeader(400)
				return
			}
			if normalize(price.Extra["wp:reference:code"]) != "DEMO-10" {
				w.WriteHeader(204)
				return
			}
			for i, item := range price.Items {
				price.Items[i].Sell = item.Sell - item.Sell/10
			}
			json.NewEncoder(w).Encode(price)
			return
		}
		var body map[string]json.RawMessage
		var input struct {
			Extra sdk.ExtraFields `json:"extra"`
		}
		if r.Header.Get("X-WayPay-Hook") != "sales.v1.BeforeCheckContract" || json.NewDecoder(r.Body).Decode(&body) != nil || json.Unmarshal(body["input"], &input) != nil {
			w.WriteHeader(400)
			return
		}
		code := normalize(input.Extra["wp:reference:code"])
		if code != "" && !valid.MatchString(code) {
			var issues []string
			if json.Unmarshal(body["errors"], &issues) != nil {
				w.WriteHeader(400)
				return
			}
			body["errors"], _ = json.Marshal(append(issues, "Во внешнем номере допустимы только латинские буквы, цифры и дефис."))
			json.NewEncoder(w).Encode(body)
			return
		}
		w.WriteHeader(204)
	})
	if err := sdk.ServeExtension(context.Background(), mux); err != nil {
		log.Fatal(err)
	}
}
