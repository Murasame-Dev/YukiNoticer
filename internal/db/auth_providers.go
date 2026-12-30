package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// Passkey credentials

func (s *Store) scanPasskey(scanner interface{ Scan(dest ...any) error }) (*PasskeyCredential, error) {
	var (
		c             PasskeyCredential
		backedUpAny   any
		backedUpFB    FlexBool
		transportsRaw string
		created       FlexTime
		lastUsed      FlexTime
	)
	if err := scanner.Scan(
		&c.ID, &c.UserID, &c.Name, &c.AAGUID, &c.DeviceType,
		&backedUpAny, &transportsRaw, &c.SignCount, &c.CredentialJSON,
		&created, &lastUsed,
	); err != nil {
		return nil, err
	}
	_ = backedUpFB.Scan(backedUpAny)
	c.BackedUp = bool(backedUpFB)
	_ = json.Unmarshal([]byte(transportsRaw), &c.Transports)
	if c.Transports == nil {
		c.Transports = []string{}
	}
	c.CreatedAt = created.Time
	if !lastUsed.Time.IsZero() {
		t := lastUsed.Time
		c.LastUsedAt = &t
	}
	return &c, nil
}

const passkeySelectCols = `SELECT id, user_id, name, aaguid, device_type, backed_up, transports, sign_count, credential_json, created_at, last_used_at FROM yn_passkey_credentials`

