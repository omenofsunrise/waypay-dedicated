package auth

import (
	"crypto/rsa"
	"errors"
	"fmt"
	"strings"

	"github.com/golang-jwt/jwt/v5"

	"waypay_dedicated/internal/rbac"
)

type Verifier struct {
	key    *rsa.PublicKey
	parser *jwt.Parser
}

type claims struct {
	jwt.RegisteredClaims
	Roles       []string `json:"roles"`
	Permissions []string `json:"permissions"`
}

func NewVerifier(publicKeyPEM []byte, issuer, audience string) (*Verifier, error) {
	if strings.TrimSpace(issuer) == "" || strings.TrimSpace(audience) == "" {
		return nil, errors.New("JWT issuer and audience are required")
	}
	key, err := jwt.ParseRSAPublicKeyFromPEM(publicKeyPEM)
	if err != nil {
		return nil, fmt.Errorf("parse JWT RSA public key: %w", err)
	}
	if key.N.BitLen() < 2048 {
		return nil, errors.New("JWT RSA key must be at least 2048 bits")
	}
	return &Verifier{
		key: key,
		parser: jwt.NewParser(
			jwt.WithValidMethods([]string{jwt.SigningMethodRS256.Alg()}),
			jwt.WithIssuer(issuer),
			jwt.WithAudience(audience),
			jwt.WithExpirationRequired(),
		),
	}, nil
}

func (v *Verifier) Verify(raw string) (rbac.User, error) {
	var identity claims
	_, err := v.parser.ParseWithClaims(raw, &identity, func(*jwt.Token) (any, error) {
		return v.key, nil
	})
	if err != nil {
		return rbac.User{}, err
	}
	if strings.TrimSpace(identity.Subject) == "" {
		return rbac.User{}, errors.New("JWT subject is required")
	}
	return rbac.User{
		ID:          identity.Subject,
		Roles:       identity.Roles,
		Permissions: identity.Permissions,
	}, nil
}
