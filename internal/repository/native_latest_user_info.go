package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// The latest user_DAL.getUserInfo L1470-1493 really maps these five fields.
// Extend the same original joined SELECT, not a later user-table supplement.
// Retain the original unordered first row and fcount userid-only join.
var nativeLatestUserInfoByID = "SELECT * FROM (" + strings.Replace(userInfoView, " AS idname FROM ", " AS idname,u.bbsCount,u.bbsReCount,DATE_FORMAT(u.actionTime,'%Y-%m-%d %H:%i:%s.%f') AS actionTime,u.actionState,u.TJCount FROM ", 1) + ") AS UserVO_View WHERE siteid=? AND userid=? LIMIT 1"

var ErrNativeLatestUserInfo = errors.New("native latest user info requires configured dependencies")

func (r Users) GetNativeLatestUserInfo(ctx context.Context, userID, siteID int64, at time.Time) (*auth.UserInfo, error) {
	if ctx == nil || r.DB == nil || r.Timeout <= 0 {
		return nil, ErrNativeLatestUserInfo
	}
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	return scanNativeLatestUserInfo(r.DB.QueryRowContext(ctx, nativeLatestUserInfoByID, siteLookupDay(at), siteID, userID), userID, siteID)
}

func scanNativeLatestUserInfo(row *sql.Row, userID, siteID int64) (*auth.UserInfo, error) {
	var cells [48]sql.NullString
	dest := make([]any, len(cells))
	for i := range cells {
		dest[i] = &cells[i]
	}
	if err := row.Scan(dest...); errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	return decodeNativeLatestUserInfo(cells, userID, siteID)
}

func nativeLatestUserInfoDate(value string) (time.Time, error) {
	for _, layout := range []string{"2006-01-02 15:04:05.000000", "2006-01-02 15:04:05.000", "2006-01-02 15:04:05", "2006-01-02"} {
		date, err := time.ParseInLocation(layout, value, legacy.Shanghai())
		if err == nil && date.Year() >= 1 {
			return date, nil
		}
	}
	return time.Time{}, legacy.ErrCLRFormat
}

// Typed DataRow DateTime.ToString() uses the source culture's general format:
// fractions disappear BEFORE DateTime.Parse, not during physical readback.
func nativeMemberDataRowDate(value string) (time.Time, error) {
	date, err := nativeLatestUserInfoDate(value)
	if err != nil {
		return time.Time{}, err
	}
	return date.Truncate(time.Second), nil
}

func decodeNativeLatestUserInfo(cells [48]sql.NullString, userID, siteID int64) (*auth.UserInfo, error) {
	var base [43]sql.NullString
	copy(base[:], cells[:43])
	// The true latest nickname/remark mapper is the reference variant. Old
	// WAP callers retain their untouched 43-cell and old source conversion.
	model, err := decodeUserInfoProfile(base, userID, siteID, true)
	if err != nil {
		return nil, err
	}
	out := userInfoProjection(model)
	for _, field := range []struct {
		index int
		name  string
		dest  *int64
	}{{43, "bbsCount", &out.BBSCount}, {44, "bbsReCount", &out.BBSReCount}} {
		if cells[field.index].String == "" {
			continue
		}
		value, e := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(cells[field.index].String))
		if e != nil {
			return nil, &UserInfoColumnError{Column: field.name, Cause: e}
		}
		*field.dest = value
	}
	// NULL/empty actionTime leaves the original constructor's Year1, not Now.
	out.ActionTime = time.Date(1, 1, 1, 0, 0, 0, 0, legacy.Shanghai())
	if cells[45].String != "" {
		date, e := nativeMemberDataRowDate(cells[45].String)
		if e != nil {
			return nil, &UserInfoColumnError{Column: "actionTime", Cause: e}
		}
		out.ActionTime = date
	}
	out.ActionState = cells[46].String
	if out.ActionState == "" {
		out.ActionState = "0"
	}
	if cells[47].String != "" {
		value, e := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(cells[47].String))
		if e != nil {
			return nil, &UserInfoColumnError{Column: "TJCount", Cause: e}
		}
		out.TJCount = value
	}
	out.LatestProfileFieldsRead = true
	return out, nil
}
