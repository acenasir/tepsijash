// Package store is the persistence layer: a single SQLite database holding
// users, sessions, nodes, and instances. SQLite is deliberate — the control
// plane is a single process, the write volume is tiny, and one file on a
// backed-up disk is the most operable database a two-person team can run.
// The schema keeps IDs as opaque strings so a later move to Postgres is a
// driver swap, not a redesign.
package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	_ "modernc.org/sqlite"
)

var ErrNotFound = errors.New("not found")

type Store struct {
	db *sql.DB
}

func Open(path string) (*Store, error) {
	// _pragma busy_timeout keeps concurrent goroutines from tripping on
	// SQLITE_BUSY; WAL lets the reaper read while handlers write.
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)")
	if err != nil {
		return nil, err
	}
	// modernc sqlite is not safe for parallel writes on one connection pool
	// beyond what SQLite itself serializes; a small pool is plenty here.
	db.SetMaxOpenConns(4)
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate() error {
	_, err := s.db.Exec(`
CREATE TABLE IF NOT EXISTS users (
	id         TEXT PRIMARY KEY,
	email      TEXT NOT NULL UNIQUE,
	created_at TIMESTAMP NOT NULL
);
CREATE TABLE IF NOT EXISTS login_tokens (
	token_hash TEXT PRIMARY KEY,
	email      TEXT NOT NULL,
	expires_at TIMESTAMP NOT NULL
);
CREATE TABLE IF NOT EXISTS sessions (
	token_hash TEXT PRIMARY KEY,
	user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	expires_at TIMESTAMP NOT NULL
);
CREATE TABLE IF NOT EXISTS nodes (
	id          TEXT PRIMARY KEY,
	name        TEXT NOT NULL UNIQUE,
	docker_host TEXT NOT NULL,           -- unix:///... or tcp://host:2376
	cpus        REAL NOT NULL,           -- schedulable capacity
	memory_gb   REAL NOT NULL,
	healthy     INTEGER NOT NULL DEFAULT 1,
	created_at  TIMESTAMP NOT NULL
);
CREATE TABLE IF NOT EXISTS instances (
	id            TEXT PRIMARY KEY,
	user_id       TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	node_id       TEXT NOT NULL REFERENCES nodes(id),
	slug          TEXT NOT NULL UNIQUE,  -- subdomain: <slug>.app.example.com
	tier_id       TEXT NOT NULL,
	state         TEXT NOT NULL,         -- provisioning|running|suspended|error|deleting|deleted
	container_id  TEXT NOT NULL DEFAULT '',
	host_port     INTEGER NOT NULL DEFAULT 0, -- published app port on remote nodes
	volume_name   TEXT NOT NULL,
	last_active   TIMESTAMP NOT NULL,    -- touched by forward-auth on traffic
	last_backup   TIMESTAMP,
	deleted_at    TIMESTAMP,             -- set on delete; purged after grace period
	created_at    TIMESTAMP NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_instances_user ON instances(user_id);
CREATE INDEX IF NOT EXISTS idx_instances_state ON instances(state);
`)
	return err
}

// NewID returns a random 16-byte hex ID.
func NewID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(fmt.Sprintf("crypto/rand failed: %v", err))
	}
	return hex.EncodeToString(b)
}

// ---- users & auth ----

type User struct {
	ID        string
	Email     string
	CreatedAt time.Time
}

