package store

// Accounts, sessions, personal tokens, ingest keys and the audit log (F12.1, F12.4, F12.6, F12.23;
// docs/12 §3–4, §16). Secrets are never stored: sessions, tokens and keys are kept as SHA-256
// hashes of high-entropy random strings, passwords as Argon2id hashes (internal/auth).

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

const authMigration = `CREATE TABLE users (
	id              INTEGER PRIMARY KEY,
	email           TEXT NOT NULL UNIQUE COLLATE NOCASE,
	name            TEXT NOT NULL DEFAULT '',
	pass_hash       TEXT NOT NULL DEFAULT '',
	role            TEXT NOT NULL,
	created_us      INTEGER NOT NULL,
	disabled        INTEGER NOT NULL DEFAULT 0,
	failed          INTEGER NOT NULL DEFAULT 0,
	locked_until_us INTEGER NOT NULL DEFAULT 0,
	last_login_us   INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE sessions (
	id_hash    TEXT PRIMARY KEY,
	user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	created_us INTEGER NOT NULL,
	last_us    INTEGER NOT NULL,
	ip         TEXT NOT NULL DEFAULT ''
);
CREATE TABLE tokens (
	id           INTEGER PRIMARY KEY,
	hash         TEXT NOT NULL UNIQUE,
	prefix       TEXT NOT NULL,
	user_id      INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	name         TEXT NOT NULL,
	scope        TEXT NOT NULL,
	created_us   INTEGER NOT NULL,
	expires_us   INTEGER NOT NULL DEFAULT 0,
	last_used_us INTEGER NOT NULL DEFAULT 0,
	revoked_us   INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE ingest_keys (
	id           INTEGER PRIMARY KEY,
	hash         TEXT NOT NULL UNIQUE,
	prefix       TEXT NOT NULL,
	kind         TEXT NOT NULL,
	project_id   TEXT NOT NULL,
	env          TEXT NOT NULL,
	name         TEXT NOT NULL DEFAULT '',
	created_us   INTEGER NOT NULL,
	ends_us      INTEGER NOT NULL DEFAULT 0,
	last_used_us INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE audit_log (
	id      INTEGER PRIMARY KEY,
	ts_us   INTEGER NOT NULL,
	user_id INTEGER NOT NULL DEFAULT 0,
	actor   TEXT NOT NULL DEFAULT '',
	action  TEXT NOT NULL,
	target  TEXT NOT NULL DEFAULT '',
	detail  TEXT NOT NULL DEFAULT '',
	ip      TEXT NOT NULL DEFAULT ''
);
CREATE INDEX audit_log_ts ON audit_log(ts_us);`

// User is an account. PassHash is only filled by the lookups that need it.
type User struct {
	ID          int64     `json:"id"`
	Email       string    `json:"email"`
	Name        string    `json:"name"`
	Role        string    `json:"role"` // admin, developer, viewer
	CreatedAt   time.Time `json:"created_at"`
	Disabled    bool      `json:"disabled"`
	LastLogin   time.Time `json:"last_login,omitzero"`
	PassHash    string    `json:"-"`
	Failed      int       `json:"-"`
	LockedUntil time.Time `json:"-"`
}

// Token is a personal access token (lth_pat_…), shown once at creation.
type Token struct {
	ID        int64     `json:"id"`
	Prefix    string    `json:"prefix"` // first characters, to recognise it in lists
	UserID    int64     `json:"user_id"`
	Name      string    `json:"name"`
	Scope     string    `json:"scope"` // read, write
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at,omitzero"`
	LastUsed  time.Time `json:"last_used,omitzero"`
	RevokedAt time.Time `json:"revoked_at,omitzero"`
}

// IngestKey is a project's write key: public (browser) or secret (servers, OTLP, source maps).
type IngestKey struct {
	ID        int64     `json:"id"`
	Prefix    string    `json:"prefix"`
	Kind      string    `json:"kind"` // public, secret
	Project   string    `json:"project"`
	Env       string    `json:"env"` // default environment for data that does not name one
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	EndsAt    time.Time `json:"ends_at,omitzero"` // set by revoke; the key works until then
	LastUsed  time.Time `json:"last_used,omitzero"`
}

// AuditEntry is one recorded action.
type AuditEntry struct {
	TS     time.Time `json:"ts"`
	UserID int64     `json:"user_id,omitempty"`
	Actor  string    `json:"actor"`
	Action string    `json:"action"`
	Target string    `json:"target,omitempty"`
	Detail string    `json:"detail,omitempty"`
	IP     string    `json:"ip,omitempty"`
}

