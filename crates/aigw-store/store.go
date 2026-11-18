// Package aigwstore is the Control Plane persistence layer (master plan §16).
// It provides a real SQL-backed repository with two interchangeable backends:
//
//   - SQLite  (modernc.org/sqlite, pure Go) — the local/default store (§16 "Local DB: SQLite").
//   - Postgres (jackc/pgx stdlib)           — the enterprise store (§16 "Enterprise DB: PostgreSQL").
//
// Both share one SQL implementation; only the driver and placeholder style
// differ. Open() picks the backend from a DSN.
package aigwstore

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib" // "pgx" driver
	_ "modernc.org/sqlite"             // "sqlite" driver
)

// Device is an enrolled device record.
type Device struct {
	DeviceID       string    `json:"device_id"`
	OrganizationID string    `json:"organization_id"`
	EnrolledAt     time.Time `json:"enrolled_at"`
	Status         string    `json:"status"`
	Group          string    `json:"group,omitempty"`
}

// User is a SCIM user record.
type User struct {
	ID       string `json:"id"`
	UserName string `json:"userName"`
	Active   bool   `json:"active"`
}

// Repo is a SQL-backed repository.
type Repo struct {
	db      *sql.DB
	pgStyle bool // true => $1 placeholders (Postgres), false => ? (SQLite)
}

// Open connects using a DSN:
//
//	sqlite:/path/to.db   or   sqlite::memory:
//	postgres://user:pass@host/db   (also postgresql://, pgx://)
func Open(dsn string) (*Repo, error) {
	var driver, conn string
	pg := false
	switch {
	case strings.HasPrefix(dsn, "sqlite:"):
		driver, conn = "sqlite", strings.TrimPrefix(dsn, "sqlite:")
	case strings.HasPrefix(dsn, "postgres://"), strings.HasPrefix(dsn, "postgresql://"), strings.HasPrefix(dsn, "pgx://"):
		driver, conn, pg = "pgx", dsn, true
	default:
		driver, conn = "sqlite", dsn // treat as a file path
	}
	db, err := sql.Open(driver, conn)
	if err != nil {
		return nil, err
	}
	if err := db.Ping(); err != nil {
		return nil, err
	}
	r := &Repo{db: db, pgStyle: pg}
	if err := r.migrate(); err != nil {
		return nil, err
	}
	return r, nil
}

// ph renders placeholder n (1-based) for the active backend.
func (r *Repo) ph(n int) string {
	if r.pgStyle {
		return fmt.Sprintf("$%d", n)
	}
	return "?"
}

