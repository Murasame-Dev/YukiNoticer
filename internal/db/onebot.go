package db

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

func (s *Store) scanOneBotConn(scanner interface{ Scan(dest ...any) error }) (*OneBotConnection, error) {
	var (
		c          OneBotConnection
		enabledAny any
		defAny     any
		enabledFB  FlexBool
		defFB      FlexBool
		created    FlexTime
		updated    FlexTime
	)
	err := scanner.Scan(&c.ID, &c.Name, &c.Mode, &enabledAny, &c.Endpoint, &c.AccessToken,
		&c.Secret, &c.SelfID, &c.HeartbeatInterval, &c.ReconnectInterval, &defAny, &c.WorkspaceID, &created, &updated)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(c.WorkspaceID) == "" {
		c.WorkspaceID = "default"
	}
	if c.AccessToken != "" {
		if dec, err := s.decryptSecret(c.AccessToken); err == nil {
			c.AccessToken = dec
		}
	}
	if c.Secret != "" {
		if dec, err := s.decryptSecret(c.Secret); err == nil {
			c.Secret = dec
		}
	}
	_ = enabledFB.Scan(enabledAny)
	_ = defFB.Scan(defAny)
	c.Enabled = bool(enabledFB)
	c.IsDefault = bool(defFB)
	c.CreatedAt = created.Time
	c.UpdatedAt = updated.Time
	return &c, nil
}

const onebotSelectCols = `SELECT id, name, mode, enabled, endpoint, access_token, secret, self_id, heartbeat_interval, reconnect_interval, is_default, workspace_id, created_at, updated_at FROM yn_onebot_connections`

func (s *Store) ListOneBotConnections(ctx context.Context) ([]OneBotConnection, error) {
	rows, err := s.Query(ctx, onebotSelectCols+` ORDER BY is_default DESC, created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []OneBotConnection
	for rows.Next() {
		c, err := s.scanOneBotConn(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *c)
	}
	if out == nil {
		out = []OneBotConnection{}
	}
	return out, rows.Err()
}

func (s *Store) GetOneBotConnection(ctx context.Context, id string) (*OneBotConnection, error) {
	c, err := s.scanOneBotConn(s.QueryRow(ctx, onebotSelectCols+` WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return c, err
}

func (s *Store) CreateOneBotConnection(ctx context.Context, c *OneBotConnection) error {
	if c.IsDefault {
		_, _ = s.Exec(ctx, `UPDATE yn_onebot_connections SET is_default = ?`, FlexBool(false))
	}
	return s.insertOneBotConnection(ctx, c, s.Exec)
}

func (s *Store) insertOneBotConnection(ctx context.Context, c *OneBotConnection, insert insertFunc) error {
	if strings.TrimSpace(c.ID) == "" {
		c.ID = newID("ob")
	}
	if c.HeartbeatInterval <= 0 {
		c.HeartbeatInterval = 30
	}
	if c.ReconnectInterval <= 0 {
		c.ReconnectInterval = 5
	}
	c.WorkspaceID = strings.TrimSpace(c.WorkspaceID)
	if c.WorkspaceID == "" {
		c.WorkspaceID = "default"
	}
	encToken, err := s.encryptSecret(c.AccessToken)
	if err != nil {
		return err
	}
	encSecret, err := s.encryptSecret(c.Secret)
	if err != nil {
		return err
	}
	now := NowUTC()
	_, err = insert(ctx, `INSERT INTO yn_onebot_connections
		(id, name, mode, enabled, endpoint, access_token, secret, self_id, heartbeat_interval, reconnect_interval, is_default, workspace_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.ID, c.Name, c.Mode, FlexBool(c.Enabled), c.Endpoint, encToken, encSecret,
		c.SelfID, c.HeartbeatInterval, c.ReconnectInterval, FlexBool(c.IsDefault), c.WorkspaceID, now, now)
	if err != nil {
		if IsUniqueViolation(err) {
			return ErrConflict
		}
		return err
	}
	c.CreatedAt = now.Time
	c.UpdatedAt = now.Time
	return nil
}

func (s *Store) UpdateOneBotConnection(ctx context.Context, c *OneBotConnection) error {
	if c.HeartbeatInterval <= 0 {
		c.HeartbeatInterval = 30
	}
	if c.ReconnectInterval <= 0 {
		c.ReconnectInterval = 5
	}
	c.WorkspaceID = strings.TrimSpace(c.WorkspaceID)
	if c.WorkspaceID == "" {
		c.WorkspaceID = "default"
	}
	if c.IsDefault {
		_, _ = s.Exec(ctx, `UPDATE yn_onebot_connections SET is_default = ? WHERE id <> ?`, FlexBool(false), c.ID)
	}
	encToken, err := s.encryptSecret(c.AccessToken)
	if err != nil {
		return err
	}
	encSecret, err := s.encryptSecret(c.Secret)
	if err != nil {
		return err
	}
	now := NowUTC()
	res, err := s.Exec(ctx, `UPDATE yn_onebot_connections SET
		name = ?, mode = ?, enabled = ?, endpoint = ?, access_token = ?, secret = ?,
		self_id = ?, heartbeat_interval = ?, reconnect_interval = ?, is_default = ?, workspace_id = ?, updated_at = ?
		WHERE id = ?`,
		c.Name, c.Mode, FlexBool(c.Enabled), c.Endpoint, encToken, encSecret,
		c.SelfID, c.HeartbeatInterval, c.ReconnectInterval, FlexBool(c.IsDefault), c.WorkspaceID, now, c.ID)
	if err != nil {
		return err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return ErrNotFound
	}
	c.UpdatedAt = now.Time
	return nil
}

func (s *Store) DeleteOneBotConnection(ctx context.Context, id string) error {
	res, err := s.Exec(ctx, `DELETE FROM yn_onebot_connections WHERE id = ?`, id)
	if err != nil {
		return err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}
