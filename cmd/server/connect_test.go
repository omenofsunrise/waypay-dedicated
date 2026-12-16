package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"database/sql"
	"encoding/pem"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"waypay_dedicated/internal/auth"
	"waypay_dedicated/internal/config"
)

func TestOwnerConnect(t *testing.T) {
	const owner = "00000000-0000-0000-0000-000000000001"
	const instance = "00000000-0000-0000-0000-000000000002"
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	pub := pem.EncodeToMemory(&pem.Block{Type: "RSA PUBLIC KEY", Bytes: x509.MarshalPKCS1PublicKey(&key.PublicKey)})
	verifier, err := auth.NewVerifier(pub, "platform", instance)
	if err != nil {
		t.Fatal(err)
	}
	if err = verifier.UseEmployees(&sql.DB{}, owner); err != nil {
		t.Fatal(err)
	}
	app := application{auth: verifier, cfg: &config.Config{AuthOwnerID: owner, AuthAudience: instance}}
	sign := func(audience string, ttl time.Duration) string {
		token, err := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{"sub": owner, "iss": "platform", "aud": audience, "exp": time.Now().Add(ttl).Unix(), "token_use": "instance", "organization_id": owner, "membership_id": owner}).SignedString(key)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	valid := url.Values{"access_token": {sign(instance, time.Minute)}}.Encode()
	for _, tc := range []struct {
		method, path, body string
		status             int
	}{
		{"GET", "/connect", "", 405},
		{"POST", "/connect?" + valid, "", 400},
		{"POST", "/connect", valid + "&" + valid, 400},
		{"POST", "/connect", "access_token=" + sign("other", time.Minute), 403},
		{"POST", "/connect", "access_token=" + sign(instance, -time.Minute), 403},
		{"POST", "/connect", valid, 200},
	} {
		r := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		app.connect(w, r)
		if w.Code != tc.status || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Content-Security-Policy") == "" {
			t.Fatalf("expected %d, got %d", tc.status, w.Code)
		}
		if tc.status == 200 && (!strings.Contains(w.Body.String(), instance) || !strings.Contains(w.Body.String(), owner)) {
			t.Fatal("missing instance details")
		}
	}
}
