package checks

import (
	"net/http/httptest"
	"testing"
)

func TestDecision(t *testing.T) {
	for body, allowed := range map[string]bool{`{"errors":[]}`: true, `{"errors":["invalid"]}`: false, `{}`: false, `{"errors":null}`: false, `{"errors":42}`: false} {
		w := httptest.NewRecorder()
		if validate(w, []byte(body)) != allowed || (!allowed && w.Code != 422) {
			t.Errorf("unexpected decision %s", body)
		}
	}
}
