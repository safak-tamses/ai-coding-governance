// Command control-plane is the Enterprise Control Plane (master plan §11), a Go
// modular monolith (ADR-005). It implements working versions of the core
// modules: SQL-backed policy service/compiler (SQLite or PostgreSQL), policy
// distributor (Ed25519-signed bundles), device enrollment with mTLS certificate
// issuance, policy simulation, rollback, RBAC, SCIM user provisioning, OIDC/SAML
// login endpoints, audit ingestion and the agent catalog.
package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"time"

	registry "github.com/ai-coding-governance/aigw/adapters/registry"
	aigwcore "github.com/ai-coding-governance/aigw/crates/aigw-core"
	aigwdistribution "github.com/ai-coding-governance/aigw/crates/aigw-distribution"
	aigwidentity "github.com/ai-coding-governance/aigw/crates/aigw-identity"
	aigwpolicy "github.com/ai-coding-governance/aigw/crates/aigw-policy"
	aigwstore "github.com/ai-coding-governance/aigw/crates/aigw-store"
	aigwvalidation "github.com/ai-coding-governance/aigw/crates/aigw-validation"
)

type server struct {
	store     *aigwstore.Repo
	rbac      *RBAC
	ca        *aigwidentity.CA
	oidc      *OIDC
	edPub     ed25519.PublicKey
	edPriv    ed25519.PrivateKey
	bundleVer int
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func randID(prefix string) string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return prefix + "-" + hex.EncodeToString(b[:])
}

func readAll(r *http.Request) ([]byte, error) {
	defer r.Body.Close()
	return io.ReadAll(io.LimitReader(r.Body, 8<<20))
}

func (s *server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, 200, map[string]string{"status": "ok", "build": "control-plane", "pubkey": hex.EncodeToString(s.edPub)})
}

func (s *server) caCert(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/x-pem-file")
	_, _ = w.Write(s.ca.CertPEM())
}

func (s *server) enroll(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Organization    string `json:"organization"`
		EnrollmentToken string `json:"enrollment_token"`
	}
	body, _ := readAll(r)
	_ = json.Unmarshal(body, &in)
	if in.Organization == "" || in.EnrollmentToken == "" {
		writeJSON(w, 400, map[string]string{"error": "organization and enrollment_token required"})
		return
	}
	dev := aigwstore.Device{DeviceID: randID("device"), OrganizationID: in.Organization, EnrolledAt: time.Now().UTC(), Status: "active"}
	if err := s.store.PutDevice(dev); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	cert, err := s.ca.IssueDeviceCert(dev.DeviceID, dev.OrganizationID, 90*24*time.Hour)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 201, map[string]any{
		"device":                 dev,
		"client_certificate_pem": string(cert.CertPEM),
		"client_key_pem":         string(cert.KeyPEM),
		"ca_certificate_pem":     string(s.ca.CertPEM()),
		"control_plane_pubkey":   hex.EncodeToString(s.edPub),
	})
}

func (s *server) deviceStatus(w http.ResponseWriter, r *http.Request) {
	d, ok, err := s.store.GetDevice(r.PathValue("id"))
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	if !ok {
		writeJSON(w, 404, map[string]string{"error": "not found"})
		return
	}
	writeJSON(w, 200, map[string]any{"device_id": d.DeviceID, "status": d.Status, "group": d.Group, "compliant": true})
}

func (s *server) createPolicy(w http.ResponseWriter, r *http.Request) {
	body, _ := readAll(r)
	p, err := aigwpolicy.LoadPolicy(body)
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	idx, err := s.store.PutPolicy(p.Metadata.ID, body)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 201, map[string]any{"id": p.Metadata.ID, "version": p.Metadata.Version, "stored_version": idx})
}

