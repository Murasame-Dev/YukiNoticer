package db

import (
	"context"
	"database/sql"
	"errors"
	"maps"
	"slices"
	"strings"
)

func (s *Store) ListFieldMaps(ctx context.Context) ([]FieldMap, error) {
	rows, err := s.Query(ctx, `SELECT id, raw_field, mapped_field FROM webhook_field_maps ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FieldMap
	for rows.Next() {
		var fm FieldMap
		if err := rows.Scan(&fm.ID, &fm.RawField, &fm.MappedField); err != nil {
			return nil, err
		}
		out = append(out, fm)
	}
	if out == nil {
		out = []FieldMap{}
	}
	return out, rows.Err()
}

func (s *Store) GetFieldMapsDict(ctx context.Context) (map[string]string, error) {
	if s.cache != nil {
		if cached, ok := s.cache.getFieldMaps(); ok {
			return cached, nil
		}
	}
	items, err := s.ListFieldMaps(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(items))
	for _, it := range items {
		out[it.RawField] = it.MappedField
	}
	if s.cache != nil {
		s.cache.setFieldMaps(out)
	}
	return out, nil
}

func (s *Store) UpsertFieldMap(ctx context.Context, raw, mapped string) error {
	raw = strings.TrimSpace(raw)
	var err error
	switch s.Dialect {
	case DialectMySQL:
		_, err = s.Exec(ctx,
			`INSERT INTO webhook_field_maps (raw_field, mapped_field) VALUES (?, ?)
			 ON DUPLICATE KEY UPDATE mapped_field = VALUES(mapped_field)`, raw, mapped)
	default:
		_, err = s.Exec(ctx,
			`INSERT INTO webhook_field_maps (raw_field, mapped_field) VALUES (?, ?)
			 ON CONFLICT(raw_field) DO UPDATE SET mapped_field = excluded.mapped_field`, raw, mapped)
	}
	if err == nil && s.cache != nil {
		s.cache.invalidateFieldMaps()
	}
	return err
}

func (s *Store) DeleteFieldMap(ctx context.Context, raw string) error {
	res, err := s.Exec(ctx, `DELETE FROM webhook_field_maps WHERE raw_field = ?`, raw)
	if err != nil {
		return err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return ErrNotFound
	}
	if s.cache != nil {
		s.cache.invalidateFieldMaps()
	}
	return nil
}

func (s *Store) ListBlackWords(ctx context.Context) ([]BlackWord, error) {
	if s.cache != nil {
		if cached, ok := s.cache.getBlackWords(); ok {
			return cached, nil
		}
	}
	rows, err := s.Query(ctx, `SELECT id, word, mapped, match_type, created_at FROM yn_blackwords ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BlackWord
	for rows.Next() {
		var (
			bw        BlackWord
			matchType sql.NullString
			created   FlexTime
		)
		if err := rows.Scan(&bw.ID, &bw.Word, &bw.Mapped, &matchType, &created); err != nil {
			return nil, err
		}
		bw.MatchType = "模糊"
		if matchType.Valid && (matchType.String == "严格" || matchType.String == "模糊") {
			bw.MatchType = matchType.String
		}
		bw.CreatedAt = created.Time
		out = append(out, bw)
	}
	if out == nil {
		out = []BlackWord{}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if s.cache != nil {
		s.cache.setBlackWords(out)
	}
	return out, nil
}

func (s *Store) UpsertBlackWord(ctx context.Context, word, mapped, matchType string) error {
	word = strings.TrimSpace(word)
	if matchType != "严格" && matchType != "模糊" {
		matchType = "模糊"
	}
	now := NowUTC()
	var err error
	switch s.Dialect {
	case DialectMySQL:
		_, err = s.Exec(ctx,
			`INSERT INTO yn_blackwords (word, mapped, match_type, created_at) VALUES (?, ?, ?, ?)
			 ON DUPLICATE KEY UPDATE mapped = VALUES(mapped), match_type = VALUES(match_type)`,
			word, mapped, matchType, now)
	default:
		_, err = s.Exec(ctx,
			`INSERT INTO yn_blackwords (word, mapped, match_type, created_at) VALUES (?, ?, ?, ?)
			 ON CONFLICT(word) DO UPDATE SET mapped = excluded.mapped, match_type = excluded.match_type`,
			word, mapped, matchType, now)
	}
	if err == nil && s.cache != nil {
		s.cache.invalidateBlackWords()
	}
	return err
}

func (s *Store) DeleteBlackWord(ctx context.Context, word string) error {
	res, err := s.Exec(ctx, `DELETE FROM yn_blackwords WHERE word = ?`, word)
	if err != nil {
		return err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return ErrNotFound
	}
	if s.cache != nil {
		s.cache.invalidateBlackWords()
	}
	return nil
}

// System config helpers
func (s *Store) GetSystemConfig(ctx context.Context, key string) (string, error) {
	value, _, err := s.LookupSystemConfig(ctx, key)
	return value, err
}

// LookupSystemConfig distinguishes a missing row from an intentionally empty value.
func (s *Store) LookupSystemConfig(ctx context.Context, key string) (string, bool, error) {
	if c := s.cache; c != nil {
		c.sysMu.RLock()
		entry, ok := c.sysConfig[key]
		c.sysMu.RUnlock()
		if ok {
			return entry.value, entry.exists, nil
		}
		// Serialize cache fills with writers so an old read cannot replace a newer commit.
		c.sysMu.Lock()
		defer c.sysMu.Unlock()
		if entry, ok := c.sysConfig[key]; ok {
			return entry.value, entry.exists, nil
		}
	}
	var value string
	err := s.QueryRow(ctx, `SELECT value FROM webhook_system_config WHERE `+s.quoteIdent("key")+` = ?`, key).Scan(&value)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", false, err
	}
	if s.cache != nil {
		s.cache.sysConfig[key] = cachedSetting{value: value, exists: err == nil}
	}
	return value, err == nil, nil
}

func (s *Store) SetSystemConfig(ctx context.Context, key, value string) error {
	return s.SetSystemConfigs(ctx, map[string]string{key: value})
}

// SetSystemConfigs publishes the batch to the cache only after the entire transaction commits.
func (s *Store) SetSystemConfigs(ctx context.Context, values map[string]string) error {
	if len(values) == 0 {
		return nil
	}
	if s.cache != nil {
		s.cache.sysMu.Lock()
		defer s.cache.sysMu.Unlock()
	}
	tx, err := s.SQL.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	k := s.quoteIdent("key")
	query := `INSERT INTO webhook_system_config (` + k + `, value) VALUES (?, ?) `
	if s.Dialect == DialectMySQL {
		query += `ON DUPLICATE KEY UPDATE value = VALUES(value)`
	} else {
		query += `ON CONFLICT(` + k + `) DO UPDATE SET value = excluded.value`
	}
	query = s.Rebind(query)
	for _, key := range slices.Sorted(maps.Keys(values)) {
		if _, err := tx.ExecContext(ctx, query, key, values[key]); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if s.cache != nil {
		for key, value := range values {
			s.cache.sysConfig[key] = cachedSetting{value: value, exists: true}
		}
	}
	return nil
}

func (s *Store) DeleteSystemConfig(ctx context.Context, key string) error {
	if s.cache != nil {
		s.cache.sysMu.Lock()
		defer s.cache.sysMu.Unlock()
	}
	_, err := s.Exec(ctx, `DELETE FROM webhook_system_config WHERE `+s.quoteIdent("key")+` = ?`, key)
	if err == nil && s.cache != nil {
		delete(s.cache.sysConfig, key)
	}
	return err
}

func (s *Store) GetSystemBool(ctx context.Context, key string, fallback bool) bool {
	value, _ := s.ReadSystemBool(ctx, key, fallback)
	return value
}

func (s *Store) ReadSystemBool(ctx context.Context, key string, fallback bool) (bool, error) {
	val, err := s.GetSystemConfig(ctx, key)
	if err != nil || strings.TrimSpace(val) == "" {
		return fallback, err
	}
	return parseBoolString(val), nil
}
