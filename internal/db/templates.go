package db

import (
	"context"
	"database/sql"
	"errors"
)

func (s *Store) ListTemplates(ctx context.Context) ([]MessageTemplate, error) {
	rows, err := s.Query(ctx, `SELECT id, name, description, content, created_at, updated_at FROM webhook_templates ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []MessageTemplate
	for rows.Next() {
		var (
			t       MessageTemplate
			desc    sql.NullString
			created FlexTime
			updated FlexTime
		)
		if err := rows.Scan(&t.ID, &t.Name, &desc, &t.Content, &created, &updated); err != nil {
			return nil, err
		}
		if desc.Valid {
			v := desc.String
			t.Description = &v
		}
		t.CreatedAt = created.Time
		t.UpdatedAt = updated.Time
		out = append(out, t)
	}
	if out == nil {
		out = []MessageTemplate{}
	}
	return out, rows.Err()
}

func (s *Store) GetTemplateByName(ctx context.Context, name string) (*MessageTemplate, error) {
	var (
		t       MessageTemplate
		desc    sql.NullString
		created FlexTime
		updated FlexTime
	)
	err := s.QueryRow(ctx,
		`SELECT id, name, description, content, created_at, updated_at FROM webhook_templates WHERE name = ?`,
		name).Scan(&t.ID, &t.Name, &desc, &t.Content, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if desc.Valid {
		v := desc.String
		t.Description = &v
	}
	t.CreatedAt = created.Time
	t.UpdatedAt = updated.Time
	return &t, nil
}

func (s *Store) CreateTemplate(ctx context.Context, t *MessageTemplate) error {
	now := NowUTC()
	id, err := s.InsertAndGetID(ctx,
		`INSERT INTO webhook_templates (name, description, content, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
		t.Name, t.Description, t.Content, now, now)
	if err != nil {
		if IsUniqueViolation(err) {
			return ErrConflict
		}
		return err
	}
	t.ID = id
	t.CreatedAt = now.Time
	t.UpdatedAt = now.Time
	return nil
}

func (s *Store) UpdateTemplate(ctx context.Context, oldName string, t *MessageTemplate) error {
	now := NowUTC()
	res, err := s.Exec(ctx,
		`UPDATE webhook_templates SET name = ?, description = ?, content = ?, updated_at = ? WHERE name = ?`,
		t.Name, t.Description, t.Content, now, oldName)
	if err != nil {
		if IsUniqueViolation(err) {
			return ErrConflict
		}
		return err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return ErrNotFound
	}
	t.UpdatedAt = now.Time
	return nil
}

func (s *Store) DeleteTemplate(ctx context.Context, name string) error {
	res, err := s.Exec(ctx, `DELETE FROM webhook_templates WHERE name = ?`, name)
	if err != nil {
		return err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}