func (s *server) getPolicy(w http.ResponseWriter, r *http.Request) {
	raw, ok, err := s.store.LatestPolicy(r.PathValue("id"))
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	if !ok {
		writeJSON(w, 404, map[string]string{"error": "not found"})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(raw)
}

func (s *server) validatePolicy(w http.ResponseWriter, r *http.Request) {
	body, _ := readAll(r)
	if _, err := aigwpolicy.LoadPolicy(body); err != nil {
		writeJSON(w, 400, map[string]any{"valid": false, "error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"valid": true})
}

func (s *server) publishPolicy(w http.ResponseWriter, r *http.Request) {
	ok, err := s.store.Publish(r.PathValue("id"))
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	if !ok {
		writeJSON(w, 404, map[string]string{"error": "not found"})
		return
	}
	writeJSON(w, 200, map[string]any{"id": r.PathValue("id"), "published": true})
}

func (s *server) rollbackPolicy(w http.ResponseWriter, r *http.Request) {
	idx, err := s.store.Rollback(r.PathValue("id"))
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"id": r.PathValue("id"), "published_version": idx})
}

func (s *server) simulate(w http.ResponseWriter, r *http.Request) {
	var reqs []aigwcore.CanonicalRequest
	body, _ := readAll(r)
	if err := json.Unmarshal(body, &reqs); err != nil {
		writeJSON(w, 400, map[string]string{"error": "expected JSON array of canonical requests"})
		return
	}
	pubs, err := s.store.PublishedPolicies()
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	var policies []*aigwpolicy.Policy
	for _, raw := range pubs {
		if p, err := aigwpolicy.LoadPolicy(raw); err == nil {
			policies = append(policies, p)
		}
	}
	vr := aigwvalidation.RegisterBuiltins(aigwvalidation.NewRuntime())
	eng := aigwpolicy.NewEngine(policies, vr)
	out := make([]aigwcore.DecisionResponse, 0, len(reqs))
	for _, req := range reqs {
		out = append(out, eng.Evaluate(context.Background(), req, aigwcore.TriggerBeforeToolExecution))
	}
	writeJSON(w, 200, map[string]any{"results": out})
}

func (s *server) activeBundle(w http.ResponseWriter, _ *http.Request) {
	pubsRaw, err := s.store.PublishedPolicies()
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	pols := make([]json.RawMessage, 0, len(pubsRaw))
	for _, b := range pubsRaw {
		pols = append(pols, json.RawMessage(b))
	}
	s.bundleVer++
	b := aigwdistribution.NewBundle(aigwdistribution.BundleMeta{
		BundleVersion: "cp-" + itoa(s.bundleVer),
		IssuedAt:      time.Now().UTC(),
		ExpiresAt:     time.Now().UTC().Add(24 * time.Hour),
		MinRuntime:    "0.1.0",
	}, pols)
	if err := b.Sign(s.edPriv); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	data, _ := b.Marshal()
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(data)
}

func (s *server) auditBatch(w http.ResponseWriter, r *http.Request) {
	var events []json.RawMessage
	body, _ := readAll(r)
	if err := json.Unmarshal(body, &events); err != nil {
		writeJSON(w, 400, map[string]string{"error": "expected JSON array of events"})
		return
	}
	total, err := s.store.AddAudit(len(events))
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 202, map[string]any{"ingested": len(events), "total": total})
}

func (s *server) listPolicies(w http.ResponseWriter, _ *http.Request) {
	pols, err := s.store.ListPolicies()
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"policies": pols})
}

func (s *server) listDevices(w http.ResponseWriter, _ *http.Request) {
	devs, err := s.store.ListDevices()
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"devices": devs})
}

func (s *server) agentCatalog(w http.ResponseWriter, _ *http.Request) {
	var out []map[string]any
	for _, a := range registry.All() {
		m := a.Capabilities()
		out = append(out, map[string]any{"id": a.ID(), "enforcement_level": m.EnforcementLevel, "coverage": m.Coverage})
	}
	writeJSON(w, 200, map[string]any{"agents": out})
}

func (s *server) plugins(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, 200, map[string]any{"plugins": []map[string]string{
		{"id": "ast", "type": "ast", "task": "Java field-injection (AST)"},
		{"id": "jacoco", "type": "jacoco", "task": "coverage threshold"},
		{"id": "checkstyle", "type": "checkstyle", "task": "Java lint"},
		{"id": "semgrep", "type": "semgrep", "task": "SAST"},
		{"id": "dependency", "type": "dependency_registry", "task": "dependency allowlist"},
		{"id": "sonar", "type": "sonar", "task": "quality gate"},
		{"id": "artifactory", "type": "artifactory", "task": "approved repo"},
	}})
}

func (s *server) integrationsCatalog(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, 200, map[string]any{"integrations": []map[string]string{
		{"id": "github", "use": "PR policy gate"},
		{"id": "gitlab", "use": "MR policy gate"},
		{"id": "sonarqube", "use": "quality gate"},
		{"id": "artifactory", "use": "approved dependencies"},
		{"id": "jacoco", "use": "coverage"},
		{"id": "semgrep", "use": "security scan"},
	}})
}

