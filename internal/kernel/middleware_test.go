package kernel

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"waypay_dedicated/internal/auth"
	"waypay_dedicated/internal/migrator"
	"waypay_dedicated/internal/rbac"
	"waypay_dedicated/sdk"
)

func TestInstanceAdminAuthorization(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	otherKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	publicKey := pem.EncodeToMemory(&pem.Block{
		Type: "RSA PUBLIC KEY", Bytes: x509.MarshalPKCS1PublicKey(&key.PublicKey),
	})
	verifier, err := auth.NewVerifier(publicKey, "issuer", "instance")
	if err != nil {
		t.Fatal(err)
	}
	k := New(rbac.NewEngine(), migrator.New(nil), nil, t.Logf, verifier)
	module := testModule{
		manifest: sdk.Manifest{Name: "test"},
		register: func(c *sdk.Context) error {
			return c.RegisterRoute(sdk.Route{
				Method: http.MethodPost, Path: "/admin", RequiredPerm: rbac.ManageExtensions,
				Handler: func(w http.ResponseWriter, r *http.Request) {
					user, ok := r.Context().Value(userKey).(rbac.User)
					if !ok || user.ID != "user-1" {
						t.Errorf("request identity = %#v", user)
					}
					w.WriteHeader(http.StatusNoContent)
				},
			})
		},
	}
	if err := k.LoadAll([]sdk.Module{module}); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name     string
		want     int
		adjust   func(jwt.MapClaims)
		key      *rsa.PrivateKey
		noHeader bool
	}{
		{name: "missing token", want: http.StatusUnauthorized, noHeader: true},
		{name: "instance admin", want: http.StatusNoContent},
		{name: "wrong signing key", want: http.StatusUnauthorized, key: otherKey},
		{name: "wrong audience", want: http.StatusUnauthorized, adjust: func(c jwt.MapClaims) { c["aud"] = "other" }},
		{name: "wrong issuer", want: http.StatusUnauthorized, adjust: func(c jwt.MapClaims) { c["iss"] = "other" }},
		{name: "expired", want: http.StatusUnauthorized, adjust: func(c jwt.MapClaims) { c["exp"] = time.Now().Add(-time.Hour).Unix() }},
		{name: "missing expiration", want: http.StatusUnauthorized, adjust: func(c jwt.MapClaims) { delete(c, "exp") }},
		{name: "missing subject", want: http.StatusUnauthorized, adjust: func(c jwt.MapClaims) { delete(c, "sub") }},
		{name: "module admin", want: http.StatusForbidden, adjust: func(c jwt.MapClaims) { c["roles"] = []string{"persons_admin"} }},
		{name: "direct permission", want: http.StatusForbidden, adjust: func(c jwt.MapClaims) {
			delete(c, "roles")
			c["permissions"] = []string{rbac.ManageExtensions}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/admin", nil)
			if !tc.noHeader {
				claims := jwt.MapClaims{
					"iss": "issuer", "aud": "instance", "sub": "user-1",
					"exp": time.Now().Add(time.Hour).Unix(), "roles": []string{rbac.InstanceAdmin},
				}
				if tc.adjust != nil {
					tc.adjust(claims)
				}
				signingKey := key
				if tc.key != nil {
					signingKey = tc.key
				}
				token, err := jwt.NewWithClaims(jwt.SigningMethodRS256, claims).SignedString(signingKey)
				if err != nil {
					t.Fatal(err)
				}
				request.Header.Set("Authorization", "Bearer "+token)
			}
			response := httptest.NewRecorder()
			k.BuildMux().ServeHTTP(response, request)
			if response.Code != tc.want {
				t.Fatalf("status = %d, want %d", response.Code, tc.want)
			}
			if tc.want == http.StatusUnauthorized && response.Header().Get("WWW-Authenticate") != "Bearer" {
				t.Fatal("missing Bearer challenge")
			}
		})
	}
}
