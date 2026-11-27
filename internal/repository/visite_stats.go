package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/legacy"
)

type VisitStat struct {
	Value, Label string
	Order        int
	Count        int64
}

type VisiteSystemSummary struct {
	VNowYear, VNowMonth, VPreMonth int64
	VWeek, VToday, VYesterday      int64
	VTotal, VTotal1                int64
	VRegTime                       time.Time
}

func (r Users) VisiteSystemSummary(ctx context.Context) (*VisiteSystemSummary, error) {
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	const query = "SELECT SUM(vnowyear),SUM(vnowmonth),SUM(vpremonth),SUM(vweek),SUM(vtoday),SUM(vyestaday),SUM(vtotal),SUM(vtotal1),(SELECT MIN(vregtime) FROM vcount) FROM vcount"
	var cells [9]sql.NullString
	dest := make([]any, len(cells))
	for i := range cells {
		dest[i] = &cells[i]
	}
	if err := r.DB.QueryRowContext(ctx, query).Scan(dest...); err != nil {
		return nil, err
	}
	if !cells[8].Valid || cells[8].String == "" {
		return nil, nil
	}
	result := &VisiteSystemSummary{}
	numbers := []struct {
		name string
		cell sql.NullString
		dest *int64
	}{
		{"vnowyear", cells[0], &result.VNowYear}, {"vnowmonth", cells[1], &result.VNowMonth},
		{"vpremonth", cells[2], &result.VPreMonth}, {"vweek", cells[3], &result.VWeek},
		{"vtoday", cells[4], &result.VToday}, {"vyestaday", cells[5], &result.VYesterday},
		{"vtotal", cells[6], &result.VTotal}, {"vtotal1", cells[7], &result.VTotal1},
	}
	for _, field := range numbers {
		if !field.cell.Valid || field.cell.String == "" {
			return nil, fmt.Errorf("legacy visite summary conversion failed at %s", field.name)
		}
		value, err := strconv.ParseInt(field.cell.String, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("legacy visite summary conversion failed at %s: %w", field.name, err)
		}
		*field.dest = value
	}
	value, err := parseDatabaseDate(cells[8].String)
	if err != nil {
		return nil, fmt.Errorf("legacy visite summary conversion failed at vregtime: %w", err)
	}
	result.VRegTime = value
	return result, nil
}

func (r Users) VisiteOnlineCountByUsername(ctx context.Context, username string) (int64, error) {
	name, err := legacy.SQLVarCharCP936(legacy.TextFromString(username))
	if err != nil {
		return 0, err
	}
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	var count int64
	err = r.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM fcount WHERE fuser=?", name.String()).Scan(&count)
	return count, err
}

func (r Users) VisitSystemStats(ctx context.Context, username, dimension string) ([]VisitStat, int64, error) {
	if dimension != "fwindows" && dimension != "fsystem" {
		return nil, 0, errors.New("unsupported legacy system dimension")
	}
	name, err := legacy.SQLVarCharCP936(legacy.TextFromString(username))
	if err != nil {
		return nil, 0, err
	}
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	var total int64
	if err = r.DB.QueryRowContext(ctx, "SELECT COUNT(fid) FROM fcount WHERE fuser=?", name.String()).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.DB.QueryContext(ctx, "SELECT "+dimension+",COUNT(*) FROM fcount WHERE fuser=? GROUP BY "+dimension+" ORDER BY "+dimension+" DESC", name.String())
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var stats []VisitStat
	for rows.Next() {
		var value sql.NullString
		var item VisitStat
		if err = rows.Scan(&value, &item.Count); err != nil {
			return nil, 0, err
		}
		item.Value = value.String
		stats = append(stats, item)
	}
	return stats, total, rows.Err()
}

func (r Users) VisitStats(ctx context.Context, username, referenceType, dimension string, filters map[string]string) ([]VisitStat, int64, error) {
	allowedDimensions := map[string]bool{"fmonth": true, "fday": true, "fweek": true, "fhour": true}
	allowedFilters := map[string]bool{"fyear": true, "fmonth": true, "fday": true, "fweeknum": true}
	if !allowedDimensions[dimension] {
		return nil, 0, errors.New("unsupported legacy visit dimension")
	}
	name, err := legacy.SQLVarCharCP936(legacy.TextFromString(username))
	if err != nil {
		return nil, 0, err
	}
	conditions, args := []string{"fuser=?"}, []any{name.String()}
	keys := make([]string, 0, len(filters))
	for key := range filters {
		if !allowedFilters[key] {
			return nil, 0, errors.New("unsupported legacy visit filter")
		}
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		conditions, args = append(conditions, key+"=?"), append(args, filters[key])
	}
	where := " WHERE " + strings.Join(conditions, " AND ")
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	var total int64
	if err = r.DB.QueryRowContext(ctx, "SELECT COUNT(fid) FROM fcount"+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	groupArgs := append([]any{}, args...)
	groupArgs = append(groupArgs, referenceType)
	query := "SELECT r.fvalue,r.fvalueDec,r.OrderID,COALESCE(g.total,0) FROM fcount_refer r LEFT JOIN (SELECT " + dimension + " AS fvalue,COUNT(*) AS total FROM fcount" + where + " GROUP BY " + dimension + ") g ON r.fvalue=g.fvalue WHERE r.refertype=? ORDER BY r.OrderID"
	rows, err := r.DB.QueryContext(ctx, query, groupArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var stats []VisitStat
	for rows.Next() {
		var value, label sql.NullString
		var item VisitStat
		if err = rows.Scan(&value, &label, &item.Order, &item.Count); err != nil {
			return nil, 0, err
		}
		item.Value, item.Label = value.String, label.String
		stats = append(stats, item)
	}
	return stats, total, rows.Err()
}
