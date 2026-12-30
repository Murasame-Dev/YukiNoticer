package db

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

type DeliveryJobFilter struct {
	Status    string
	RouteCode string
	Page      int
	PageSize  int
}

func (s *Store) CreateDeliveryJob(ctx context.Context, j *DeliveryJob) error {
	now := NowUTC()
	if j.Status == "" {
		j.Status = JobStatusPending
	}
	if j.MaxAttempts <= 0 {
		j.MaxAttempts = 3
	}
	nextRun := now
	if !j.NextRunAt.IsZero() {
		nextRun = FlexTime{Time: j.NextRunAt.UTC()}
	}
	id, err := s.InsertAndGetID(ctx, `INSERT INTO yn_delivery_jobs
		(route_code, payload, template_content, client_ip, status, attempts, max_attempts, next_run_at, last_error, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		j.RouteCode, j.Payload, j.TemplateContent, j.ClientIP, j.Status, j.Attempts, j.MaxAttempts, nextRun, j.LastError, now, now)
	if err != nil {
		return err
	}
	j.ID = id
	j.NextRunAt = nextRun.Time
	j.CreatedAt = now.Time
	j.UpdatedAt = now.Time
	return nil
}

// RecoverStuckJobs resets jobs left in 'processing' after an unexpected crash back to 'pending'.
func (s *Store) RecoverStuckJobs(ctx context.Context) (int64, error) {
	now := NowUTC()
	res, err := s.Exec(ctx, `UPDATE yn_delivery_jobs SET status = ?, next_run_at = ?, updated_at = ? WHERE status = ?`,
		JobStatusPending, now, now, JobStatusProcessing)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func scanDeliveryJob(scanner interface{ Scan(dest ...any) error }) (*DeliveryJob, error) {
	var (
		j       DeliveryJob
		tpl     sql.NullString
		nextRun FlexTime
		created FlexTime
		updated FlexTime
	)
	if err := scanner.Scan(&j.ID, &j.RouteCode, &j.Payload, &tpl, &j.ClientIP, &j.Status,
		&j.Attempts, &j.MaxAttempts, &nextRun, &j.LastError, &created, &updated); err != nil {
		return nil, err
	}
	if tpl.Valid {
		v := tpl.String
		j.TemplateContent = &v
	}
	j.NextRunAt = nextRun.Time
	j.CreatedAt = created.Time
	j.UpdatedAt = updated.Time
	return &j, nil
}

const jobSelectCols = `SELECT id, route_code, payload, template_content, client_ip, status, attempts, max_attempts, next_run_at, last_error, created_at, updated_at FROM yn_delivery_jobs`

func (s *Store) ClaimDueJobs(ctx context.Context, limit int) ([]DeliveryJob, error) {
	if limit <= 0 {
		limit = 16
	}
	now := NowUTC()
	rows, err := s.Query(ctx, jobSelectCols+` WHERE status = ? AND next_run_at <= ? ORDER BY id ASC LIMIT ?`,
		JobStatusPending, now, limit)
	if err != nil {
		return nil, err
	}
	var candidates []DeliveryJob
	for rows.Next() {
		j, err := scanDeliveryJob(rows)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		candidates = append(candidates, *j)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	claimed := make([]DeliveryJob, 0, len(candidates))
	for _, j := range candidates {
		res, err := s.Exec(ctx,
			`UPDATE yn_delivery_jobs SET status = ?, attempts = attempts + 1, updated_at = ? WHERE id = ? AND status = ?`,
			JobStatusProcessing, now, j.ID, JobStatusPending)
		if err != nil {
			continue
		}
		if aff, _ := res.RowsAffected(); aff == 1 {
			j.Status = JobStatusProcessing
			j.Attempts++
			j.UpdatedAt = now.Time
			claimed = append(claimed, j)
		}
	}
	return claimed, nil
}

func (s *Store) MarkJobSucceeded(ctx context.Context, id int64) error {
	now := NowUTC()
	_, err := s.Exec(ctx, `UPDATE yn_delivery_jobs SET status = ?, last_error = '', updated_at = ? WHERE id = ?`,
		JobStatusSucceeded, now, id)
	return err
}

func (s *Store) RescheduleJob(ctx context.Context, id int64, nextRun time.Time, lastErr string) error {
	now := NowUTC()
	_, err := s.Exec(ctx, `UPDATE yn_delivery_jobs SET status = ?, next_run_at = ?, last_error = ?, updated_at = ? WHERE id = ?`,
		JobStatusPending, FlexTime{Time: nextRun.UTC()}, truncateString(lastErr, 1000), now, id)
	return err
}

func (s *Store) MarkJobDeadLetter(ctx context.Context, id int64, lastErr string) error {
	now := NowUTC()
	_, err := s.Exec(ctx, `UPDATE yn_delivery_jobs SET status = ?, last_error = ?, updated_at = ? WHERE id = ?`,
		JobStatusDeadLetter, truncateString(lastErr, 1000), now, id)
	return err
}

func (s *Store) GetDeliveryJob(ctx context.Context, id int64) (*DeliveryJob, error) {
	j, err := scanDeliveryJob(s.QueryRow(ctx, jobSelectCols+` WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return j, err
}

func (s *Store) ListDeliveryJobs(ctx context.Context, f DeliveryJobFilter) ([]DeliveryJob, int64, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PageSize < 1 {
		f.PageSize = 20
	}
	if f.PageSize > 100 {
		f.PageSize = 100
	}

	var conds []string
	var args []any
	if st := strings.TrimSpace(f.Status); st != "" {
		conds = append(conds, "status = ?")
		args = append(args, st)
	}
	if rc := strings.TrimSpace(f.RouteCode); rc != "" {
		conds = append(conds, "route_code = ?")
		args = append(args, rc)
	}
	where := ""
	if len(conds) > 0 {
		where = " WHERE " + strings.Join(conds, " AND ")
	}

	var total int64
	if err := s.QueryRow(ctx, "SELECT COUNT(*) FROM yn_delivery_jobs"+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	offset := (f.Page - 1) * f.PageSize
	listArgs := append(append([]any{}, args...), f.PageSize, offset)
	rows, err := s.Query(ctx, jobSelectCols+where+` ORDER BY id DESC LIMIT ? OFFSET ?`, listArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var out []DeliveryJob
	for rows.Next() {
		j, err := scanDeliveryJob(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *j)
	}
	if out == nil {
		out = []DeliveryJob{}
	}
	return out, total, rows.Err()
}

func (s *Store) ReplayDeliveryJob(ctx context.Context, id int64) error {
	now := NowUTC()
	res, err := s.Exec(ctx,
		`UPDATE yn_delivery_jobs SET status = ?, attempts = 0, next_run_at = ?, last_error = '', updated_at = ? WHERE id = ?`,
		JobStatusPending, now, now, id)
	if err != nil {
		return err
	}
	if aff, _ := res.RowsAffected(); aff == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteDeliveryJob(ctx context.Context, id int64) error {
	res, err := s.Exec(ctx, `DELETE FROM yn_delivery_jobs WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if aff, _ := res.RowsAffected(); aff == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) CountDeliveryJobsByStatus(ctx context.Context, status string) (int64, error) {
	var n int64
	err := s.QueryRow(ctx, `SELECT COUNT(*) FROM yn_delivery_jobs WHERE status = ?`, status).Scan(&n)
	return n, err
}

func (s *Store) PruneOldJobs(ctx context.Context, keepSucceededDays int) (int64, error) {
	if keepSucceededDays <= 0 {
		keepSucceededDays = 7
	}
	cutoff := FlexTime{Time: time.Now().UTC().AddDate(0, 0, -keepSucceededDays)}
	res, err := s.Exec(ctx, `DELETE FROM yn_delivery_jobs WHERE status = ? AND updated_at < ?`, JobStatusSucceeded, cutoff)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
