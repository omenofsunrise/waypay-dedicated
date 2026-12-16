package kernel

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"waypay_dedicated/internal/auth"
	"waypay_dedicated/internal/rbac"
)

const userKey = rbac.UserKey

func (k *Kernel) withAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		headers := r.Header.Values("Authorization")
		if len(headers) != 1 || k.auth == nil {
			unauthorized(w)
			return
		}
		fields := strings.Fields(headers[0])
		if len(fields) != 2 || !strings.EqualFold(fields[0], "Bearer") {
			unauthorized(w)
			return
		}
		u, err := k.auth.Verify(r.Context(), fields[1])
		if errors.Is(err, auth.ErrDenied) {
			http.Error(w, "forbidden", 403)
			return
		}
		if errors.Is(err, auth.ErrUnavailable) {
			http.Error(w, "unavailable", 503)
			return
		}
		if err != nil {
			unauthorized(w)
			return
		}
		ctx := context.WithValue(r.Context(), userKey, u)
		next(w, r.WithContext(ctx))
	}
}

func unauthorized(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", "Bearer")
	http.Error(w, "unauthorized", http.StatusUnauthorized)
}

func (k *Kernel) requirePerm(perm string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, _ := r.Context().Value(userKey).(rbac.User)
		if !k.rbac.Can(u, perm) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next(w, r)
	}
}