// ErrExists is returned when creating something that already exists (an e-mail in use).
var ErrExists = errors.New("zaten var")

func us(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMicro()
}

func fromUS(v int64) time.Time {
	if v == 0 {
		return time.Time{}
	}
	return time.UnixMicro(v)
}

// ---------------------------------------------------------------- users

func (s *SQLite) CountUsers(ctx context.Context) (int, error) {
	var n int
	err := s.w.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&n)
	return n, err
}

// CreateUser adds an account. It fails with ErrExists when the e-mail is taken.
func (s *SQLite) CreateUser(ctx context.Context, email, name, passHash, role string) (User, error) {
	now := time.Now()
	res, err := s.w.ExecContext(ctx, `INSERT INTO users (email, name, pass_hash, role, created_us) VALUES (?,?,?,?,?)
		ON CONFLICT (email) DO NOTHING`, email, name, passHash, role, now.UnixMicro())
	if err != nil {
		return User{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return User{}, ErrExists
	}
	id, _ := res.LastInsertId()
	return User{ID: id, Email: email, Name: name, Role: role, CreatedAt: now}, nil
}

const userCols = `id, email, name, pass_hash, role, created_us, disabled, failed, locked_until_us, last_login_us`

func scanUser(row interface{ Scan(...any) error }) (User, error) {
	var u User
	var created, locked, last int64
	var disabled int
	if err := row.Scan(&u.ID, &u.Email, &u.Name, &u.PassHash, &u.Role, &created, &disabled, &u.Failed, &locked, &last); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return u, ErrNotFound
		}
		return u, err
	}
	u.CreatedAt, u.LockedUntil, u.LastLogin, u.Disabled = fromUS(created), fromUS(locked), fromUS(last), disabled != 0
	return u, nil
}

func (s *SQLite) UserByEmail(ctx context.Context, email string) (User, error) {
	return scanUser(s.w.QueryRowContext(ctx, `SELECT `+userCols+` FROM users WHERE email = ?`, email))
}

func (s *SQLite) UserByID(ctx context.Context, id int64) (User, error) {
	return scanUser(s.w.QueryRowContext(ctx, `SELECT `+userCols+` FROM users WHERE id = ?`, id))
}

