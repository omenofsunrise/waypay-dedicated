package sales

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"

	"waypay_dedicated/internal/modules/checks"
	"waypay_dedicated/sdk"
)

type pricing = sdk.Pricing

func (s *sale) conditions() pricing {
	return pricing{Client: s.Client, Extra: s.Extra, Signed: s.Signed, Items: s.Items, Months: s.Months, First: s.First, Initial: &s.Initial}
}

func (m *module) price(ctx context.Context, s *sale) (string, error) {
	if m.host.HasHooks == nil || !m.host.HasHooks("sales.v1.Pricing") {
		return "", nil
	}
	original := s.conditions()
	adjusted, err := checks.Transform(ctx, m.host, "sales.v1.Pricing", "", original)
	if err != nil {
		return "", errors.New("Расширение не смогло рассчитать условия")
	}
	return applyPricing(s, adjusted)
}

func applyPricing(s *sale, p pricing) (string, error) {
	invalid := errors.New("Расширение вернуло некорректные условия")
	if len(p.Items) != len(s.Items) || p.Initial == nil {
		return "", invalid
	}
	next := *s
	next.Items = append([]item(nil), s.Items...)
	for i, v := range p.Items {
		original := s.Items[i]
		if original.Name != v.Name || original.Buy != v.Buy || original.Quantity != v.Quantity {
			return "", invalid
		}
		next.Items[i].Sell = v.Sell
	}
	next.Initial, next.First, next.Months = *p.Initial, p.First, p.Months
	if _, err := next.validate(); err != nil {
		return "", err
	}
	unchanged := next.terms == s.terms
	for i, v := range next.Items {
		unchanged = unchanged && v == s.Items[i]
	}
	if unchanged {
		return "", nil
	}
	*s = next
	data, _ := json.Marshal(struct {
		Terms terms
		Items []item
	}{next.terms, next.Items})
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:]), nil
}