func (s *Store) ListPasskeysByUser(ctx context.Context, userID string) ([]PasskeyCredential, error) {
	rows, err := s.Query(ctx, passkeySelectCols+` WHERE user_id = ? ORDER BY created_at ASC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PasskeyCredential
	for rows.Next() {
		c, err := s.scanPasskey(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *c)
	}
	if out == nil {
		out = []PasskeyCredential{}
	}
	return out, rows.Err()
}

func (s *Store) GetPasskeyByID(ctx context.Context, id string) (*PasskeyCredential, error) {
	c, err := s.scanPasskey(s.QueryRow(ctx, passkeySelectCols+` WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return c, err
}

func (s *Store) CreatePasskey(ctx context.Context, c *PasskeyCredential) error {
	trJSON, _ := json.Marshal(c.Transports)
	if len(c.Transports) == 0 {
		trJSON = []byte("[]")
	}
	now := NowUTC()
	_, err := s.Exec(ctx, `INSERT INTO yn_passkey_credentials
		(id, user_id, name, aaguid, device_type, backed_up, transports, sign_count, credential_json, created_at, last_used_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.ID, c.UserID, strings.TrimSpace(c.Name), c.AAGUID, c.DeviceType,
		FlexBool(c.BackedUp), string(trJSON), c.SignCount, c.CredentialJSON, now, nil)
	if err != nil {
		if IsUniqueViolation(err) {
			return ErrConflict
		}
		return err
	}
	c.CreatedAt = now.Time
	return nil
}

func (s *Store) RenamePasskey(ctx context.Context, id, userID, name string) (*PasskeyCredential, error) {
	res, err := s.Exec(ctx, `UPDATE yn_passkey_credentials SET name = ? WHERE id = ? AND user_id = ?`,
		strings.TrimSpace(name), id, userID)
	if err != nil {
		return nil, err
	}
	if aff, _ := res.RowsAffected(); aff == 0 {
		return nil, ErrNotFound
	}
	return s.GetPasskeyByID(ctx, id)
}

func (s *Store) UpdatePasskeyUsage(ctx context.Context, id string, signCount uint32, backedUp bool) error {
	now := FlexTime{Time: time.Now().UTC()}
	_, err := s.Exec(ctx, `UPDATE yn_passkey_credentials SET sign_count = ?, backed_up = ?, last_used_at = ? WHERE id = ?`,
		signCount, FlexBool(backedUp), now, id)
	return err
}

func (s *Store) DeletePasskey(ctx context.Context, id, userID string) error {
	res, err := s.Exec(ctx, `DELETE FROM yn_passkey_credentials WHERE id = ? AND user_id = ?`, id, userID)
	if err != nil {
		return err
	}
	if aff, _ := res.RowsAffected(); aff == 0 {
		return ErrNotFound
	}
	return nil
}

// OAuth providers

func (s *Store) scanOAuthProvider(scanner interface{ Scan(dest ...any) error }) (*OAuthProvider, error) {
	var (
		p          OAuthProvider
		enabledAny any
		enabledFB  FlexBool
		signupAny  any
		signupFB   FlexBool
		linkAny    any
		linkFB     FlexBool
		scopesRaw  string
		created    FlexTime
		updated    FlexTime
	)
	if err := scanner.Scan(
		&p.ID, &p.Name, &p.Kind, &enabledAny,
		&p.ClientID, &p.ClientSecret,
		&p.IssuerURL, &p.AuthURL, &p.TokenURL, &p.UserInfoURL, &p.RedirectURL,
		&scopesRaw, &p.UsernameClaim, &p.EmailClaim,
		&signupAny, &linkAny, &p.DefaultRole,
		&created, &updated,
	); err != nil {
		return nil, err
	}
	_ = enabledFB.Scan(enabledAny)
	_ = signupFB.Scan(signupAny)
	_ = linkFB.Scan(linkAny)
	p.Enabled = bool(enabledFB)
	p.AllowSignup = bool(signupFB)
	p.AutoLinkByEmail = bool(linkFB)
	_ = json.Unmarshal([]byte(scopesRaw), &p.Scopes)
	if p.Scopes == nil {
		p.Scopes = []string{}
	}
	if p.ClientSecret != "" {
		if dec, err := s.decryptSecret(p.ClientSecret); err == nil {
			p.ClientSecret = dec
		}
		p.HasClientSecret = p.ClientSecret != ""
	}
	p.CreatedAt = created.Time
	p.UpdatedAt = updated.Time
	return &p, nil
}

const oauthProviderSelectCols = `SELECT id, name, kind, enabled, client_id, client_secret, issuer_url, auth_url, token_url, userinfo_url, redirect_url, scopes, username_claim, email_claim, allow_signup, auto_link_by_email, default_role, created_at, updated_at FROM yn_oauth_providers`

func (s *Store) ListOAuthProviders(ctx context.Context) ([]OAuthProvider, error) {
	rows, err := s.Query(ctx, oauthProviderSelectCols+` ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []OAuthProvider
	for rows.Next() {
		p, err := s.scanOAuthProvider(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	if out == nil {
		out = []OAuthProvider{}
	}
	return out, rows.Err()
}

func (s *Store) ListEnabledOAuthProviders(ctx context.Context) ([]OAuthProvider, error) {
	all, err := s.ListOAuthProviders(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]OAuthProvider, 0, len(all))
	for _, p := range all {
		if p.Enabled && strings.TrimSpace(p.ClientID) != "" {
			out = append(out, p)
		}
	}
	return out, nil
}

func (s *Store) GetOAuthProvider(ctx context.Context, id string) (*OAuthProvider, error) {
	p, err := s.scanOAuthProvider(s.QueryRow(ctx, oauthProviderSelectCols+` WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return p, err
}

func (s *Store) CreateOAuthProvider(ctx context.Context, p *OAuthProvider) error {
	return s.insertOAuthProvider(ctx, p, s.Exec)
}

func (s *Store) insertOAuthProvider(ctx context.Context, p *OAuthProvider, insert insertFunc) error {
	if strings.TrimSpace(p.ID) == "" {
		p.ID = slugifyID(p.Name)
	}
	if p.DefaultRole != "admin" {
		p.DefaultRole = "user"
	}
	scopesJSON, _ := json.Marshal(p.Scopes)
	if len(p.Scopes) == 0 {
		scopesJSON = []byte("[]")
	}
	encSec, err := s.encryptSecret(p.ClientSecret)
	if err != nil {
		return err
	}
	now := NowUTC()
	_, err = insert(ctx, `INSERT INTO yn_oauth_providers
		(id, name, kind, enabled, client_id, client_secret, issuer_url, auth_url, token_url, userinfo_url, redirect_url, scopes, username_claim, email_claim, allow_signup, auto_link_by_email, default_role, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		strings.TrimSpace(p.ID), strings.TrimSpace(p.Name), strings.ToLower(strings.TrimSpace(p.Kind)),
		FlexBool(p.Enabled), strings.TrimSpace(p.ClientID), encSec,
		strings.TrimSpace(p.IssuerURL), strings.TrimSpace(p.AuthURL), strings.TrimSpace(p.TokenURL),
		strings.TrimSpace(p.UserInfoURL), strings.TrimSpace(p.RedirectURL),
		string(scopesJSON), strings.TrimSpace(p.UsernameClaim), strings.TrimSpace(p.EmailClaim),
		FlexBool(p.AllowSignup), FlexBool(p.AutoLinkByEmail), p.DefaultRole,
		now, now)
	if err != nil {
		if IsUniqueViolation(err) {
			return ErrConflict
		}
		return err
	}
	p.HasClientSecret = p.ClientSecret != ""
	p.CreatedAt = now.Time
	p.UpdatedAt = now.Time
	return nil
}

func (s *Store) UpdateOAuthProvider(ctx context.Context, p *OAuthProvider) error {
	if p.DefaultRole != "admin" {
		p.DefaultRole = "user"
	}
	scopesJSON, _ := json.Marshal(p.Scopes)
	if len(p.Scopes) == 0 {
		scopesJSON = []byte("[]")
	}
	encSec, err := s.encryptSecret(p.ClientSecret)
	if err != nil {
		return err
	}
	now := NowUTC()
	res, err := s.Exec(ctx, `UPDATE yn_oauth_providers SET
		name = ?, kind = ?, enabled = ?, client_id = ?, client_secret = ?,
		issuer_url = ?, auth_url = ?, token_url = ?, userinfo_url = ?, redirect_url = ?,
		scopes = ?, username_claim = ?, email_claim = ?,
		allow_signup = ?, auto_link_by_email = ?, default_role = ?, updated_at = ?
		WHERE id = ?`,
		strings.TrimSpace(p.Name), strings.ToLower(strings.TrimSpace(p.Kind)),
		FlexBool(p.Enabled), strings.TrimSpace(p.ClientID), encSec,
		strings.TrimSpace(p.IssuerURL), strings.TrimSpace(p.AuthURL), strings.TrimSpace(p.TokenURL),
		strings.TrimSpace(p.UserInfoURL), strings.TrimSpace(p.RedirectURL),
		string(scopesJSON), strings.TrimSpace(p.UsernameClaim), strings.TrimSpace(p.EmailClaim),
		FlexBool(p.AllowSignup), FlexBool(p.AutoLinkByEmail), p.DefaultRole, now, p.ID)
	if err != nil {
		return err
	}
	if aff, _ := res.RowsAffected(); aff == 0 {
		return ErrNotFound
	}
	p.HasClientSecret = p.ClientSecret != ""
	p.UpdatedAt = now.Time
	return nil
}

func (s *Store) DeleteOAuthProvider(ctx context.Context, id string) error {
	res, err := s.Exec(ctx, `DELETE FROM yn_oauth_providers WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if aff, _ := res.RowsAffected(); aff == 0 {
		return ErrNotFound
	}
	_, _ = s.Exec(ctx, `DELETE FROM yn_user_oauth_identities WHERE provider_id = ?`, id)
	return nil
}

// User OAuth identities

func (s *Store) scanOAuthIdentity(scanner interface{ Scan(dest ...any) error }) (*UserOAuthIdentity, error) {
	var (
		id      UserOAuthIdentity
		created FlexTime
		updated FlexTime
	)
	if err := scanner.Scan(&id.ID, &id.UserID, &id.ProviderID, &id.Subject, &id.Email, &id.Username, &created, &updated); err != nil {
		return nil, err
	}
	id.CreatedAt = created.Time
	id.UpdatedAt = updated.Time
	return &id, nil
}

const oauthIdentitySelectCols = `SELECT id, user_id, provider_id, subject, email, username, created_at, updated_at FROM yn_user_oauth_identities`

func (s *Store) GetOAuthIdentityByProviderSubject(ctx context.Context, providerID, subject string) (*UserOAuthIdentity, error) {
	id, err := s.scanOAuthIdentity(s.QueryRow(ctx, oauthIdentitySelectCols+` WHERE provider_id = ? AND subject = ?`, providerID, subject))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return id, err
}

func (s *Store) ListOAuthIdentitiesByUser(ctx context.Context, userID string) ([]UserOAuthIdentity, error) {
	rows, err := s.Query(ctx, oauthIdentitySelectCols+` WHERE user_id = ? ORDER BY created_at ASC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []UserOAuthIdentity
	for rows.Next() {
		id, err := s.scanOAuthIdentity(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *id)
	}
	if out == nil {
		out = []UserOAuthIdentity{}
	}
	return out, rows.Err()
}

func (s *Store) UpsertOAuthIdentity(ctx context.Context, item *UserOAuthIdentity) error {
	now := NowUTC()
	existing, err := s.GetOAuthIdentityByProviderSubject(ctx, item.ProviderID, item.Subject)
	if err == nil && existing != nil {
		_, err := s.Exec(ctx, `UPDATE yn_user_oauth_identities SET user_id = ?, email = ?, username = ?, updated_at = ? WHERE id = ?`,
			item.UserID, item.Email, item.Username, now, existing.ID)
		if err != nil {
			return err
		}
		item.ID = existing.ID
		item.CreatedAt = existing.CreatedAt
		item.UpdatedAt = now.Time
		return nil
	}
	if item.ID == "" {
		item.ID = newID("oid")
	}
	_, err = s.Exec(ctx, `INSERT INTO yn_user_oauth_identities
		(id, user_id, provider_id, subject, email, username, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		item.ID, item.UserID, item.ProviderID, item.Subject, item.Email, item.Username, now, now)
	if err != nil {
		return err
	}
	item.CreatedAt = now.Time
	item.UpdatedAt = now.Time
	return nil
}

func (s *Store) DeleteOAuthIdentityByUserAndProvider(ctx context.Context, userID, providerID string) error {
	res, err := s.Exec(ctx, `DELETE FROM yn_user_oauth_identities WHERE user_id = ? AND provider_id = ?`, userID, providerID)
	if err != nil {
		return err
	}
	if aff, _ := res.RowsAffected(); aff == 0 {
		return ErrNotFound
	}
	return nil
}
