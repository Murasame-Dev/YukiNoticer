package db

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"

	"yukinoticer/internal/config"
	"yukinoticer/internal/crypto"
)

type Dialect string

const (
	DialectSQLite   Dialect = "sqlite"
	DialectMySQL    Dialect = "mysql"
	DialectPostgres Dialect = "postgres"
)

var (
	ErrNotFound = errors.New("record not found")
	ErrConflict = errors.New("record already exists")
)

type Store struct {
	SQL     *sql.DB
	Dialect Dialect
	cipher  *crypto.Cipher
	cache   *ruleCache
}

func (s *Store) SetCipher(c *crypto.Cipher) {
	s.cipher = c
}

func (s *Store) EncryptionEnabled() bool {
	return s.cipher != nil && s.cipher.Enabled()
}

func (s *Store) encryptSecret(plain string) (string, error) {
	if s.cipher == nil {
		return plain, nil
	}
	return s.cipher.Encrypt(plain)
}

func (s *Store) decryptSecret(stored string) (string, error) {
	if s.cipher == nil {
		return stored, nil
	}
	return s.cipher.Decrypt(stored)
}

func Open(cfg config.DatabaseConfig) (*Store, error) {
	driverName := strings.ToLower(strings.TrimSpace(cfg.Driver))
	if driverName == "postgresql" {
		driverName = "postgres"
	}

	var (
		dialect Dialect
		sqlName string
		dsn     = strings.TrimSpace(cfg.DSN)
	)

	switch driverName {
	case "sqlite":
		dialect = DialectSQLite
		sqlName = "sqlite"
		dsn = normalizeSQLiteDSN(dsn)
		if err := ensureSQLiteParentDir(dsn); err != nil {
			return nil, err
		}
	case "mysql":
		dialect = DialectMySQL
		sqlName = "mysql"
		dsn = ensureMySQLParams(dsn)
	case "postgres":
		dialect = DialectPostgres
		sqlName = "pgx"
	default:
		return nil, fmt.Errorf("unsupported database driver %q", cfg.Driver)
	}

	db, err := sql.Open(sqlName, dsn)
	if err != nil {
		return nil, fmt.Errorf("open %s database: %w", dialect, err)
	}

	if dialect == DialectSQLite {
		db.SetMaxOpenConns(1)
		db.SetMaxIdleConns(1)
	} else {
		db.SetMaxOpenConns(cfg.MaxOpenConns)
		db.SetMaxIdleConns(cfg.MaxIdleConns)
		db.SetConnMaxLifetime(30 * time.Minute)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping %s database: %w", dialect, err)
	}

	if dialect == DialectSQLite {
		for _, pragma := range []string{
			"PRAGMA journal_mode=WAL;",
			"PRAGMA busy_timeout=5000;",
			"PRAGMA foreign_keys=ON;",
		} {
			if _, err := db.ExecContext(ctx, pragma); err != nil {
				_ = db.Close()
				return nil, fmt.Errorf("sqlite pragma %q: %w", pragma, err)
			}
		}
	}

	return &Store{
		SQL:     db,
		Dialect: dialect,
		cache:   newRuleCache(),
	}, nil
}

func (s *Store) Close() error {
	if s == nil || s.SQL == nil {
		return nil
	}
	return s.SQL.Close()
}

// Rebind converts '?' placeholders to '$1, $2, ...' for PostgreSQL.
func (s *Store) Rebind(query string) string {
	if s.Dialect != DialectPostgres {
		return query
	}
	var b strings.Builder
	b.Grow(len(query) + 16)
	idx := 1
	inSingle := false
	inDouble := false
	for i := 0; i < len(query); i++ {
		ch := query[i]
		switch ch {
		case '\'':
			if !inDouble {
				inSingle = !inSingle
			}
			b.WriteByte(ch)
		case '"':
			if !inSingle {
				inDouble = !inDouble
			}
			b.WriteByte(ch)
		case '?':
			if !inSingle && !inDouble {
				b.WriteByte('$')
				b.WriteString(strconv.Itoa(idx))
				idx++
			} else {
				b.WriteByte(ch)
			}
		default:
			b.WriteByte(ch)
		}
	}
	return b.String()
}

// insertFunc allows resource creation and migration to share normalization and encryption.
type insertFunc func(context.Context, string, ...any) (sql.Result, error)

func (s *Store) Exec(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return s.SQL.ExecContext(ctx, s.Rebind(query), args...)
}

func (s *Store) Query(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return s.SQL.QueryContext(ctx, s.Rebind(query), args...)
}

func (s *Store) QueryRow(ctx context.Context, query string, args ...any) *sql.Row {
	return s.SQL.QueryRowContext(ctx, s.Rebind(query), args...)
}

