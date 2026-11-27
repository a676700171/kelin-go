package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"kelin-go/internal/legacy"
)

func (r Users) VisitOnline(ctx context.Context, siteID, userID, ip string) (bool, error) {
	site, err := legacy.ParseInt64(siteID)
	if err != nil {
		return false, err
	}
	user, err := legacy.ParseInt64(userID)
	if err != nil {
		return false, err
	}
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	var fid sql.NullString
	err = r.DB.QueryRowContext(ctx, "SELECT fid FROM fcount WHERE fip=? AND fuserid=? AND userid=? LIMIT 1", ip, site, user).Scan(&fid)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// VisitActionTime preserves n -> user.LastLoginTime and ss -> fcount.ftime.
// SQL Server DATEDIFF counts boundaries, including a clock before the row.
func (r Users) VisitActionTime(ctx context.Context, siteID, userID, ip, unit string) (int64, error) {
	if unit != "n" && unit != "ss" {
		return 0, nil
	}
	site, err := legacy.ParseInt64(siteID)
	if err != nil {
		return 0, err
	}
	user, err := legacy.ParseInt64(userID)
	if err != nil {
		return 0, err
	}
	query := "SELECT TIMESTAMPDIFF(MINUTE,lastlogintime," + visitMinuteClockSQL("CURRENT_TIMESTAMP(6)") + ") FROM `user` WHERE siteid=? AND userid=?"
	args := []any{site, user}
	if unit == "ss" {
		clock := "DATE_FORMAT(" + visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)") + ",'%Y-%m-%d %H:%i:%s')"
		query = "SELECT TIMESTAMPDIFF(SECOND,ftime," + clock + ") FROM fcount WHERE fip=? AND fuserid=? AND userid=? LIMIT 1"
		args = []any{ip, site, user}
	}
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	var cell sql.NullString
	err = r.DB.QueryRowContext(ctx, query, args...).Scan(&cell)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return legacy.ParseInt64(cell.String)
}

func (r Users) UpdateWAPVisitSQL(ctx context.Context, source string) error {
	query, args, err := parseVisitSQL(source)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	_, err = r.DB.ExecContext(ctx, query, args...)
	return err
}

// RecordWAPVisit is the real-storage adapter for the replayed state sequence.
// It does not authorize a user and is not yet wired into an HTTP endpoint.
// Its diagnostic must be swallowed at the original VisiteCount call boundary.
func (r Users) RecordWAPVisit(ctx context.Context, input legacy.WAPVisitInput, now time.Time, referer string) error {
	if r.DB == nil {
		return legacy.ErrWAPVisitDependencies
	}
	return legacy.RunWAPVisit(input, legacy.WAPVisitSteps{
		Now:            func() (time.Time, error) { return now.In(legacy.Shanghai()), nil },
		Browser:        func(ua string) (string, error) { b, _ := legacy.VisitAgent(ua); return b, nil },
		OS:             func(ua string) (string, error) { _, os := legacy.VisitAgent(ua); return os, nil },
		Request:        func() error { return nil },
		ServerVariable: func(string) (legacy.Text, error) { return legacy.TextFromString(referer), nil },
		IsOnline:       func(site, user, ip string) (bool, error) { return r.VisitOnline(ctx, site, user, ip) },
		Elapsed:        func(site, user, ip, unit string) (int64, error) { return r.VisitActionTime(ctx, site, user, ip, unit) },
		Regular:        func(value string, key int) (int64, error) { return legacy.LevelRegular(value, key), nil },
		Update:         func(sql string) error { return r.UpdateWAPVisitSQL(ctx, sql) },
		// InstanceName selects the original DAL implementation; this adapter
		// already holds its MySQL implementation, without a new connection.
		Config:     func(string) (string, error) { return "mysql", nil },
		NewCounter: func(string) error { return nil },
		ReadCounter: func(owner string) (*legacy.WAPVisitCounter, error) {
			model, err := r.VisiteCountByUsername(ctx, owner)
			if err != nil || model == nil {
				return nil, err
			}
			return &legacy.WAPVisitCounter{Date: model.VDate, Month: model.VMonth, Year: model.VYear, Week: model.VWeekNum, IP: model.VIP, Today: model.VToday, NowMonth: model.VNowMonth, Total: model.VTotal}, nil
		},
		Contains: verifiedVisitActionContains,
	})
}

// The current module calls fixed original action strings. Do not extend this
// profile to arbitrary user text without the original CLR culture evidence.
func verifiedVisitActionContains(action, needle string) (bool, error) {
	switch action {
	case "\u8fdb\u5165\u540e\u53f0\u7ba1\u7406!", "\u8fdb\u5165\u7f51\u7ad9\u3002", "\u6d4f\u89c8\u9875\u9762", "\u7ad9\u5185\u4fe1\u606f", "\u4fdd\u5b58\u2019\u680f\u76ee":
		return strings.Contains(action, needle), nil
	default:
		return false, legacy.ErrMobileAdminSearchPending
	}
}