func (s *SQLite) Users(ctx context.Context) ([]User, error) {
	rows, err := s.w.QueryContext(ctx, `SELECT `+userCols+` FROM users ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		u.PassHash = ""
		out = append(out, u)
	}
	return out, rows.Err()
}

// RecordLogin stores the result of a login attempt: success resets the failure count, failure
// increments it and locks the account until lockUntil when that is set.
func (s *SQLite) RecordLogin(ctx context.Context, id int64, ok bool, lockUntil time.Time) error {
	if ok {
		_, err := s.w.ExecContext(ctx, `UPDATE users SET failed = 0, locked_until_us = 0, last_login_us = ? WHERE id = ?`, time.Now().UnixMicro(), id)
		return err
	}
	_, err := s.w.ExecContext(ctx, `UPDATE users SET failed = failed + 1, locked_until_us = MAX(locked_until_us, ?) WHERE id = ?`, us(lockUntil), id)
	return err
}

func (s *SQLite) SetPassword(ctx context.Context, id int64, passHash string) error {
	_, err := s.w.ExecContext(ctx, `UPDATE users SET pass_hash = ? WHERE id = ?`, passHash, id)
	if err == nil {
		// A new password ends every other session of the account.
		_, err = s.w.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, id)
	}
	return err
}

// ---------------------------------------------------------------- sessions

func (s *SQLite) CreateSession(ctx context.Context, idHash string, userID int64, ip string) error {
	now := time.Now().UnixMicro()
	_, err := s.w.ExecContext(ctx, `INSERT INTO sessions (id_hash, user_id, created_us, last_us, ip) VALUES (?,?,?,?,?)`, idHash, userID, now, now, ip)
	return err
}

// Session returns the session's user if it is within the idle and absolute limits, and marks it
// used. Expired sessions are deleted.
func (s *SQLite) Session(ctx context.Context, idHash string, idle, absolute time.Duration) (User, error) {
	var userID, created, last int64
	err := s.w.QueryRowContext(ctx, `SELECT user_id, created_us, last_us FROM sessions WHERE id_hash = ?`, idHash).Scan(&userID, &created, &last)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, err
	}
	now := time.Now()
	if now.Sub(time.UnixMicro(last)) > idle || now.Sub(time.UnixMicro(created)) > absolute {
		_, _ = s.w.ExecContext(ctx, `DELETE FROM sessions WHERE id_hash = ?`, idHash)
		return User{}, ErrNotFound
	}
	// Writing on every request would serialise reads behind the single writer; once a minute is enough.
	if now.Sub(time.UnixMicro(last)) > time.Minute {
		_, _ = s.w.ExecContext(ctx, `UPDATE sessions SET last_us = ? WHERE id_hash = ?`, now.UnixMicro(), idHash)
	}
	u, err := s.UserByID(ctx, userID)
	if err != nil || u.Disabled {
		return User{}, ErrNotFound
	}
	return u, nil
}

func (s *SQLite) DeleteSession(ctx context.Context, idHash string) error {
	_, err := s.w.ExecContext(ctx, `DELETE FROM sessions WHERE id_hash = ?`, idHash)
	return err
}

// ---------------------------------------------------------------- personal tokens

func (s *SQLite) CreateToken(ctx context.Context, hash, prefix string, userID int64, name, scope string, expires time.Time) (Token, error) {
	now := time.Now()
	res, err := s.w.ExecContext(ctx, `INSERT INTO tokens (hash, prefix, user_id, name, scope, created_us, expires_us) VALUES (?,?,?,?,?,?,?)`,
		hash, prefix, userID, name, scope, now.UnixMicro(), us(expires))
	if err != nil {
		return Token{}, err
	}
	id, _ := res.LastInsertId()
	return Token{ID: id, Prefix: prefix, UserID: userID, Name: name, Scope: scope, CreatedAt: now, ExpiresAt: expires}, nil
}

// TokenUser resolves a token hash to its owner, if the token is live.
func (s *SQLite) TokenUser(ctx context.Context, hash string) (Token, User, error) {
	var t Token
	var created, expires, last, revoked int64
	err := s.w.QueryRowContext(ctx, `SELECT id, prefix, user_id, name, scope, created_us, expires_us, last_used_us, revoked_us FROM tokens WHERE hash = ?`, hash).
		Scan(&t.ID, &t.Prefix, &t.UserID, &t.Name, &t.Scope, &created, &expires, &last, &revoked)
	if errors.Is(err, sql.ErrNoRows) {
		return t, User{}, ErrNotFound
	}
	if err != nil {
		return t, User{}, err
	}
	now := time.Now()
	if revoked != 0 || (expires != 0 && now.UnixMicro() > expires) {
		return t, User{}, ErrNotFound
	}
	t.CreatedAt, t.ExpiresAt, t.LastUsed = fromUS(created), fromUS(expires), fromUS(last)
	if now.Sub(t.LastUsed) > time.Minute {
		_, _ = s.w.ExecContext(ctx, `UPDATE tokens SET last_used_us = ? WHERE id = ?`, now.UnixMicro(), t.ID)
	}
	u, err := s.UserByID(ctx, t.UserID)
	if err != nil || u.Disabled {
		return t, User{}, ErrNotFound
	}
	return t, u, nil
}

// Tokens lists a user's tokens (userID 0: everyone's).
func (s *SQLite) Tokens(ctx context.Context, userID int64) ([]Token, error) {
	q := `SELECT id, prefix, user_id, name, scope, created_us, expires_us, last_used_us, revoked_us FROM tokens`
	args := []any{}
	if userID != 0 {
		q += ` WHERE user_id = ?`
		args = append(args, userID)
	}
	rows, err := s.w.QueryContext(ctx, q+` ORDER BY id DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Token
	for rows.Next() {
		var t Token
		var created, expires, last, revoked int64
		if err := rows.Scan(&t.ID, &t.Prefix, &t.UserID, &t.Name, &t.Scope, &created, &expires, &last, &revoked); err != nil {
			return nil, err
		}
		t.CreatedAt, t.ExpiresAt, t.LastUsed, t.RevokedAt = fromUS(created), fromUS(expires), fromUS(last), fromUS(revoked)
		out = append(out, t)
	}
	return out, rows.Err()
}

// RevokeToken ends a token now. userID limits it to the owner's tokens (0: any, for admins).
func (s *SQLite) RevokeToken(ctx context.Context, id, userID int64) error {
	q := `UPDATE tokens SET revoked_us = ? WHERE id = ? AND revoked_us = 0`
	args := []any{time.Now().UnixMicro(), id}
	if userID != 0 {
		q += ` AND user_id = ?`
		args = append(args, userID)
	}
	res, err := s.w.ExecContext(ctx, q, args...)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ---------------------------------------------------------------- ingest keys

func (s *SQLite) CreateIngestKey(ctx context.Context, hash, prefix, kind, project, env, name string) (IngestKey, error) {
	now := time.Now()
	res, err := s.w.ExecContext(ctx, `INSERT INTO ingest_keys (hash, prefix, kind, project_id, env, name, created_us) VALUES (?,?,?,?,?,?,?)`,
		hash, prefix, kind, project, env, name, now.UnixMicro())
	if err != nil {
		return IngestKey{}, err
	}
	id, _ := res.LastInsertId()
	return IngestKey{ID: id, Prefix: prefix, Kind: kind, Project: project, Env: env, Name: name, CreatedAt: now}, nil
}

func scanKey(row interface{ Scan(...any) error }) (IngestKey, error) {
	var k IngestKey
	var created, ends, last int64
	if err := row.Scan(&k.ID, &k.Prefix, &k.Kind, &k.Project, &k.Env, &k.Name, &created, &ends, &last); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return k, ErrNotFound
		}
		return k, err
	}
	k.CreatedAt, k.EndsAt, k.LastUsed = fromUS(created), fromUS(ends), fromUS(last)
	return k, nil
}

