package auth

import (
	"context"
	"crypto/rsa"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/golang-jwt/jwt/v5"

	"waypay_dedicated/internal/rbac"
)

type Verifier struct {
	ownerID string
	db      *sql.DB
	key     *rsa.PublicKey
	parser  *jwt.Parser
}

type claims struct {
	jwt.RegisteredClaims
	Use          string   `json:"token_use"`
	Organization string   `json:"organization_id"`
	Membership   string   `json:"membership_id"`
	Roles        []string `json:"roles"`
	Permissions  []string `json:"permissions"`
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

func (v *Verifier) Verify(ctx context.Context, raw string) (rbac.User, error) {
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
	if v.db != nil {
		if identity.Use != "instance" || len(identity.Audience) != 1 || !validID(identity.Organization) || !validID(identity.Membership) || !validID(identity.Subject) {
			return rbac.User{}, errors.New("expected an instance token")
		}
		return v.localUser(ctx, identity)
	}
	if identity.Use != "" || identity.Membership != "" {
		return rbac.User{}, errors.New("platform auth is not configured")
	}
	return rbac.User{
		ID:          identity.Subject,
		Roles:       identity.Roles,
		Permissions: identity.Permissions,
	}, nil
}
