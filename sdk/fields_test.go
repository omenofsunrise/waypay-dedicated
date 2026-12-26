package sdk

import (
	"strings"
	"testing"
)

func TestExtraFields(t *testing.T) {
	for _, f := range []ExtraFields{{"wp:my.demo:ref": "ok"}, nil} {
		if _, err := f.JSON(); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []ExtraFields{{"first_name": "bad"}, {"wp:demo:ref": "\x00"}, {"wp:demo:ref": strings.Repeat("x", 65536)}} {
		if _, err := f.JSON(); err == nil {
			t.Fatal("invalid field accepted")
		}
	}
}
