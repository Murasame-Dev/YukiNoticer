package db

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

func (s *Store) CountWorkspaces(ctx context.Context) (int64, error) {
	var n int64
	err := s.QueryRow(ctx, `SELECT COUNT(*) FROM yn_workspaces`).Scan(&n)
	return n, err
}

func (s *Store) ListWorkspaces(ctx context.Context) ([]Workspace, error) {
	rows, err := s.Query(ctx, `SELECT id, name, description, is_default, created_at FROM yn_workspaces ORDER BY is_default DESC, created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Workspace
	for rows.Next() {
		var (
			w       Workspace
			defAny  any
			defFB   FlexBool
			created FlexTime
		)
		if err := rows.Scan(&w.ID, &w.Name, &w.Description, &defAny, &created); err != nil {
			return nil, err
		}
		_ = defFB.Scan(defAny)
		w.IsDefault = bool(defFB)
		w.CreatedAt = created.Time
		out = append(out, w)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Count routes, OneBot connections, and external notification channels per workspace
	counts := make(map[string]int64)
	if routes, err := s.ListRoutes(ctx, ""); err == nil {
		for _, r := range routes {
			wsID := strings.TrimSpace(r.WorkspaceID)
			if wsID == "" {
				wsID = "default"
			}
			counts[wsID]++
		}
	}
	if conns, err := s.ListOneBotConnections(ctx); err == nil {
		for _, c := range conns {
			wsID := strings.TrimSpace(c.WorkspaceID)
			if wsID == "" {
				wsID = "default"
			}
			counts[wsID]++
		}
	}
	if channels, err := s.ListNotificationChannels(ctx); err == nil {
		for _, ch := range channels {
			wsID := strings.TrimSpace(ch.WorkspaceID)
			if wsID == "" {
				wsID = "default"
			}
			counts[wsID]++
		}
	}
	for i := range out {
		out[i].ItemCount = counts[out[i].ID]
	}

	if out == nil {
		out = []Workspace{}
	}
	return out, nil
}

func (s *Store) CreateWorkspace(ctx context.Context, w *Workspace) error {
	if strings.TrimSpace(w.ID) == "" {
		w.ID = newID("ws")
	}
	if w.IsDefault {
		_, _ = s.Exec(ctx, `UPDATE yn_workspaces SET is_default = ?`, FlexBool(false))
	}
	now := NowUTC()
	_, err := s.Exec(ctx, `INSERT INTO yn_workspaces (id, name, description, is_default, created_at) VALUES (?, ?, ?, ?, ?)`,
		w.ID, w.Name, w.Description, FlexBool(w.IsDefault), now)
	if err != nil {
		if IsUniqueViolation(err) {
			return ErrConflict
		}
		return err
	}
	w.CreatedAt = now.Time
	return nil
}

func (s *Store) UpdateWorkspace(ctx context.Context, id, name, description string, isDefault *bool) (*Workspace, error) {
	if isDefault != nil && *isDefault {
		_, _ = s.Exec(ctx, `UPDATE yn_workspaces SET is_default = ?`, FlexBool(false))
	}
	var curName, curDesc string
	var defAny any
	var defFB FlexBool
	var created FlexTime
	err := s.QueryRow(ctx, `SELECT name, description, is_default, created_at FROM yn_workspaces WHERE id = ?`, id).
		Scan(&curName, &curDesc, &defAny, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	_ = defFB.Scan(defAny)
	nextDefault := bool(defFB)
	if isDefault != nil {
		nextDefault = *isDefault
	}
	if strings.TrimSpace(name) != "" {
		curName = strings.TrimSpace(name)
	}
	curDesc = description
	_, err = s.Exec(ctx, `UPDATE yn_workspaces SET name = ?, description = ?, is_default = ? WHERE id = ?`,
		curName, curDesc, FlexBool(nextDefault), id)
	if err != nil {
		return nil, err
	}
	return &Workspace{ID: id, Name: curName, Description: curDesc, IsDefault: nextDefault, CreatedAt: created.Time}, nil
}

func (s *Store) DeleteWorkspace(ctx context.Context, id string) error {
	if id == "default" {
		return errors.New("cannot delete default workspace")
	}
	res, err := s.Exec(ctx, `DELETE FROM yn_workspaces WHERE id = ?`, id)
	if err != nil {
		return err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return ErrNotFound
	}
	_, _ = s.Exec(ctx, `UPDATE yn_route_extensions SET workspace_id = 'default' WHERE workspace_id = ?`, id)
	_, _ = s.Exec(ctx, `UPDATE yn_onebot_connections SET workspace_id = 'default' WHERE workspace_id = ?`, id)
	_, _ = s.Exec(ctx, `UPDATE yn_notification_channels SET workspace_id = 'default' WHERE workspace_id = ?`, id)
	return nil
}
