package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Preserve all 17 projected columns and the original id-only predicate.
const mobileUAByID = "SELECT id, nameCN, nameEN, `Mode`, Series, OSystem, widthpx, heightpx, version, ischeck, ismodify, userid, siteid, `rand`, addtime, showindex, remark FROM wap2_mobile_UA WHERE id = ? LIMIT 1"

type MobileUAs struct {
	DB      *sql.DB
	Timeout time.Duration
}

var _ auth.MobileUAs = MobileUAs{}

// UAColumnError identifies a conversion boundary without logging the cell value.
type UAColumnError struct {
	Column string
	Cause  error
}

func (e *UAColumnError) Error() string {
	return "legacy wap2_mobile_UA conversion failed at " + e.Column
}
func (e *UAColumnError) Unwrap() error { return e.Cause }

func (r MobileUAs) FindMobileUA(ctx context.Context, id int64) (*auth.MobileUA, error) {
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	// Read raw cells first: the old DataSet query completes before conversion.
	var row [17]sql.NullString
	dest := make([]any, len(row))
	for i := range row {
		dest[i] = &row[i]
	}
	err := r.DB.QueryRowContext(ctx, mobileUAByID, id).Scan(dest...)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return decodeMobileUA(row)
}

func decodeMobileUA(row [17]sql.NullString) (*auth.MobileUA, error) {
	m := &auth.MobileUA{}
	// The order is observable when several columns fail conversion. In
	// particular, addtime is parsed unconditionally before showindex.
	for i, name := range []string{"id", "nameCN", "nameEN", "Mode", "Series", "OSystem", "widthpx", "heightpx", "version", "ischeck", "ismodify", "userid", "siteid", "rand", "addtime", "showindex", "remark"} {
		value := row[i].String // DBNull.ToString() was the empty string.
		var numeric *int64
		switch name {
		case "id":
			numeric = &m.ID
		case "widthpx":
			numeric = &m.WidthPX
		case "heightpx":
			numeric = &m.HeightPX
		case "ischeck":
			numeric = &m.IsCheck
		case "userid":
			numeric = &m.UserID
		case "siteid":
			numeric = &m.SiteID
		case "rand":
			numeric = &m.Rand
		case "showindex":
			numeric = &m.ShowIndex
		case "nameCN":
			m.NameCN = value
		case "nameEN":
			m.NameEN = value
		case "Mode":
			m.Mode = value
		case "Series":
			m.Series = value
		case "OSystem":
			m.OSystem = value
		case "remark":
			m.Remark = value
		case "version":
			if value != "" {
				m.Version = &value
			}
		case "ismodify":
			if value != "" {
				m.IsModify = &value
			}
		case "addtime":
			// The configured MySQL driver keeps DATETIME as canonical raw text.
			// SQL Server returned DateTime, whose zh-CN ToString() discarded
			// fractional seconds before the DAL's DateTime.Parse call.
			date, err := time.ParseInLocation("2006-01-02 15:04:05", value, legacy.Shanghai())
			if err != nil || date.Year() < 1 {
				return nil, &UAColumnError{Column: name, Cause: legacy.ErrCLRFormat}
			}
			m.AddTime = date.Truncate(time.Second)
		}
		if numeric != nil && value != "" {
			parsed, err := legacy.ParseInt64(value)
			if err != nil {
				return nil, &UAColumnError{Column: name, Cause: err}
			}
			*numeric = parsed
		}
	}
	return m, nil
}