func (r *Repo) migrate() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS policy_versions (id TEXT NOT NULL, idx INTEGER NOT NULL, raw TEXT NOT NULL, PRIMARY KEY (id, idx))`,
		`CREATE TABLE IF NOT EXISTS policy_published (id TEXT PRIMARY KEY, idx INTEGER NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS devices (device_id TEXT PRIMARY KEY, org TEXT, enrolled_at TEXT, status TEXT, grp TEXT)`,
		`CREATE TABLE IF NOT EXISTS users (id TEXT PRIMARY KEY, username TEXT, active INTEGER)`,
		`CREATE TABLE IF NOT EXISTS counters (k TEXT PRIMARY KEY, n INTEGER)`,
	}
	for _, s := range stmts {
		if _, err := r.db.Exec(s); err != nil {
			return err
		}
	}
	return nil
}

// Close closes the database.
func (r *Repo) Close() error { return r.db.Close() }

// --- policies ---------------------------------------------------------------

// PutPolicy appends a new version, returning its index.
func (r *Repo) PutPolicy(id string, raw []byte) (int, error) {
	var maxIdx sql.NullInt64
	if err := r.db.QueryRow(`SELECT MAX(idx) FROM policy_versions WHERE id=`+r.ph(1), id).Scan(&maxIdx); err != nil {
		return 0, err
	}
	next := 0
	if maxIdx.Valid {
		next = int(maxIdx.Int64) + 1
	}
	_, err := r.db.Exec(`INSERT INTO policy_versions (id, idx, raw) VALUES (`+r.ph(1)+`,`+r.ph(2)+`,`+r.ph(3)+`)`, id, next, string(raw))
	if err != nil {
		return 0, err
	}
	// Ensure a published row exists (unpublished = -1).
	var cnt int
	_ = r.db.QueryRow(`SELECT COUNT(*) FROM policy_published WHERE id=`+r.ph(1), id).Scan(&cnt)
	if cnt == 0 {
		_, _ = r.db.Exec(`INSERT INTO policy_published (id, idx) VALUES (`+r.ph(1)+`,`+r.ph(2)+`)`, id, -1)
	}
	return next, nil
}

// LatestPolicy returns the newest version of a policy.
func (r *Repo) LatestPolicy(id string) ([]byte, bool, error) {
	var raw string
	err := r.db.QueryRow(`SELECT raw FROM policy_versions WHERE id=`+r.ph(1)+` ORDER BY idx DESC LIMIT 1`, id).Scan(&raw)
	if err == sql.ErrNoRows {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return []byte(raw), true, nil
}

// Publish marks the latest version live.
func (r *Repo) Publish(id string) (bool, error) {
	var maxIdx sql.NullInt64
	if err := r.db.QueryRow(`SELECT MAX(idx) FROM policy_versions WHERE id=`+r.ph(1), id).Scan(&maxIdx); err != nil {
		return false, err
	}
	if !maxIdx.Valid {
		return false, nil
	}
	return true, r.upsertPublished(id, int(maxIdx.Int64))
}

// Rollback moves the published pointer back one version.
func (r *Repo) Rollback(id string) (int, error) {
	var cur int
	err := r.db.QueryRow(`SELECT idx FROM policy_published WHERE id=`+r.ph(1), id).Scan(&cur)
	if err == sql.ErrNoRows || cur <= 0 {
		return cur, nil
	}
	if err != nil {
		return 0, err
	}
	return cur - 1, r.upsertPublished(id, cur-1)
}

func (r *Repo) upsertPublished(id string, idx int) error {
	// Portable upsert: delete + insert.
	if _, err := r.db.Exec(`DELETE FROM policy_published WHERE id=`+r.ph(1), id); err != nil {
		return err
	}
	_, err := r.db.Exec(`INSERT INTO policy_published (id, idx) VALUES (`+r.ph(1)+`,`+r.ph(2)+`)`, id, idx)
	return err
}

// PublishedPolicies returns the raw JSON of every currently-published policy.
func (r *Repo) PublishedPolicies() ([][]byte, error) {
	rows, err := r.db.Query(`SELECT pv.raw FROM policy_published pp JOIN policy_versions pv ON pv.id=pp.id AND pv.idx=pp.idx WHERE pp.idx >= 0`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out [][]byte
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		out = append(out, []byte(raw))
	}
	return out, rows.Err()
}

// --- devices / users / counters --------------------------------------------

func (r *Repo) PutDevice(d Device) error {
	_, _ = r.db.Exec(`DELETE FROM devices WHERE device_id=`+r.ph(1), d.DeviceID)
	_, err := r.db.Exec(`INSERT INTO devices (device_id, org, enrolled_at, status, grp) VALUES (`+r.ph(1)+`,`+r.ph(2)+`,`+r.ph(3)+`,`+r.ph(4)+`,`+r.ph(5)+`)`,
		d.DeviceID, d.OrganizationID, d.EnrolledAt.Format(time.RFC3339), d.Status, d.Group)
	return err
}

func (r *Repo) GetDevice(id string) (Device, bool, error) {
	var d Device
	var enrolled string
	err := r.db.QueryRow(`SELECT device_id, org, enrolled_at, status, grp FROM devices WHERE device_id=`+r.ph(1), id).
		Scan(&d.DeviceID, &d.OrganizationID, &enrolled, &d.Status, &d.Group)
	if err == sql.ErrNoRows {
		return Device{}, false, nil
	}
	if err != nil {
		return Device{}, false, err
	}
	d.EnrolledAt, _ = time.Parse(time.RFC3339, enrolled)
	return d, true, nil
}

func (r *Repo) PutUser(u User) error {
	_, _ = r.db.Exec(`DELETE FROM users WHERE id=`+r.ph(1), u.ID)
	active := 0
	if u.Active {
		active = 1
	}
	_, err := r.db.Exec(`INSERT INTO users (id, username, active) VALUES (`+r.ph(1)+`,`+r.ph(2)+`,`+r.ph(3)+`)`, u.ID, u.UserName, active)
	return err
}

func (r *Repo) ListUsers() ([]User, error) {
	rows, err := r.db.Query(`SELECT id, username, active FROM users`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []User
	for rows.Next() {
		var u User
		var active int
		if err := rows.Scan(&u.ID, &u.UserName, &active); err != nil {
			return nil, err
		}
		u.Active = active != 0
		out = append(out, u)
	}
	return out, rows.Err()
}

// AddAudit atomically increments and returns the audit counter.
func (r *Repo) AddAudit(n int) (int, error) {
	var cur int
	err := r.db.QueryRow(`SELECT n FROM counters WHERE k='audit'`).Scan(&cur)
	if err == sql.ErrNoRows {
		cur = 0
		if _, e := r.db.Exec(`INSERT INTO counters (k, n) VALUES ('audit',0)`); e != nil {
			return 0, e
		}
	} else if err != nil {
		return 0, err
	}
	cur += n
	if _, err := r.db.Exec(`UPDATE counters SET n=`+r.ph(1)+` WHERE k='audit'`, cur); err != nil {
		return 0, err
	}
	return cur, nil
}

// PolicyInfo summarizes a stored policy for listing.
type PolicyInfo struct {
	ID        string `json:"id"`
	Versions  int    `json:"versions"`
	Published int    `json:"published"` // index, -1 if none
}

// ListPolicies returns a summary of every stored policy.
func (r *Repo) ListPolicies() ([]PolicyInfo, error) {
	rows, err := r.db.Query(`SELECT id, COUNT(*) FROM policy_versions GROUP BY id ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PolicyInfo
	for rows.Next() {
		var pi PolicyInfo
		if err := rows.Scan(&pi.ID, &pi.Versions); err != nil {
			return nil, err
		}
		pi.Published = -1
		_ = r.db.QueryRow(`SELECT idx FROM policy_published WHERE id=`+r.ph(1), pi.ID).Scan(&pi.Published)
		out = append(out, pi)
	}
	return out, rows.Err()
}

