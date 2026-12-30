package db

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"strings"
	"time"
)

type AuditLogFilter struct {
	Page      int
	PageSize  int
	RouteCode string
	Status    string
	Search    string
}

func (s *Store) InsertAuditLog(ctx context.Context, log *AuditLog) error {
	now := NowUTC()
	if !log.CalledAt.IsZero() {
		now = FlexTime{Time: log.CalledAt.UTC()}
	}
	id, err := s.InsertAndGetID(ctx,
		`INSERT INTO webhook_audit_logs (route_code, payload, status, message, client_ip, called_at) VALUES (?, ?, ?, ?, ?, ?)`,
		log.RouteCode, log.Payload, log.Status, log.Message, log.ClientIP, now)
	if err != nil {
		return err
	}
	log.ID = id
	log.CalledAt = now.Time
	return nil
}

func (s *Store) ListAuditLogs(ctx context.Context, f AuditLogFilter) ([]AuditLog, int64, error) {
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
	if rc := strings.TrimSpace(f.RouteCode); rc != "" {
		conds = append(conds, "route_code = ?")
		args = append(args, rc)
	}
	if st := strings.TrimSpace(f.Status); st != "" {
		conds = append(conds, "status = ?")
		args = append(args, st)
	}
	if q := strings.TrimSpace(f.Search); q != "" {
		like := "%" + q + "%"
		conds = append(conds, "(route_code LIKE ? OR payload LIKE ? OR message LIKE ? OR client_ip LIKE ?)")
		args = append(args, like, like, like, like)
	}

	where := ""
	if len(conds) > 0 {
		where = " WHERE " + strings.Join(conds, " AND ")
	}

	var total int64
	if err := s.QueryRow(ctx, "SELECT COUNT(*) FROM webhook_audit_logs"+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	offset := (f.Page - 1) * f.PageSize
	listArgs := append(append([]any{}, args...), f.PageSize, offset)
	rows, err := s.Query(ctx,
		`SELECT id, route_code, payload, status, message, client_ip, called_at
		 FROM webhook_audit_logs`+where+` ORDER BY id DESC LIMIT ? OFFSET ?`, listArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var items []AuditLog
	for rows.Next() {
		var (
			l        AuditLog
			msg      sql.NullString
			clientIP sql.NullString
			calledAt FlexTime
		)
		if err := rows.Scan(&l.ID, &l.RouteCode, &l.Payload, &l.Status, &msg, &clientIP, &calledAt); err != nil {
			return nil, 0, err
		}
		if msg.Valid {
			v := msg.String
			l.Message = &v
		}
		if clientIP.Valid {
			v := clientIP.String
			l.ClientIP = &v
		}
		l.CalledAt = calledAt.Time
		items = append(items, l)
	}
	if items == nil {
		items = []AuditLog{}
	}
	return items, total, rows.Err()
}

func (s *Store) GetAuditLogByID(ctx context.Context, id int64) (*AuditLog, error) {
	var (
		l        AuditLog
		msg      sql.NullString
		clientIP sql.NullString
		calledAt FlexTime
	)
	err := s.QueryRow(ctx, `SELECT id, route_code, payload, status, message, client_ip, called_at FROM webhook_audit_logs WHERE id = ?`, id).
		Scan(&l.ID, &l.RouteCode, &l.Payload, &l.Status, &msg, &clientIP, &calledAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if msg.Valid {
		v := msg.String
		l.Message = &v
	}
	if clientIP.Valid {
		v := clientIP.String
		l.ClientIP = &v
	}
	l.CalledAt = calledAt.Time
	return &l, nil
}

// PruneAuditLogs removes audit logs older than retentionDays and caps total rows at maxRows.
func (s *Store) PruneAuditLogs(ctx context.Context, retentionDays, maxRows int) (int64, error) {
	var deleted int64
	if retentionDays > 0 {
		cutoff := FlexTime{Time: time.Now().UTC().AddDate(0, 0, -retentionDays)}
		res, err := s.Exec(ctx, `DELETE FROM webhook_audit_logs WHERE called_at < ?`, cutoff)
		if err != nil {
			return deleted, err
		}
		n, _ := res.RowsAffected()
		deleted += n
	}
	if maxRows > 0 {
		var total int64
		if err := s.QueryRow(ctx, `SELECT COUNT(*) FROM webhook_audit_logs`).Scan(&total); err != nil {
			return deleted, err
		}
		if total > int64(maxRows) {
			var thresholdID int64
			err := s.QueryRow(ctx, `SELECT id FROM webhook_audit_logs ORDER BY id DESC LIMIT 1 OFFSET ?`, maxRows).Scan(&thresholdID)
			if err == nil {
				res, err := s.Exec(ctx, `DELETE FROM webhook_audit_logs WHERE id <= ?`, thresholdID)
				if err != nil {
					return deleted, err
				}
				n, _ := res.RowsAffected()
				deleted += n
			}
		}
	}
	return deleted, nil
}

func (s *Store) GetDashboardStats(ctx context.Context, periodHours int) (*DashboardStats, error) {
	if periodHours != 24 && periodHours != 168 && periodHours != 720 {
		periodHours = 24
	}

	routes, err := s.ListRoutes(ctx, "")
	if err != nil {
		return nil, err
	}

	stats := &DashboardStats{
		RouteCount: int64(len(routes)),
		Trend:      []TrendPoint{},
		TopRoutes:  []TopRouteStat{},
		RecentLogs: []AuditLog{},
	}

	topCandidates := make([]TopRouteStat, 0, len(routes))
	for _, r := range routes {
		if r.Enabled {
			stats.EnabledRoutes++
		}
		stats.TotalCalls += r.TotalCalls
		stats.FailedCalls += r.FailedCalls
		displayName := r.Code
		if r.Name != nil && strings.TrimSpace(*r.Name) != "" {
			displayName = *r.Name
		}
		topCandidates = append(topCandidates, TopRouteStat{
			Code:        r.Code,
			Name:        displayName,
			WorkspaceID: r.WorkspaceID,
			TotalCalls:  r.TotalCalls,
			FailedCalls: r.FailedCalls,
			Enabled:     r.Enabled,
		})
	}
	// Sort top routes by total_calls descending (simple insertion sort)
	for i := 1; i < len(topCandidates); i++ {
		j := i
		for j > 0 && topCandidates[j].TotalCalls > topCandidates[j-1].TotalCalls {
			topCandidates[j], topCandidates[j-1] = topCandidates[j-1], topCandidates[j]
			j--
		}
	}
	if len(topCandidates) > 6 {
		topCandidates = topCandidates[:6]
	}
	stats.TopRoutes = topCandidates

	if stats.TotalCalls > 0 {
		ok := float64(stats.TotalCalls - stats.FailedCalls)
		if ok < 0 {
			ok = 0
		}
		rate := (ok / float64(stats.TotalCalls)) * 100
		stats.SuccessRate = math.Round(rate*10) / 10
	} else {
		stats.SuccessRate = 100
	}

	// Recent logs
	recent, _, err := s.ListAuditLogs(ctx, AuditLogFilter{Page: 1, PageSize: 10})
	if err == nil {
		stats.RecentLogs = recent
	}

	// Bucketed time-series from webhook_audit_logs
	now := time.Now().UTC()
	var since time.Time
	var buckets int
	var step time.Duration
	var labelFmt string
	if periodHours == 24 {
		buckets = 12
		step = 2 * time.Hour
		since = now.Truncate(time.Hour).Add(-time.Duration(buckets-1) * step)
		labelFmt = "15:04"
	} else {
		days := periodHours / 24
		buckets = days
		step = 24 * time.Hour
		since = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, -(days - 1))
		labelFmt = "01/02"
	}

	trend := make([]TrendPoint, buckets)
	for i := 0; i < buckets; i++ {
		t := since.Add(time.Duration(i) * step).Local()
		trend[i] = TrendPoint{Time: t.Format(labelFmt)}
	}

	rows, err := s.Query(ctx, `SELECT status, called_at FROM webhook_audit_logs WHERE called_at >= ? ORDER BY id DESC LIMIT 20000`, FlexTime{Time: since})
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var (
				status   string
				calledAt FlexTime
			)
			if err := rows.Scan(&status, &calledAt); err != nil {
				continue
			}
			if calledAt.Time.IsZero() {
				continue
			}
			idx := int(calledAt.Time.Sub(since) / step)
			if idx < 0 || idx >= buckets {
				continue
			}
			trend[idx].Total++
			if status == "success" {
				trend[idx].Success++
			} else {
				trend[idx].Failed++
			}
		}
	}
	stats.Trend = trend

	return stats, nil
}
