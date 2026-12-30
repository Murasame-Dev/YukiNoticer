package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

func (s *Store) routeSelectSQL() string {
	return fmt.Sprintf(`SELECT
		r.id, r.code, r.name, r.path, r.token, r.verify_token, r.users, r.%s,
		r.domains, r.dmview, r.ratelimit, r.template, r.allowed_templates, r.force_template,
		r.send_as_image, r.image_style, r.total_calls, r.failed_calls, r.created_at, r.updated_at,
		e.enabled, e.description, e.tags, e.onebot_conn_ids, e.extra_channel_ids, e.workspace_id, e.hmac_secret
		FROM webhook_routes r
		LEFT JOIN yn_route_extensions e ON e.route_code = r.code`, s.quoteIdent("groups"))
}

func (s *Store) scanRoute(scanner interface{ Scan(dest ...any) error }) (*Route, error) {
	var (
		r               Route
		name            sql.NullString
		verifyToken     sql.NullString
		usersRaw        sql.NullString
		groupsRaw       sql.NullString
		domainsRaw      sql.NullString
		rateLimit       sql.NullString
		template        sql.NullString
		allowedRaw      sql.NullString
		forceTpl        sql.NullString
		imageStyle      sql.NullString
		createdAt       FlexTime
		updatedAt       FlexTime
		extDesc         sql.NullString
		extTags         sql.NullString
		extConnIDs      sql.NullString
		extChannelIDs   sql.NullString
		extWorkspaceID  sql.NullString
		extHMACSecret   sql.NullString
		dmviewFB        FlexBool
		sendImgFB       FlexBool
		extEnabledFB    FlexBool
		dmviewAny       any
		sendImgAny      any
		extEnabledAny   any
	)

	err := scanner.Scan(
		&r.ID, &r.Code, &name, &r.Path, &r.Token, &verifyToken, &usersRaw, &groupsRaw,
		&domainsRaw, &dmviewAny, &rateLimit, &template, &allowedRaw, &forceTpl,
		&sendImgAny, &imageStyle, &r.TotalCalls, &r.FailedCalls, &createdAt, &updatedAt,
		&extEnabledAny, &extDesc, &extTags, &extConnIDs, &extChannelIDs, &extWorkspaceID, &extHMACSecret,
	)
	if err != nil {
		return nil, err
	}

	if name.Valid {
		v := name.String
		r.Name = &v
	}
	r.VerifyToken = "join"
	if verifyToken.Valid && strings.TrimSpace(verifyToken.String) != "" {
		r.VerifyToken = strings.TrimSpace(verifyToken.String)
	}
	r.Users = decodeStringSlice(usersRaw.String)
	r.Groups = decodeStringSlice(groupsRaw.String)
	r.Domains = decodeStringSlice(domainsRaw.String)

	if dmviewAny == nil {
		r.DMView = true
	} else {
		_ = dmviewFB.Scan(dmviewAny)
		r.DMView = bool(dmviewFB)
	}
	if rateLimit.Valid && strings.TrimSpace(rateLimit.String) != "" {
		v := strings.TrimSpace(rateLimit.String)
		r.RateLimit = &v
	}
	if template.Valid && template.String != "" {
		v := template.String
		r.Template = &v
	}
	r.AllowedTemplates = decodeStringSlice(allowedRaw.String)
	r.ForceTemplate = forceTpl.Valid && strings.EqualFold(strings.TrimSpace(forceTpl.String), "true")
	if sendImgAny != nil {
		_ = sendImgFB.Scan(sendImgAny)
		r.SendAsImage = bool(sendImgFB)
	}
	r.ImageStyle = "mac-light"
	if imageStyle.Valid && strings.TrimSpace(imageStyle.String) != "" {
		r.ImageStyle = strings.TrimSpace(imageStyle.String)
	}
	r.CreatedAt = createdAt.Time
	r.UpdatedAt = updatedAt.Time

	if extEnabledAny == nil {
		r.Enabled = true
	} else {
		_ = extEnabledFB.Scan(extEnabledAny)
		r.Enabled = bool(extEnabledFB)
	}
	if extDesc.Valid {
		r.Description = extDesc.String
	}
	r.Tags = decodeStringSlice(extTags.String)
	r.OneBotConnIDs = decodeStringSlice(extConnIDs.String)
	r.ExtraChannelIDs = decodeStringSlice(extChannelIDs.String)
	if extWorkspaceID.Valid {
		r.WorkspaceID = extWorkspaceID.String
	}
	if extHMACSecret.Valid && extHMACSecret.String != "" {
		if dec, err := s.decryptSecret(extHMACSecret.String); err == nil {
			r.HMACSecret = dec
		}
		r.HasHMACSecret = r.HMACSecret != ""
	}

	return &r, nil
}

