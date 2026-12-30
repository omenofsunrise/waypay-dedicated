package sales

import "testing"

func TestPricing(t *testing.T) {
	original := sale{Client: "00000000-0000-4000-8000-000000000003", Items: []item{{Name: "Phone", Quantity: 2, Buy: 100, Sell: 200}}, terms: terms{Initial: 50, Months: 2, Signed: "2024-01-02", First: "2024-02-01"}}
	if _, err := original.validate(); err != nil {
		t.Fatal(err)
	}
	price := pricing{Items: append([]item(nil), original.Items...), Months: 2, Initial: &original.Initial, First: original.First}
	s := original
	if quote, err := applyPricing(&s, price); err != nil || quote != "" {
		t.Fatal(quote, err)
	}
	price.Items[0].Sell = 170
	quote, err := applyPricing(&s, price)
	if err != nil || quote == "" || s.Total != 340 || original.Total != 400 || original.Items[0].Sell != 200 {
		t.Fatal(quote, err, s)
	}
	repeat := original
	if again, err := applyPricing(&repeat, price); err != nil || again != quote {
		t.Fatal("unstable quote")
	}
	price.Items[0].Sell = 171
	changed := original
	if next, err := applyPricing(&changed, price); err != nil || next == quote {
		t.Fatal("stale quote")
	}
	for _, bad := range []item{{Name: "Phone", Quantity: 2, Buy: 100, Sell: -1}, {Name: "Phone", Quantity: 2, Buy: 100, Sell: maxAmount}, {Name: "Phone", Quantity: 2, Buy: 50, Sell: 200}, {Name: "Phone", Quantity: 3, Buy: 100, Sell: 200}, {Name: "Other", Quantity: 2, Buy: 100, Sell: 200}} {
		price.Items[0] = bad
		if _, err = applyPricing(&s, price); err == nil || s.Total != 340 {
			t.Fatal(bad)
		}
	}
}