func (s *Store) UpsertUserByEmail(ctx context.Context, email string) (*User, error) {
	u := &User{}
	err := s.db.QueryRowContext(ctx, `SELECT id, email, created_at FROM users WHERE email = ?`, email).
		Scan(&u.ID, &u.Email, &u.CreatedAt)
	if err == nil {
		return u, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	u = &User{ID: NewID(), Email: email, CreatedAt: time.Now().UTC()}
	_, err = s.db.ExecContext(ctx, `INSERT INTO users (id, email, created_at) VALUES (?, ?, ?)`,
		u.ID, u.Email, u.CreatedAt)
	if err != nil {
		return nil, err
	}
	return u, nil
}

func (s *Store) UserByID(ctx context.Context, id string) (*User, error) {
	u := &User{}
	err := s.db.QueryRowContext(ctx, `SELECT id, email, created_at FROM users WHERE id = ?`, id).
		Scan(&u.ID, &u.Email, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return u, err
}

func (s *Store) CreateLoginToken(ctx context.Context, tokenHash, email string, expires time.Time) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO login_tokens (token_hash, email, expires_at) VALUES (?, ?, ?)`,
		tokenHash, email, expires)
	return err
}

// ConsumeLoginToken deletes and returns the email for a valid token hash.
func (s *Store) ConsumeLoginToken(ctx context.Context, tokenHash string) (string, error) {
	var email string
	var expires time.Time
	err := s.db.QueryRowContext(ctx,
		`SELECT email, expires_at FROM login_tokens WHERE token_hash = ?`, tokenHash).
		Scan(&email, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM login_tokens WHERE token_hash = ?`, tokenHash); err != nil {
		return "", err
	}
	if time.Now().After(expires) {
		return "", ErrNotFound
	}
	return email, nil
}

func (s *Store) CreateSession(ctx context.Context, tokenHash, userID string, expires time.Time) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sessions (token_hash, user_id, expires_at) VALUES (?, ?, ?)`,
		tokenHash, userID, expires)
	return err
}

func (s *Store) SessionUser(ctx context.Context, tokenHash string) (*User, error) {
	u := &User{}
	var expires time.Time
	err := s.db.QueryRowContext(ctx, `
		SELECT u.id, u.email, u.created_at, s.expires_at
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ?`, tokenHash).
		Scan(&u.ID, &u.Email, &u.CreatedAt, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if time.Now().After(expires) {
		return nil, ErrNotFound
	}
	return u, nil
}

func (s *Store) DeleteSession(ctx context.Context, tokenHash string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, tokenHash)
	return err
}

// ---- nodes ----

type Node struct {
	ID         string
	Name       string
	DockerHost string
	CPUs       float64
	MemoryGB   float64
	Healthy    bool
	CreatedAt  time.Time
}

func (s *Store) AddNode(ctx context.Context, n *Node) error {
	if n.ID == "" {
		n.ID = NewID()
	}
	n.CreatedAt = time.Now().UTC()
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO nodes (id, name, docker_host, cpus, memory_gb, healthy, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		n.ID, n.Name, n.DockerHost, n.CPUs, n.MemoryGB, n.Healthy, n.CreatedAt)
	return err
}

func (s *Store) Nodes(ctx context.Context) ([]Node, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, name, docker_host, cpus, memory_gb, healthy, created_at FROM nodes ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Node
	for rows.Next() {
		var n Node
		if err := rows.Scan(&n.ID, &n.Name, &n.DockerHost, &n.CPUs, &n.MemoryGB, &n.Healthy, &n.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (s *Store) NodeByID(ctx context.Context, id string) (*Node, error) {
	n := &Node{}
	err := s.db.QueryRowContext(ctx,
		`SELECT id, name, docker_host, cpus, memory_gb, healthy, created_at FROM nodes WHERE id = ?`, id).
		Scan(&n.ID, &n.Name, &n.DockerHost, &n.CPUs, &n.MemoryGB, &n.Healthy, &n.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return n, err
}

func (s *Store) SetNodeHealth(ctx context.Context, id string, healthy bool) error {
	_, err := s.db.ExecContext(ctx, `UPDATE nodes SET healthy = ? WHERE id = ?`, healthy, id)
	return err
}

// ---- instances ----

type Instance struct {
	ID          string
	UserID      string
	NodeID      string
	Slug        string
	TierID      string
	State       string
	ContainerID string
	HostPort    int
	VolumeName  string
	LastActive  time.Time
	LastBackup  *time.Time
	DeletedAt   *time.Time
	CreatedAt   time.Time
}

const (
	StateProvisioning = "provisioning"
	StateRunning      = "running"
	StateSuspended    = "suspended"
	StateError        = "error"
	StateDeleting     = "deleting"
	StateDeleted      = "deleted"
)

const instanceCols = `id, user_id, node_id, slug, tier_id, state, container_id,
	host_port, volume_name, last_active, last_backup, deleted_at, created_at`

func scanInstance(row interface{ Scan(...any) error }) (*Instance, error) {
	i := &Instance{}
	err := row.Scan(&i.ID, &i.UserID, &i.NodeID, &i.Slug, &i.TierID, &i.State,
		&i.ContainerID, &i.HostPort, &i.VolumeName, &i.LastActive, &i.LastBackup, &i.DeletedAt, &i.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return i, err
}

func (s *Store) CreateInstance(ctx context.Context, i *Instance) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO instances (`+instanceCols+`)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		i.ID, i.UserID, i.NodeID, i.Slug, i.TierID, i.State, i.ContainerID,
		i.HostPort, i.VolumeName, i.LastActive, i.LastBackup, i.DeletedAt, i.CreatedAt)
	return err
}

func (s *Store) InstanceByID(ctx context.Context, id string) (*Instance, error) {
	return scanInstance(s.db.QueryRowContext(ctx,
		`SELECT `+instanceCols+` FROM instances WHERE id = ?`, id))
}

func (s *Store) InstanceBySlug(ctx context.Context, slug string) (*Instance, error) {
	return scanInstance(s.db.QueryRowContext(ctx,
		`SELECT `+instanceCols+` FROM instances WHERE slug = ?`, slug))
}

func (s *Store) InstancesByUser(ctx context.Context, userID string) ([]*Instance, error) {
	return s.queryInstances(ctx,
		`SELECT `+instanceCols+` FROM instances WHERE user_id = ? AND state != ? ORDER BY created_at`,
		userID, StateDeleted)
}

func (s *Store) InstancesByState(ctx context.Context, state string) ([]*Instance, error) {
	return s.queryInstances(ctx,
		`SELECT `+instanceCols+` FROM instances WHERE state = ?`, state)
}

func (s *Store) InstancesOnNode(ctx context.Context, nodeID string) ([]*Instance, error) {
	return s.queryInstances(ctx,
		`SELECT `+instanceCols+` FROM instances WHERE node_id = ? AND state NOT IN (?, ?)`,
		nodeID, StateDeleted, StateDeleting)
}

func (s *Store) queryInstances(ctx context.Context, q string, args ...any) ([]*Instance, error) {
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Instance
	for rows.Next() {
		i, err := scanInstance(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

func (s *Store) UpdateInstanceState(ctx context.Context, id, state string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE instances SET state = ? WHERE id = ?`, state, id)
	return err
}

