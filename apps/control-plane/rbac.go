package main

import (
	"net/http"
	"os"
	"strings"
)

// RBAC (master plan §12.1). API keys map to roles; write endpoints require an
// authorized role. Keys are read from AIGW_API_KEYS ("key:role,key:role"); a
// default dev key is used when unset. This is a pragmatic stand-in for full
// OIDC/SCIM-driven RBAC, which the JWT verifier (aigw-identity) plugs into.
type RBAC struct {
	keys map[string]string // key -> role
}

func LoadRBAC() *RBAC {
	r := &RBAC{keys: map[string]string{}}
	env := os.Getenv("AIGW_API_KEYS")
	if env == "" {
		r.keys["dev-admin-key"] = "admin"
		r.keys["dev-read-key"] = "reader"
		return r
	}
	for _, pair := range strings.Split(env, ",") {
		kv := strings.SplitN(strings.TrimSpace(pair), ":", 2)
		if len(kv) == 2 {
			r.keys[kv[0]] = kv[1]
		}
	}
	return r
}

func roleRank(role string) int {
	switch role {
	case "admin":
		return 3
	case "author":
		return 2
	case "reader":
		return 1
	default:
		return 0
	}
}

func bearer(req *http.Request) string {
	if v := req.Header.Get("X-API-Key"); v != "" {
		return v
	}
	h := req.Header.Get("Authorization")
	if strings.HasPrefix(h, "Bearer ") {
		return strings.TrimPrefix(h, "Bearer ")
	}
	return ""
}

// require wraps a handler, demanding at least minRole.
func (r *RBAC) require(minRole string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		role, ok := r.keys[bearer(req)]
		if !ok || roleRank(role) < roleRank(minRole) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":"forbidden: requires role ` + minRole + `"}`))
			return
		}
		next(w, req)
	}
}
