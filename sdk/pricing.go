package sdk

// Pricing is the wire format of sales.v1.Pricing. Monetary values are kopecks.
// An explicit zero down payment is distinct from a missing initial field.
type Pricing struct {
	Client  string      `json:"client_id"`
	Extra   ExtraFields `json:"extra,omitempty"`
	Signed  string      `json:"signed"`
	Items   []PriceItem `json:"items"`
	Months  int         `json:"months"`
	First   string      `json:"first"`
	Initial *int64      `json:"initial"`
}

type PriceItem struct {
	Name     string `json:"name"`
	Quantity int64  `json:"quantity"`
	Buy      int64  `json:"buy"`
	Sell     int64  `json:"sell"`
}
