package sdk

import "encoding/json"

// RPCRequest is delivered to POST /rpc. Only Body and RequestKey come from the browser.
type RPCRequest struct {
	Method     string          `json:"method"`
	Actor      string          `json:"actor"`
	RequestKey string          `json:"request_key,omitempty"`
	Body       json.RawMessage `json:"body"`
}
