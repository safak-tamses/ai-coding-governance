package aigwstore

import (
	"fmt"
	"os"
	"testing"
	"time"

	embeddedpostgres "github.com/fergusstrange/embedded-postgres"
)

// Proves the PostgreSQL (pgx) backend against a REAL PostgreSQL server spun up
// in-process via embedded-postgres. Runs by default; set AIGW_SKIP_PG=1 to skip
// (e.g. in an offline environment where the Postgres binary can't be fetched).
func TestPostgresRepo(t *testing.T) {
	if os.Getenv("AIGW_SKIP_PG") == "1" {
		t.Skip("AIGW_SKIP_PG=1 set; skipping real PostgreSQL backend test")
	}
	port := uint32(54329)
	runtimeDir := t.TempDir()
	pg := embeddedpostgres.NewDatabase(embeddedpostgres.DefaultConfig().
		Username("postgres").Password("postgres").Database("postgres").
		Port(port).RuntimePath(runtimeDir).StartTimeout(90 * time.Second))
	if err := pg.Start(); err != nil {
		t.Fatalf("start embedded postgres: %v", err)
	}
	defer pg.Stop()

	dsn := fmt.Sprintf("postgres://postgres:postgres@localhost:%d/postgres?sslmode=disable", port)
	r, err := Open(dsn)
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	defer r.Close()

	if !r.pgStyle {
		t.Fatal("expected pgStyle=true ($N placeholders) for postgres DSN")
	}
	if _, err := r.PutPolicy("p1", []byte(`{"v":1}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := r.PutPolicy("p1", []byte(`{"v":2}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Publish("p1"); err != nil {
		t.Fatal(err)
	}
	pubs, err := r.PublishedPolicies()
	if err != nil {
		t.Fatal(err)
	}
	if len(pubs) != 1 || string(pubs[0]) != `{"v":2}` {
		t.Fatalf("postgres published wrong: %+v", pubs)
	}
	idx, _ := r.Rollback("p1")
	if idx != 0 {
		t.Fatalf("rollback expected 0, got %d", idx)
	}
	if err := r.PutDevice(Device{DeviceID: "d1", OrganizationID: "o1", EnrolledAt: time.Now(), Status: "active"}); err != nil {
		t.Fatal(err)
	}
	if d, ok, _ := r.GetDevice("d1"); !ok || d.OrganizationID != "o1" {
		t.Fatalf("device roundtrip failed: %+v", d)
	}
	n, _ := r.AddAudit(4)
	if n != 4 {
		t.Fatalf("audit counter expected 4, got %d", n)
	}
}
