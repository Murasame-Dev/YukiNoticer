package db

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	"golang.org/x/crypto/pbkdf2"
)

const pbkdf2Prefix = "pbkdf2-sha256$"
const bcryptPrefix = "bcrypt$"
const pbkdf2Iterations = 100_000

func FormatPBKDF2Hash(salt, hexDigest string) string {
	return pbkdf2Prefix + salt + "$" + strings.ToLower(strings.TrimSpace(hexDigest))
}

func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return bcryptPrefix + string(hash), nil
}

func VerifyPassword(stored, password string) bool {
	if stored == "" || password == "" {
		return false
	}
	if strings.HasPrefix(stored, pbkdf2Prefix) {
		rest := strings.TrimPrefix(stored, pbkdf2Prefix)
		parts := strings.SplitN(rest, "$", 2)
		if len(parts) != 2 {
			return false
		}
		salt, expectedHex := parts[0], strings.ToLower(strings.TrimSpace(parts[1]))
		dk := pbkdf2.Key([]byte(password), []byte(salt), pbkdf2Iterations, 32, sha256.New)
		gotHex := hex.EncodeToString(dk)
		return subtle.ConstantTimeCompare([]byte(gotHex), []byte(expectedHex)) == 1
	}
	if strings.HasPrefix(stored, bcryptPrefix) {
		raw := strings.TrimPrefix(stored, bcryptPrefix)
		return bcrypt.CompareHashAndPassword([]byte(raw), []byte(password)) == nil
	}
	return bcrypt.CompareHashAndPassword([]byte(stored), []byte(password)) == nil
}

func SyncLegacyRootPassword(ctx context.Context, s *Store, plainPassword string) error {
	saltBytes := make([]byte, 16)
	_, _ = rand.Read(saltBytes)
	salt := hex.EncodeToString(saltBytes)
	dk := pbkdf2.Key([]byte(plainPassword), []byte(salt), pbkdf2Iterations, 32, sha256.New)
	if err := s.SetSystemConfig(ctx, "webui_password_salt", salt); err != nil {
		return err
	}
	if err := s.SetSystemConfig(ctx, "webui_password_hash", hex.EncodeToString(dk)); err != nil {
		return err
	}
	secBytes := make([]byte, 32)
	_, _ = rand.Read(secBytes)
	return s.SetSystemConfig(ctx, "webui_secret", hex.EncodeToString(secBytes))
}

func (s *Store) CountUsers(ctx context.Context) (int64, error) {
	var n int64
	err := s.QueryRow(ctx, `SELECT COUNT(*) FROM yn_users`).Scan(&n)
	return n, err
}

func scanUser(scanner interface{ Scan(dest ...any) error }) (*User, error) {
	var (
		u          User
		email      sql.NullString
		lastActive FlexTime
		created    FlexTime
		updated    FlexTime
	)
	err := scanner.Scan(&u.ID, &u.Username, &u.DisplayName, &email, &u.PasswordHash,
		&u.Role, &u.Status, &u.Department, &lastActive, &created, &updated)
	if err != nil {
		return nil, err
	}
	if email.Valid {
		v := email.String
		u.Email = &v
	}
	if !lastActive.Time.IsZero() {
		t := lastActive.Time
		u.LastActiveAt = &t
	}
	u.CreatedAt = created.Time
	u.UpdatedAt = updated.Time
	return &u, nil
}

const userSelectCols = `SELECT id, username, display_name, email, password_hash, role, status, department, last_active_at, created_at, updated_at FROM yn_users`

func (s *Store) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := s.Query(ctx, userSelectCols+` ORDER BY created_at ASC`)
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
		out = append(out, *u)
	}
	if out == nil {
		out = []User{}
	}
	return out, rows.Err()
}

