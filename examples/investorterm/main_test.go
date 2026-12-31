package main

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDeadline(t *testing.T) {
	for _, c := range []struct {
		name, record string
		status       int
	}{
		{"unset", "null", 204},
		{"removed", `{"investor_id":"x"}`, 204},
		{"exact", `{"investor_id":"x","until":"2027-03-31"}`, 204},
		{"before", `{"investor_id":"x","until":"2027-04-01"}`, 204},
		{"exceeds", `{"investor_id":"x","until":"2027-03-30"}`, 200},
		{"wrong investor", `{"investor_id":"y","until":"2027-03-30"}`, 400},
	} {
		t.Run(c.name, func(t *testing.T) {
			req := httptest.NewRequest("POST", "/hooks", strings.NewReader(fmt.Sprintf(`{"input":{"investor_id":"x","lines":[{"due":"2027-03-31"},{"due":"2027-02-28"}]},"investor_records":{"agreements":%s},"errors":["previous"]}`, c.record)))
			req.Header.Set("X-WayPay-Hook", "sales.v1.BeforeCheckContract")
			w := httptest.NewRecorder()
			deadline(w, req)
			if w.Code != c.status {
				t.Fatalf("status %d", w.Code)
			}
			if c.status == 200 {
				for _, s := range []string{"previous", "31.03.2027", "30.03.2027"} {
					if !strings.Contains(w.Body.String(), s) {
						t.Fatal(w.Body.String())
					}
				}
			}
		})
	}
}
