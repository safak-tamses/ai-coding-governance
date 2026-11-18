package aigwstore

import (
	"path/filepath"
	"testing"
	"time"
)

func TestSQLiteRepo(t *testing.T) {
	db := filepath.Join(t.TempDir(), "cp.db")
	r, err := Open("sqlite:" + db)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()

	// policy versioning + publish + rollback
	if _, err := r.PutPolicy("p1", []byte(`{"v":1}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := r.PutPolicy("p1", []byte(`{"v":2}`)); err != nil {
		t.Fatal(err)
	}
	raw, ok, _ := r.LatestPolicy("p1")
	if !ok || string(raw) != `{"v":2}` {
		t.Fatalf("latest wrong: %s", raw)
	}
	if _, err := r.Publish("p1"); err != nil {
		t.Fatal(err)
	}
	pubs, _ := r.PublishedPolicies()
	if len(pubs) != 1 || string(pubs[0]) != `{"v":2}` {
		t.Fatalf("published wrong: %+v", pubs)
	}
	idx, _ := r.Rollback("p1")
	if idx != 0 {
		t.Fatalf("rollback expected idx 0, got %d", idx)
	}
	pubs, _ = r.PublishedPolicies()
	if len(pubs) != 1 || string(pubs[0]) != `{"v":1}` {
		t.Fatalf("after rollback expected v1: %+v", pubs)
	}

	// devices
	if err := r.PutDevice(Device{DeviceID: "d1", OrganizationID: "o1", EnrolledAt: time.Now(), Status: "active"}); err != nil {
		t.Fatal(err)
	}
	d, ok, _ := r.GetDevice("d1")
	if !ok || d.OrganizationID != "o1" {
		t.Fatalf("device wrong: %+v", d)
	}

	// users + audit
	_ = r.PutUser(User{ID: "u1", UserName: "alice", Active: true})
	us, _ := r.ListUsers()
	if len(us) != 1 || us[0].UserName != "alice" {
		t.Fatalf("users wrong: %+v", us)
	}
	n, _ := r.AddAudit(3)
	n, _ = r.AddAudit(2)
	if n != 5 {
		t.Fatalf("audit counter expected 5, got %d", n)
	}
}

func TestSQLitePersistsAcrossReopen(t *testing.T) {
	db := filepath.Join(t.TempDir(), "cp.db")
	r, _ := Open("sqlite:" + db)
	_, _ = r.PutPolicy("p", []byte(`{"x":1}`))
	_, _ = r.Publish("p")
	r.Close()

	r2, err := Open("sqlite:" + db)
	if err != nil {
		t.Fatal(err)
	}
	defer r2.Close()
	pubs, _ := r2.PublishedPolicies()
	if len(pubs) != 1 {
		t.Fatalf("state did not persist across reopen: %+v", pubs)
	}
}