func (s *Store) GetUserByID(ctx context.Context, id string) (*User, error) {
	u, err := scanUser(s.QueryRow(ctx, userSelectCols+` WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return u, err
}

func (s *Store) GetUserByUsername(ctx context.Context, username string) (*User, error) {
	u, err := scanUser(s.QueryRow(ctx, userSelectCols+` WHERE username = ?`, strings.TrimSpace(username)))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return u, err
}

func (s *Store) GetUserByEmail(ctx context.Context, email string) (*User, error) {
	e := strings.ToLower(strings.TrimSpace(email))
	if e == "" {
		return nil, ErrNotFound
	}
	u, err := scanUser(s.QueryRow(ctx, userSelectCols+` WHERE LOWER(email) = ?`, e))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return u, err
}

func (s *Store) CreateUser(ctx context.Context, u *User) error {
	if u.ID == "" {
		u.ID = newID("usr")
	}
	if u.DisplayName == "" {
		u.DisplayName = u.Username
	}
	if u.Role == "" {
		u.Role = "user"
	}
	if u.Status == "" {
		u.Status = "active"
	}
	if u.Department == "" {
		u.Department = "默认团队"
	}
	now := NowUTC()
	_, err := s.Exec(ctx, `INSERT INTO yn_users
		(id, username, display_name, email, password_hash, role, status, department, last_active_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		u.ID, strings.TrimSpace(u.Username), u.DisplayName, u.Email, u.PasswordHash,
		u.Role, u.Status, u.Department, nil, now, now)
	if err != nil {
		if IsUniqueViolation(err) {
			return ErrConflict
		}
		return err
	}
	u.CreatedAt = now.Time
	u.UpdatedAt = now.Time
	return nil
}

func (s *Store) UpdateUser(ctx context.Context, u *User) error {
	now := NowUTC()
	res, err := s.Exec(ctx, `UPDATE yn_users SET
		display_name = ?, email = ?, role = ?, status = ?, department = ?, updated_at = ?
		WHERE id = ?`,
		u.DisplayName, u.Email, u.Role, u.Status, u.Department, now, u.ID)
	if err != nil {
		return err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return ErrNotFound
	}
	u.UpdatedAt = now.Time
	return nil
}

func (s *Store) UpdateUserPassword(ctx context.Context, id, newHash string) error {
	now := NowUTC()
	_, err := s.Exec(ctx, `UPDATE yn_users SET password_hash = ?, updated_at = ? WHERE id = ?`, newHash, now, id)
	return err
}

func (s *Store) TouchUserActive(ctx context.Context, id string) {
	_, _ = s.Exec(ctx, `UPDATE yn_users SET last_active_at = ? WHERE id = ?`, NowUTC(), id)
}

func (s *Store) DeleteUser(ctx context.Context, id string) error {
	res, err := s.Exec(ctx, `DELETE FROM yn_users WHERE id = ?`, id)
	if err != nil {
		return err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return ErrNotFound
	}
	_, _ = s.Exec(ctx, `DELETE FROM yn_sessions WHERE user_id = ?`, id)
	_, _ = s.Exec(ctx, `DELETE FROM yn_passkey_credentials WHERE user_id = ?`, id)
	_, _ = s.Exec(ctx, `DELETE FROM yn_user_oauth_identities WHERE user_id = ?`, id)
	return nil
}

// Sessions
func (s *Store) CreateSession(ctx context.Context, userID, ip, ua string, ttl time.Duration) (*Session, error) {
	tokBytes := make([]byte, 32)
	if _, err := rand.Read(tokBytes); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	sess := &Session{
		ID:        hex.EncodeToString(tokBytes),
		UserID:    userID,
		IP:        ip,
		UserAgent: truncateString(ua, 500),
		ExpiresAt: now.Add(ttl),
		CreatedAt: now,
	}
	_, err := s.Exec(ctx, `INSERT INTO yn_sessions (id, user_id, ip, user_agent, expires_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		sess.ID, sess.UserID, sess.IP, sess.UserAgent, FlexTime{Time: sess.ExpiresAt}, FlexTime{Time: sess.CreatedAt})
	if err != nil {
		return nil, err
	}
	return sess, nil
}

func (s *Store) GetSession(ctx context.Context, id string) (*Session, error) {
	var (
		sess    Session
		expires FlexTime
		created FlexTime
	)
	err := s.QueryRow(ctx, `SELECT id, user_id, ip, user_agent, expires_at, created_at FROM yn_sessions WHERE id = ?`, id).
		Scan(&sess.ID, &sess.UserID, &sess.IP, &sess.UserAgent, &expires, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	sess.ExpiresAt = expires.Time
	sess.CreatedAt = created.Time
	return &sess, nil
}

func (s *Store) DeleteSession(ctx context.Context, id string) error {
	_, err := s.Exec(ctx, `DELETE FROM yn_sessions WHERE id = ?`, id)
	return err
}

func (s *Store) DeleteUserSessions(ctx context.Context, userID string) error {
	_, err := s.Exec(ctx, `DELETE FROM yn_sessions WHERE user_id = ?`, userID)
	return err
}

func (s *Store) CleanupExpiredSessions(ctx context.Context) error {
	_, err := s.Exec(ctx, `DELETE FROM yn_sessions WHERE expires_at < ?`, NowUTC())
	return err
}

func truncateString(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max]
}
