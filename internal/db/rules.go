package db

import (
	"context"
	"database/sql"
	"errors"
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
	if s.cache != nil {
		if cached, ok := s.cache.getSysConfig(key); ok {
			return cached, nil
		}
	}
	var val string
	err := s.QueryRow(ctx, `SELECT value FROM webhook_system_config WHERE `+s.quoteIdent("key")+` = ?`, key).Scan(&val)
	if errors.Is(err, sql.ErrNoRows) {
		if s.cache != nil {
			s.cache.setSysConfig(key, "")
		}
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if s.cache != nil {
		s.cache.setSysConfig(key, val)
	}
	return val, nil
}

func (s *Store) SetSystemConfig(ctx context.Context, key, value string) error {
	k := s.quoteIdent("key")
	var err error
	switch s.Dialect {
	case DialectMySQL:
		_, err = s.Exec(ctx,
			`INSERT INTO webhook_system_config (`+k+`, value) VALUES (?, ?)
			 ON DUPLICATE KEY UPDATE value = VALUES(value)`, key, value)
	default:
		_, err = s.Exec(ctx,
			`INSERT INTO webhook_system_config (`+k+`, value) VALUES (?, ?)
			 ON CONFLICT(`+k+`) DO UPDATE SET value = excluded.value`, key, value)
	}
	if err == nil && s.cache != nil {
		s.cache.setSysConfig(key, value)
	}
	return err
}

func (s *Store) DeleteSystemConfig(ctx context.Context, key string) error {
	_, err := s.Exec(ctx, `DELETE FROM webhook_system_config WHERE `+s.quoteIdent("key")+` = ?`, key)
	if err == nil && s.cache != nil {
		s.cache.invalidateSysConfig(key)
	}
	return err
}

func (s *Store) GetSystemBool(ctx context.Context, key string, fallback bool) bool {
	val, err := s.GetSystemConfig(ctx, key)
	if err != nil || strings.TrimSpace(val) == "" {
		return fallback
	}
	return parseBoolString(val)
}
