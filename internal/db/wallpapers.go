package db

import (
	"context"
	"database/sql"
	"strings"
)

func (s *Store) CountWallpapers(ctx context.Context) (int64, error) {
	var n int64
	err := s.QueryRow(ctx, `SELECT COUNT(*) FROM yn_wallpapers`).Scan(&n)
	return n, err
}

func (s *Store) ListWallpapers(ctx context.Context) ([]Wallpaper, error) {
	rows, err := s.Query(ctx, `SELECT id, label, source, url, filename, sort_order, created_at FROM yn_wallpapers ORDER BY sort_order ASC, created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Wallpaper
	for rows.Next() {
		var (
			w       Wallpaper
			fn      sql.NullString
			created FlexTime
		)
		if err := rows.Scan(&w.ID, &w.Label, &w.Source, &w.URL, &fn, &w.SortOrder, &created); err != nil {
			return nil, err
		}
		if fn.Valid {
			v := fn.String
			w.Filename = &v
		}
		w.Builtin = w.Source == "builtin"
		w.CreatedAt = created.Time
		out = append(out, w)
	}
	if out == nil {
		out = []Wallpaper{}
	}
	return out, rows.Err()
}

func (s *Store) ReplaceWallpapers(ctx context.Context, items []Wallpaper) error {
	if _, err := s.Exec(ctx, `DELETE FROM yn_wallpapers`); err != nil {
		return err
	}
	now := NowUTC()
	for i, it := range items {
		id := strings.TrimSpace(it.ID)
		if id == "" {
			id = newID("wp")
		}
		src := strings.TrimSpace(it.Source)
		if src != "builtin" && src != "upload" && src != "url" {
			if it.Builtin {
				src = "builtin"
			} else {
				src = "url"
			}
		}
		_, err := s.Exec(ctx, `INSERT INTO yn_wallpapers (id, label, source, url, filename, sort_order, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			id, it.Label, src, it.URL, it.Filename, i, now)
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) AddWallpaper(ctx context.Context, w *Wallpaper) error {
	if strings.TrimSpace(w.ID) == "" {
		w.ID = newID("wp")
	}
	var maxSort int
	_ = s.QueryRow(ctx, `SELECT COALESCE(MAX(sort_order), -1) FROM yn_wallpapers`).Scan(&maxSort)
	w.SortOrder = maxSort + 1
	now := NowUTC()
	_, err := s.Exec(ctx, `INSERT INTO yn_wallpapers (id, label, source, url, filename, sort_order, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		w.ID, w.Label, w.Source, w.URL, w.Filename, w.SortOrder, now)
	if err != nil {
		return err
	}
	w.CreatedAt = now.Time
	w.Builtin = w.Source == "builtin"
	return nil
}

func (s *Store) ResetWallpapers(ctx context.Context) ([]Wallpaper, error) {
	def := []Wallpaper{
		{
			ID:        "default",
			Label:     "Default Wallpaper",
			Source:    "builtin",
			URL:       "/wallpapers/default-auth.jpg",
			SortOrder: 0,
			Builtin:   true,
		},
	}
	if err := s.ReplaceWallpapers(ctx, def); err != nil {
		return nil, err
	}
	return s.ListWallpapers(ctx)
}