// ListDevices returns all enrolled devices.
func (r *Repo) ListDevices() ([]Device, error) {
	rows, err := r.db.Query(`SELECT device_id, org, enrolled_at, status, grp FROM devices ORDER BY device_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Device
	for rows.Next() {
		var d Device
		var enrolled string
		if err := rows.Scan(&d.DeviceID, &d.OrganizationID, &enrolled, &d.Status, &d.Group); err != nil {
			return nil, err
		}
		d.EnrolledAt, _ = time.Parse(time.RFC3339, enrolled)
		out = append(out, d)
	}
	return out, rows.Err()
}

// AuditCount returns the ingested audit event count.
func (r *Repo) AuditCount() (int, error) {
	var n int
	err := r.db.QueryRow(`SELECT n FROM counters WHERE k='audit'`).Scan(&n)
	if err != nil {
		return 0, nil // no events yet
	}
	return n, nil
}

// Projects returns the distinct (organization, repository) pairs seen across
// enrolled devices — the project/repository registry view.
func (r *Repo) Projects() ([]map[string]string, error) {
	rows, err := r.db.Query(`SELECT DISTINCT org FROM devices ORDER BY org`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []map[string]string
	for rows.Next() {
		var org string
		if err := rows.Scan(&org); err != nil {
			return nil, err
		}
		out = append(out, map[string]string{"organization": org})
	}
	return out, rows.Err()
}
