package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"kelin-go/internal/legacy"
)

const visiteCountColumns = "startcount,vid,vtoday,vyestaday,vtotal,vstarttime,vdate,vtotal1,vip,vmonth,vnowmonth,vpremonth,vyear,vnowyear,vweek,vweeknum,vuser,vpass,vemail,vtitle,vurl,vcontent,vbanzhu,vregtime,HangBiaoShi"

type VisiteCount struct {
	StartCount, VID, VToday, VYesterday, VTotal int64
	VStartTime, VDate                           time.Time
	VTotal1, VNowMonth, VPreMonth               int64
	VNowYear, VWeek, HangBiaoShi                int64
	VIP, VMonth, VYear, VWeekNum                string
	VUser, VPass, VEmail, VTitle                string
	VURL, VContent, VBanzhu                     string
	VRegTime                                    time.Time
}

func (r Users) VisiteCountByUsername(ctx context.Context, username string) (*VisiteCount, error) {
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	// GetModel2 binds @UserName as VarChar(50), so preserve its CP936 roundtrip.
	name, err := legacy.SQLVarCharCP936(legacy.TextFromString(username))
	if err != nil {
		return nil, err
	}
	var cells [25]sql.NullString
	dest := make([]any, len(cells))
	for i := range cells {
		dest[i] = &cells[i]
	}
	err = r.DB.QueryRowContext(ctx, "SELECT "+visiteCountColumns+" FROM vcount WHERE vuser=? LIMIT 1", name.String()).Scan(dest...)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return decodeVisiteCount(cells)
}

func (r Users) VisiteOnlineCount(ctx context.Context, siteID int64) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	var count int64
	err := r.DB.QueryRowContext(ctx, "SELECT COUNT(fid) FROM fcount WHERE fuserid=?", siteID).Scan(&count)
	return count, err
}

func (r Users) UpdateVisiteCount(ctx context.Context, model *VisiteCount) error {
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	_, err := r.DB.ExecContext(ctx, `UPDATE vcount SET startcount=?,vtoday=?,vyestaday=?,vtotal=?,vstarttime=?,vdate=?,vtotal1=?,vip=?,vmonth=?,vnowmonth=?,vpremonth=?,vyear=?,vnowyear=?,vweek=?,vweeknum=?,vpass=?,vemail=?,vtitle=?,vurl=?,vcontent=?,vbanzhu=?,vregtime=? WHERE vuser=?`,
		model.StartCount, model.VToday, model.VYesterday, model.VTotal, model.VStartTime, model.VDate,
		model.VTotal1, model.VIP, model.VMonth, model.VNowMonth, model.VPreMonth, model.VYear,
		model.VNowYear, model.VWeek, model.VWeekNum, model.VPass, model.VEmail, model.VTitle,
		model.VURL, model.VContent, model.VBanzhu, model.VRegTime, model.VUser)
	return err
}

func decodeVisiteCount(cells [25]sql.NullString) (*VisiteCount, error) {
	zero := time.Date(1, 1, 1, 0, 0, 0, 0, legacy.Shanghai())
	m := &VisiteCount{VStartTime: zero, VDate: zero, VRegTime: zero}
	numbers := []struct {
		index int
		name  string
		dest  *int64
	}{
		{0, "startcount", &m.StartCount}, {1, "vid", &m.VID}, {2, "vtoday", &m.VToday},
		{3, "vyestaday", &m.VYesterday}, {4, "vtotal", &m.VTotal}, {7, "vtotal1", &m.VTotal1},
		{10, "vnowmonth", &m.VNowMonth}, {11, "vpremonth", &m.VPreMonth}, {13, "vnowyear", &m.VNowYear},
		{14, "vweek", &m.VWeek}, {24, "HangBiaoShi", &m.HangBiaoShi},
	}
	for _, field := range numbers {
		if !cells[field.index].Valid || cells[field.index].String == "" {
			continue
		}
		value, err := legacy.ParseInt64(cells[field.index].String)
		if err != nil {
			return nil, fmt.Errorf("legacy visite count conversion failed at %s: %w", field.name, err)
		}
		*field.dest = value
	}
	dates := []struct {
		index int
		name  string
		dest  *time.Time
	}{{5, "vstarttime", &m.VStartTime}, {6, "vdate", &m.VDate}, {23, "vregtime", &m.VRegTime}}
	for _, field := range dates {
		if !cells[field.index].Valid || cells[field.index].String == "" {
			continue
		}
		value, err := parseDatabaseDate(cells[field.index].String)
		if err != nil {
			return nil, fmt.Errorf("legacy visite count conversion failed at %s: %w", field.name, err)
		}
		*field.dest = value
	}
	m.VIP, m.VMonth, m.VYear, m.VWeekNum = cells[8].String, cells[9].String, cells[12].String, cells[15].String
	m.VUser, m.VPass, m.VEmail, m.VTitle = cells[16].String, cells[17].String, cells[18].String, cells[19].String
	m.VURL, m.VContent, m.VBanzhu = cells[20].String, cells[21].String, cells[22].String
	return m, nil
}

func parseDatabaseDate(value string) (time.Time, error) {
	for _, layout := range []string{"2006-01-02 15:04:05.999", "2006-01-02 15:04:05"} {
		if parsed, err := time.ParseInLocation(layout, value, legacy.Shanghai()); err == nil {
			return parsed, nil
		}
	}
	return time.Time{}, legacy.ErrCLRFormat
}