func (s *Store) InsertAndGetID(ctx context.Context, query string, args ...any) (int64, error) {
	if s.Dialect == DialectPostgres {
		var id int64
		err := s.QueryRow(ctx, query+" RETURNING id", args...).Scan(&id)
		return id, err
	}
	res, err := s.Exec(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func IsUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unique constraint") ||
		strings.Contains(msg, "duplicate entry") ||
		strings.Contains(msg, "duplicate key") ||
		strings.Contains(msg, "sqlstate 23505") ||
		strings.Contains(msg, "error 1062")
}

func normalizeSQLiteDSN(dsn string) string {
	lower := strings.ToLower(dsn)
	if strings.HasPrefix(lower, "sqlite:///") {
		return dsn[len("sqlite:///"):]
	}
	if strings.HasPrefix(lower, "sqlite://") {
		return dsn[len("sqlite://"):]
	}
	if strings.HasPrefix(lower, "file:") {
		return dsn
	}
	return dsn
}

func ensureSQLiteParentDir(dsn string) error {
	if dsn == ":memory:" || strings.Contains(dsn, "mode=memory") {
		return nil
	}
	path := dsn
	if strings.HasPrefix(strings.ToLower(path), "file:") {
		parsed, err := url.Parse(path)
		if err == nil {
			path = parsed.Path
		}
	} else if idx := strings.IndexByte(path, '?'); idx >= 0 {
		path = path[:idx]
	}
	if path == "" {
		return nil
	}
	dir := filepath.Dir(path)
	if dir == "." || dir == "" {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create sqlite parent dir %q: %w", dir, err)
	}
	return nil
}

func ensureMySQLParams(dsn string) string {
	if !strings.Contains(dsn, "parseTime=") {
		sep := "?"
		if strings.Contains(dsn, "?") {
			sep = "&"
		}
		dsn += sep + "parseTime=true"
	}
	if !strings.Contains(dsn, "charset=") {
		dsn += "&charset=utf8mb4"
	}
	if !strings.Contains(dsn, "loc=") {
		dsn += "&loc=UTC"
	}
	return dsn
}

// FlexTime parses timestamps written by SQLAlchemy, SQLite, MySQL, and PostgreSQL.
type FlexTime struct {
	time.Time
}

func NowUTC() FlexTime {
	return FlexTime{Time: time.Now().UTC()}
}

func (ft FlexTime) Value() (driver.Value, error) {
	if ft.Time.IsZero() {
		return nil, nil
	}
	return ft.Time.UTC(), nil
}

func (ft *FlexTime) Scan(src any) error {
	if src == nil {
		ft.Time = time.Time{}
		return nil
	}
	switch v := src.(type) {
	case time.Time:
		ft.Time = v.UTC()
		return nil
	case []byte:
		return ft.parseString(string(v))
	case string:
		return ft.parseString(v)
	case int64:
		ft.Time = time.Unix(v, 0).UTC()
		return nil
	case float64:
		sec := int64(v)
		nsec := int64((v - float64(sec)) * 1e9)
		ft.Time = time.Unix(sec, nsec).UTC()
		return nil
	default:
		return fmt.Errorf("cannot scan %T into FlexTime", src)
	}
}

func (ft *FlexTime) parseString(raw string) error {
	s := strings.TrimSpace(raw)
	if s == "" {
		ft.Time = time.Time{}
		return nil
	}
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02 15:04:05.999999999Z07:00",
		"2006-01-02 15:04:05.999999999",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05.999999999",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05 -0700 MST",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			ft.Time = t.UTC()
			return nil
		}
	}
	return fmt.Errorf("unsupported timestamp format: %q", s)
}

func (ft FlexTime) ToISO() string {
	if ft.Time.IsZero() {
		return ""
	}
	return ft.Time.UTC().Format(time.RFC3339)
}

// FlexBool scans SQL booleans stored as bool, integer, or string across SQLite/MySQL/Postgres.
type FlexBool bool

func (fb FlexBool) Value() (driver.Value, error) {
	return bool(fb), nil
}

func (fb *FlexBool) Scan(src any) error {
	if src == nil {
		*fb = false
		return nil
	}
	switch v := src.(type) {
	case bool:
		*fb = FlexBool(v)
	case int64:
		*fb = FlexBool(v != 0)
	case float64:
		*fb = FlexBool(v != 0)
	case []byte:
		*fb = FlexBool(parseBoolString(string(v)))
	case string:
		*fb = FlexBool(parseBoolString(v))
	default:
		return fmt.Errorf("cannot scan %T into FlexBool", src)
	}
	return nil
}

func parseBoolString(s string) bool {
	s = strings.TrimSpace(strings.ToLower(s))
	return s == "1" || s == "true" || s == "t" || s == "yes" || s == "on"
}