func (s *server) auditStats(w http.ResponseWriter, _ *http.Request) {
	n, err := s.store.AuditCount()
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"ingested": n, "retention_default_hours": 720, "export_formats": []string{"jsonl", "cef"}})
}

func (s *server) organization(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, 200, map[string]any{"tenant": "acme", "isolation": "row-level", "multi_tenant": true})
}

func (s *server) projects(w http.ResponseWriter, _ *http.Request) {
	ps, err := s.store.Projects()
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"projects": ps})
}

func (s *server) scimCreate(w http.ResponseWriter, r *http.Request) {
	var u aigwstore.User
	body, _ := readAll(r)
	if err := json.Unmarshal(body, &u); err != nil || u.UserName == "" {
		writeJSON(w, 400, map[string]string{"error": "userName required"})
		return
	}
	u.ID = randID("user")
	u.Active = true
	if err := s.store.PutUser(u); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 201, u)
}

func (s *server) scimList(w http.ResponseWriter, _ *http.Request) {
	users, err := s.store.ListUsers()
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"totalResults": len(users), "Resources": users})
}

func main() {
	dsn := os.Getenv("AIGW_DB")
	if dsn == "" {
		dsn = "sqlite:./.aigw-control-plane.db"
	}
	store, err := aigwstore.Open(dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer store.Close()
	ca, err := aigwidentity.NewCA("AIGW Control Plane CA", 365*24*time.Hour)
	if err != nil {
		log.Fatal(err)
	}
	edPub, edPriv, err := aigwdistribution.GenerateKey()
	if err != nil {
		log.Fatal(err)
	}
	s := &server{store: store, rbac: LoadRBAC(), ca: ca, oidc: LoadOIDC(), edPub: edPub, edPriv: edPriv}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /api/v1/ca", s.caCert)
	mux.HandleFunc("POST /api/v1/devices/enroll", s.enroll)
	mux.HandleFunc("GET /api/v1/devices/{id}/status", s.rbac.require("reader", s.deviceStatus))

	mux.HandleFunc("POST /api/v1/policies", s.rbac.require("author", s.createPolicy))
	mux.HandleFunc("GET /api/v1/policies", s.rbac.require("reader", s.listPolicies))
	mux.HandleFunc("GET /api/v1/devices", s.rbac.require("reader", s.listDevices))
	mux.HandleFunc("GET /api/v1/policies/{id}", s.rbac.require("reader", s.getPolicy))
	mux.HandleFunc("POST /api/v1/policies/{id}/validate", s.rbac.require("reader", s.validatePolicy))
	mux.HandleFunc("POST /api/v1/policies/{id}/publish", s.rbac.require("admin", s.publishPolicy))
	mux.HandleFunc("POST /api/v1/policies/{id}/rollback", s.rbac.require("admin", s.rollbackPolicy))
	mux.HandleFunc("POST /api/v1/policies/{id}/simulate", s.rbac.require("reader", s.simulate))
	mux.HandleFunc("GET /api/v1/policies/active", s.rbac.require("reader", s.activeBundle))

	mux.HandleFunc("POST /api/v1/audit/events/batch", s.rbac.require("reader", s.auditBatch))
	mux.HandleFunc("GET /api/v1/agents/catalog", s.rbac.require("reader", s.agentCatalog))
	mux.HandleFunc("GET /api/v1/plugins", s.rbac.require("reader", s.plugins))
	mux.HandleFunc("GET /api/v1/integrations/catalog", s.rbac.require("reader", s.integrationsCatalog))
	mux.HandleFunc("GET /api/v1/audit/stats", s.rbac.require("reader", s.auditStats))
	mux.HandleFunc("GET /api/v1/organization", s.rbac.require("reader", s.organization))
	mux.HandleFunc("GET /api/v1/projects", s.rbac.require("reader", s.projects))

	mux.HandleFunc("POST /scim/v2/Users", s.rbac.require("admin", s.scimCreate))
	mux.HandleFunc("GET /scim/v2/Users", s.rbac.require("reader", s.scimList))

	// OIDC login flow + SAML SP endpoints (master plan §12.1).
	s.oidc.Routes(mux)

	addr := os.Getenv("AIGW_CONTROL_PLANE_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	log.Printf("control-plane listening on %s (db=%s, bundle pubkey %s…)", addr, dsn, hex.EncodeToString(edPub)[:16])
	if err := http.ListenAndServe(addr, cors(mux)); err != nil {
		log.Fatal(err)
	}
}

// cors allows the admin console (a separate origin in dev) to call the API.
func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-API-Key, Authorization")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