func decodeStringSlice(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return []string{}
	}
	var out []string
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return []string{}
	}
	if out == nil {
		return []string{}
	}
	return out
}

func encodeStringSlice(items []string) string {
	if items == nil {
		items = []string{}
	}
	b, err := json.Marshal(items)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func (s *Store) ListRoutes(ctx context.Context, workspaceID string) ([]Route, error) {
	q := s.routeSelectSQL()
	args := []any{}
	if strings.TrimSpace(workspaceID) != "" {
		if workspaceID == "default" {
			q += " WHERE (e.workspace_id = ? OR e.workspace_id IS NULL OR e.workspace_id = '')"
		} else {
			q += " WHERE e.workspace_id = ?"
		}
		args = append(args, strings.TrimSpace(workspaceID))
	}
	q += " ORDER BY r.id ASC"

	rows, err := s.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Route
	for rows.Next() {
		r, err := s.scanRoute(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	if out == nil {
		out = []Route{}
	}
	return out, rows.Err()
}

func (s *Store) GetRouteByCode(ctx context.Context, code string) (*Route, error) {
	q := s.routeSelectSQL() + " WHERE r.code = ?"
	r, err := s.scanRoute(s.QueryRow(ctx, q, code))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return r, err
}

func (s *Store) GetRouteByPath(ctx context.Context, path string) (*Route, error) {
	q := s.routeSelectSQL() + " WHERE r.path = ?"
	r, err := s.scanRoute(s.QueryRow(ctx, q, path))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return r, err
}

func (s *Store) CreateRoute(ctx context.Context, r *Route) error {
	now := NowUTC()
	if r.VerifyToken == "" {
		r.VerifyToken = "join"
	}
	if r.ImageStyle == "" {
		r.ImageStyle = "mac-light"
	}
	var forceStr *string
	if r.ForceTemplate {
		v := "true"
		forceStr = &v
	} else {
		v := "false"
		forceStr = &v
	}

	q := fmt.Sprintf(`INSERT INTO webhook_routes
		(code, name, path, token, verify_token, users, %s, domains, dmview, ratelimit, template,
		 allowed_templates, force_template, send_as_image, image_style, total_calls, failed_calls, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, s.quoteIdent("groups"))

	id, err := s.InsertAndGetID(ctx, q,
		r.Code, r.Name, r.Path, r.Token, r.VerifyToken,
		encodeStringSlice(r.Users), encodeStringSlice(r.Groups), encodeStringSlice(r.Domains),
		FlexBool(r.DMView), r.RateLimit, r.Template,
		encodeStringSlice(r.AllowedTemplates), forceStr,
		FlexBool(r.SendAsImage), r.ImageStyle, 0, 0, now, now,
	)
	if err != nil {
		if IsUniqueViolation(err) {
			return ErrConflict
		}
		return err
	}
	r.ID = id
	r.CreatedAt = now.Time
	r.UpdatedAt = now.Time

	r.HasHMACSecret = r.HMACSecret != ""
	return s.upsertRouteExtension(ctx, r.Code, r.Enabled, r.Description, r.Tags, r.OneBotConnIDs, r.ExtraChannelIDs, r.WorkspaceID, r.HMACSecret)
}

func (s *Store) UpdateRoute(ctx context.Context, oldCode string, r *Route) error {
	now := NowUTC()
	var forceStr string
	if r.ForceTemplate {
		forceStr = "true"
	} else {
		forceStr = "false"
	}

	q := fmt.Sprintf(`UPDATE webhook_routes SET
		code = ?, name = ?, path = ?, token = ?, verify_token = ?, users = ?, %s = ?,
		domains = ?, dmview = ?, ratelimit = ?, template = ?, allowed_templates = ?,
		force_template = ?, send_as_image = ?, image_style = ?, updated_at = ?
		WHERE code = ?`, s.quoteIdent("groups"))

	res, err := s.Exec(ctx, q,
		r.Code, r.Name, r.Path, r.Token, r.VerifyToken,
		encodeStringSlice(r.Users), encodeStringSlice(r.Groups), encodeStringSlice(r.Domains),
		FlexBool(r.DMView), r.RateLimit, r.Template,
		encodeStringSlice(r.AllowedTemplates), forceStr,
		FlexBool(r.SendAsImage), r.ImageStyle, now, oldCode,
	)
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
	if oldCode != r.Code {
		_, _ = s.Exec(ctx, `UPDATE yn_route_extensions SET route_code = ? WHERE route_code = ?`, r.Code, oldCode)
	}
	r.HasHMACSecret = r.HMACSecret != ""
	return s.upsertRouteExtension(ctx, r.Code, r.Enabled, r.Description, r.Tags, r.OneBotConnIDs, r.ExtraChannelIDs, r.WorkspaceID, r.HMACSecret)
}

func (s *Store) upsertRouteExtension(ctx context.Context, code string, enabled bool, desc string, tags, connIDs, channelIDs []string, workspaceID, hmacSecret string) error {
	now := NowUTC()
	var descPtr *string
	if strings.TrimSpace(desc) != "" {
		d := desc
		descPtr = &d
	}
	encHMAC, err := s.encryptSecret(hmacSecret)
	if err != nil {
		return err
	}
	switch s.Dialect {
	case DialectMySQL:
		_, err := s.Exec(ctx, `INSERT INTO yn_route_extensions
			(route_code, enabled, description, tags, onebot_conn_ids, extra_channel_ids, workspace_id, hmac_secret, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON DUPLICATE KEY UPDATE
				enabled = VALUES(enabled),
				description = VALUES(description),
				tags = VALUES(tags),
				onebot_conn_ids = VALUES(onebot_conn_ids),
				extra_channel_ids = VALUES(extra_channel_ids),
				workspace_id = VALUES(workspace_id),
				hmac_secret = VALUES(hmac_secret),
				updated_at = VALUES(updated_at)`,
			code, FlexBool(enabled), descPtr, encodeStringSlice(tags), encodeStringSlice(connIDs), encodeStringSlice(channelIDs), workspaceID, encHMAC, now)
		return err
	default:
		_, err := s.Exec(ctx, `INSERT INTO yn_route_extensions
			(route_code, enabled, description, tags, onebot_conn_ids, extra_channel_ids, workspace_id, hmac_secret, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(route_code) DO UPDATE SET
				enabled = excluded.enabled,
				description = excluded.description,
				tags = excluded.tags,
				onebot_conn_ids = excluded.onebot_conn_ids,
				extra_channel_ids = excluded.extra_channel_ids,
				workspace_id = excluded.workspace_id,
				hmac_secret = excluded.hmac_secret,
				updated_at = excluded.updated_at`,
			code, FlexBool(enabled), descPtr, encodeStringSlice(tags), encodeStringSlice(connIDs), encodeStringSlice(channelIDs), workspaceID, encHMAC, now)
		return err
	}
}

func (s *Store) DeleteRoute(ctx context.Context, code string) error {
	res, err := s.Exec(ctx, `DELETE FROM webhook_routes WHERE code = ?`, code)
	if err != nil {
		return err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return ErrNotFound
	}
	_, _ = s.Exec(ctx, `DELETE FROM yn_route_extensions WHERE route_code = ?`, code)
	return nil
}

func (s *Store) IncrementRouteCalls(ctx context.Context, code string, totalDelta, failedDelta int64) error {
	now := NowUTC()
	_, err := s.Exec(ctx,
		`UPDATE webhook_routes SET total_calls = total_calls + ?, failed_calls = failed_calls + ?, updated_at = ? WHERE code = ?`,
		totalDelta, failedDelta, now, code)
	return err
}