func (s *Store) UpdateInstanceContainer(ctx context.Context, id, containerID string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE instances SET container_id = ? WHERE id = ?`, containerID, id)
	return err
}

func (s *Store) UpdateInstanceHostPort(ctx context.Context, id string, port int) error {
	_, err := s.db.ExecContext(ctx, `UPDATE instances SET host_port = ? WHERE id = ?`, port, id)
	return err
}

func (s *Store) UpdateInstanceTier(ctx context.Context, id, tierID string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE instances SET tier_id = ? WHERE id = ?`, tierID, id)
	return err
}

func (s *Store) TouchInstance(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE instances SET last_active = ? WHERE id = ?`, time.Now().UTC(), id)
	return err
}

func (s *Store) MarkInstanceBackedUp(ctx context.Context, id string, at time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE instances SET last_backup = ? WHERE id = ?`, at, id)
	return err
}

// ClearInstanceVolume marks a deleted instance's volume as purged so the
// reaper doesn't retry it every sweep.
func (s *Store) ClearInstanceVolume(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE instances SET volume_name = '' WHERE id = ?`, id)
	return err
}

// ReassignInstanceNode moves an instance record to a new node and resets it
// to provisioning with no container — the first step of disaster recovery.
func (s *Store) ReassignInstanceNode(ctx context.Context, id, nodeID string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE instances SET node_id = ?, container_id = '', state = ? WHERE id = ?`,
		nodeID, StateProvisioning, id)
	return err
}

func (s *Store) MarkInstanceDeleted(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE instances SET state = ?, deleted_at = ? WHERE id = ?`,
		StateDeleted, time.Now().UTC(), id)
	return err
}
