package extensions

import (
	"strings"
	"testing"
)

func TestPolicyValidatesExactPackageSet(t *testing.T) {
	platform := Platform{OS: "linux", Arch: "amd64"}
	policy := Policy{KernelAPI: "1.0.0", Platform: platform, Builtins: map[string]string{"persons": "1.0.0"}}
	for _, tc := range []struct {
		name      string
		configure func(*Manifest, *Manifest)
		want      string
	}{
		{name: "matching dependencies"},
		{name: "missing dependency", configure: func(a, b *Manifest) {
			a.Requires["unknown"] = "*"
		}, want: "requires unknown"},
		{name: "wrong dependency version", configure: func(a, b *Manifest) {
			b.Version = "3.0.0"
		}, want: "requires audit"},
		{name: "conflict declared by second module", configure: func(a, b *Manifest) {
			b.Conflicts = map[string]string{"notes": "*"}
		}, want: "audit conflicts with notes"},
		{name: "dependency cycle", configure: func(a, b *Manifest) {
			b.Requires["notes"] = "*"
		}, want: "dependency cycle"},
		{name: "wrong kernel API", configure: func(a, b *Manifest) {
			b.KernelAPI = ">=2.0.0"
		}, want: "requires kernel API"},
		{name: "wrong platform", configure: func(a, b *Manifest) {
			b.Platform.OS = "darwin"
		}, want: "targets darwin"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := Manifest{ID: "notes", Version: "1.0.0", Platform: platform, KernelAPI: ">=1.0.0 <2.0.0",
				Requires: map[string]string{"audit": ">=1.0.0 <2.0.0"}}
			b := Manifest{ID: "audit", Version: "1.0.1", Platform: platform, KernelAPI: "*",
				Requires: map[string]string{"persons": "1.0.0"}}
			if tc.configure != nil {
				tc.configure(&a, &b)
			}
			err := policy.validateAndOrder([]Package{{Manifest: a}, {Manifest: b}})
			if tc.want == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("validateAndOrder() = %v, want %q", err, tc.want)
			}
		})
	}
}
