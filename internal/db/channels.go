package db

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

func (s *Store) scanChannel(scanner interface{ Scan(dest ...any) error }) (*NotificationChannel, error) {
	var (
		c          NotificationChannel
		enabledAny any
		enabledFB  FlexBool
		created    FlexTime
		updated    FlexTime
	)
	if err := scanner.Scan(&c.ID, &c.Name, &c.Kind, &enabledAny, &c.WebhookURL, &c.Secret, &c.ExtraJSON, &c.WorkspaceID, &created, &updated); err != nil {
		return nil, err
	}
	if strings.TrimSpace(c.WorkspaceID) == "" {
		c.WorkspaceID = "default"
	}
	_ = enabledFB.Scan(enabledAny)
	c.Enabled = bool(enabledFB)
	if c.WebhookURL != "" {
		if dec, err := s.decryptSecret(c.WebhookURL); err == nil {
			c.WebhookURL = dec
		}
	}
	if c.Secret != "" {
		if dec, err := s.decryptSecret(c.Secret); err == nil {
			c.Secret = dec
		}
		c.HasSecret = c.Secret != ""
	}
	c.CreatedAt = created.Time
	c.UpdatedAt = updated.Time
	return &c, nil
}

const channelSelectCols = `SELECT id, name, kind, enabled, webhook_url, secret, extra_json, workspace_id, created_at, updated_at FROM yn_notification_channels`

func (s *Store) ListNotificationChannels(ctx context.Context) ([]NotificationChannel, error) {
	rows, err := s.Query(ctx, channelSelectCols+` ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []NotificationChannel
	for rows.Next() {
		c, err := s.scanChannel(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *c)
	}
	if out == nil {
		out = []NotificationChannel{}
	}
	return out, rows.Err()
}

func (s *Store) GetNotificationChannel(ctx context.Context, id string) (*NotificationChannel, error) {
	c, err := s.scanChannel(s.QueryRow(ctx, channelSelectCols+` WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return c, err
}

func (s *Store) CreateNotificationChannel(ctx context.Context, c *NotificationChannel) error {
	return s.insertNotificationChannel(ctx, c, s.Exec)
}

func (s *Store) insertNotificationChannel(ctx context.Context, c *NotificationChannel, insert insertFunc) error {
	if strings.TrimSpace(c.ID) == "" {
		c.ID = newID("ch")
	}
	if strings.TrimSpace(c.ExtraJSON) == "" {
		c.ExtraJSON = "{}"
	}
	c.WorkspaceID = strings.TrimSpace(c.WorkspaceID)
	if c.WorkspaceID == "" {
		c.WorkspaceID = "default"
	}
	encURL, err := s.encryptSecret(c.WebhookURL)
	if err != nil {
		return err
	}
	encSec, err := s.encryptSecret(c.Secret)
	if err != nil {
		return err
	}
	now := NowUTC()
	_, err = insert(ctx, `INSERT INTO yn_notification_channels
		(id, name, kind, enabled, webhook_url, secret, extra_json, workspace_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.ID, strings.TrimSpace(c.Name), strings.TrimSpace(c.Kind), FlexBool(c.Enabled), encURL, encSec, c.ExtraJSON, c.WorkspaceID, now, now)
	if err != nil {
		if IsUniqueViolation(err) {
			return ErrConflict
		}
		return err
	}
	c.HasSecret = c.Secret != ""
	c.CreatedAt = now.Time
	c.UpdatedAt = now.Time
	return nil
}

func (s *Store) UpdateNotificationChannel(ctx context.Context, c *NotificationChannel) error {
	if strings.TrimSpace(c.ExtraJSON) == "" {
		c.ExtraJSON = "{}"
	}
	c.WorkspaceID = strings.TrimSpace(c.WorkspaceID)
	if c.WorkspaceID == "" {
		c.WorkspaceID = "default"
	}
	encURL, err := s.encryptSecret(c.WebhookURL)
	if err != nil {
		return err
	}
	encSec, err := s.encryptSecret(c.Secret)
	if err != nil {
		return err
	}
	now := NowUTC()
	res, err := s.Exec(ctx, `UPDATE yn_notification_channels SET
		name = ?, kind = ?, enabled = ?, webhook_url = ?, secret = ?, extra_json = ?, workspace_id = ?, updated_at = ?
		WHERE id = ?`,
		strings.TrimSpace(c.Name), strings.TrimSpace(c.Kind), FlexBool(c.Enabled), encURL, encSec, c.ExtraJSON, c.WorkspaceID, now, c.ID)
	if err != nil {
		return err
	}
	if aff, _ := res.RowsAffected(); aff == 0 {
		return ErrNotFound
	}
	c.HasSecret = c.Secret != ""
	c.UpdatedAt = now.Time
	return nil
}

func (s *Store) DeleteNotificationChannel(ctx context.Context, id string) error {
	res, err := s.Exec(ctx, `DELETE FROM yn_notification_channels WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if aff, _ := res.RowsAffected(); aff == 0 {
		return ErrNotFound
	}
	return nil
}