const keyCols = `id, prefix, kind, project_id, env, name, created_us, ends_us, last_used_us`

// IngestKeyByHash returns a live key (revoked keys work until their end time).
func (s *SQLite) IngestKeyByHash(ctx context.Context, hash string) (IngestKey, error) {
	k, err := scanKey(s.r.QueryRowContext(ctx, `SELECT `+keyCols+` FROM ingest_keys WHERE hash = ?`, hash))
	if err != nil {
		return k, err
	}
	if !k.EndsAt.IsZero() && !time.Now().Before(k.EndsAt) {
		return k, ErrNotFound
	}
	return k, nil
}

// TouchIngestKey records use; callers do it at most once a minute per key.
func (s *SQLite) TouchIngestKey(ctx context.Context, id int64) {
	_, _ = s.w.ExecContext(ctx, `UPDATE ingest_keys SET last_used_us = ? WHERE id = ?`, time.Now().UnixMicro(), id)
}

func (s *SQLite) IngestKeys(ctx context.Context) ([]IngestKey, error) {
	rows, err := s.r.QueryContext(ctx, `SELECT `+keyCols+` FROM ingest_keys ORDER BY project_id, id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []IngestKey
	for rows.Next() {
		k, err := scanKey(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// RevokeIngestKey makes a key stop working after grace (0: now). Rotation is create + revoke
// with a grace period, so deployments can switch keys without losing data.
func (s *SQLite) RevokeIngestKey(ctx context.Context, id int64, grace time.Duration) (IngestKey, error) {
	ends := time.Now().Add(grace).UnixMicro()
	res, err := s.w.ExecContext(ctx, `UPDATE ingest_keys SET ends_us = ? WHERE id = ? AND (ends_us = 0 OR ends_us > ?)`, ends, id, ends)
	if err != nil {
		return IngestKey{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return IngestKey{}, ErrNotFound
	}
	return scanKey(s.w.QueryRowContext(ctx, `SELECT `+keyCols+` FROM ingest_keys WHERE id = ?`, id))
}

// ---------------------------------------------------------------- audit log

func (s *SQLite) Audit(ctx context.Context, e AuditEntry) error {
	if e.TS.IsZero() {
		e.TS = time.Now()
	}
	_, err := s.w.ExecContext(ctx, `INSERT INTO audit_log (ts_us, user_id, actor, action, target, detail, ip) VALUES (?,?,?,?,?,?,?)`,
		e.TS.UnixMicro(), e.UserID, e.Actor, e.Action, e.Target, e.Detail, e.IP)
	return err
}

func (s *SQLite) AuditLog(ctx context.Context, limit int) ([]AuditEntry, error) {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	rows, err := s.r.QueryContext(ctx, `SELECT ts_us, user_id, actor, action, target, detail, ip FROM audit_log ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AuditEntry
	for rows.Next() {
		var e AuditEntry
		var ts int64
		if err := rows.Scan(&ts, &e.UserID, &e.Actor, &e.Action, &e.Target, &e.Detail, &e.IP); err != nil {
			return nil, err
		}
		e.TS = time.UnixMicro(ts)
		out = append(out, e)
	}
	return out, rows.Err()
}

// UpdateUser changes an account's role and whether it may sign in. Disabling ends its sessions;
// its tokens stop working because every token check reads the owner's disabled flag.
func (s *SQLite) UpdateUser(ctx context.Context, id int64, role string, disabled bool) error {
	d := 0
	if disabled {
		d = 1
	}
	res, err := s.w.ExecContext(ctx, `UPDATE users SET role = ?, disabled = ? WHERE id = ?`, role, d, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	if disabled {
		_, err = s.w.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, id)
	}
	return err
}
