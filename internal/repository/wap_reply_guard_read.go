package repository

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const replyGuardTodayPrefix = "select top 1 id from [wap_bbsre]  where (DATEDIFF(dd, redate, GETDATE()) < 1) and devid='"
const replyGuardDailyPrefix = "select count(id) as n from [wap_bbsre] where devid='"
const replyGuardDailySuffix = " and   DATEDIFF(dd, redate, GETDATE()) <1"
const replyGuardDailyBBSPrefix = "select count(id) as n from [wap_bbs] where userid="
const replyGuardDailyBBSSuffix = " and   DATEDIFF(dd, book_date, GETDATE()) <1"
const replyGuardLockPrefix = "SELECT lockdate, DATEDIFF(dd, GETDATE(), operdate + lockdate) AS dd FROM user_lock where siteid="

func replyGuardReadPending(stage string) error {
	return fmt.Errorf("%w: %s", auth.ErrWAPReplyGuardPending, stage)
}

type replyGuardReadPlan struct {
	kind, key               string
	site, user, book, class int64
}

// SQL expression inputs remain raw in the auth helper. Only this witnessed
// integer-literal subset can be lowered to bind values; other SQL stays pending.
func replyGuardRawInteger(v legacy.Text) (int64, error) {
	if !slices.Equal(legacy.TextFromString(v.String()), v) {
		return 0, replyGuardReadPending("raw SQL integer UTF16")
	}
	s := strings.Trim(v.String(), " \t\r\n")
	if s == "" {
		return 0, replyGuardReadPending("empty raw SQL integer expression")
	}
	digits := s
	if digits[0] == '+' || digits[0] == '-' {
		digits = digits[1:]
	}
	if digits == "" {
		return 0, replyGuardReadPending("raw SQL integer sign")
	}
	for _, c := range digits {
		if c < '0' || c > '9' {
			return 0, replyGuardReadPending("raw SQL expression outside integer-literal domain")
		}
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, replyGuardReadPending("raw SQL literal outside witnessed BIGINT range")
	}
	return n, nil
}

func replyGuardLiteral(v legacy.Text) (raw, rest legacy.Text, err error) {
	raw = legacy.Text{}
	for i := 0; i < len(v); i++ {
		if v[i] != '\'' {
			raw = append(raw, v[i])
			continue
		}
		if i+1 < len(v) && v[i+1] == '\'' {
			raw = append(raw, '\'')
			i++
			continue
		}
		return raw, v[i+1:], nil
	}
	return nil, nil, replyGuardReadPending("unterminated non-N literal")
}
func replyGuardReadKey(raw legacy.Text) (string, error) {
	literal, err := legacy.SQLVarCharCP936(raw)
	if err != nil {
		return "", replyGuardReadPending("non-N CP936 literal")
	}
	key, err := bbsHasReplyKey(literal)
	if err != nil {
		return "", replyGuardReadPending("source collation outside witnessed key domain")
	}
	return key, nil
}
func planWAPReplyGuard(source legacy.Text) (plan replyGuardReadPlan, err error) {
	if !slices.Equal(legacy.TextFromString(source.String()), source) {
		return plan, replyGuardReadPending("SQL UTF16 command shape")
	}
	s := source.String()
	switch {
	case strings.HasPrefix(s, replyGuardTodayPrefix):
		original := concatGuardText(legacy.TextFromString(wapBBSHasReplyPrefix), source[len(legacy.TextFromString(replyGuardTodayPrefix)):])
		p, e := planWAPBBSHasReply(original)
		if e != nil {
			return plan, replyGuardReadPending("today predicates: " + e.Error())
		}
		plan.kind, plan.key, plan.user, plan.book = "today", p.siteKey, p.user, p.book
	case strings.HasPrefix(s, replyGuardDailyPrefix):
		raw, rest, e := replyGuardLiteral(source[len(legacy.TextFromString(replyGuardDailyPrefix)):])
		if e != nil {
			return plan, e
		}
		prefix := legacy.TextFromString(wapBBSHasReplyUser)
		suffix := legacy.TextFromString(replyGuardDailySuffix)
		if len(rest) < len(prefix)+len(suffix) || !slices.Equal(rest[:len(prefix)], prefix) || !slices.Equal(rest[len(rest)-len(suffix):], suffix) {
			return plan, replyGuardReadPending("daily original predicates")
		}
		plan.user, err = replyGuardRawInteger(rest[len(prefix) : len(rest)-len(suffix)])
		if err != nil {
			return plan, err
		}
		plan.key, err = replyGuardReadKey(raw)
		plan.kind = "daily"
	case strings.HasPrefix(s, replyGuardDailyBBSPrefix):
		body := source[len(legacy.TextFromString(replyGuardDailyBBSPrefix)):]
		sep := legacy.TextFromString(" and book_pub='")
		at := -1
		for i := 0; i+len(sep) <= len(body); i++ {
			if slices.Equal(body[i:i+len(sep)], sep) {
				at = i
				break
			}
		}
		if at < 0 {
			return plan, replyGuardReadPending("bbs daily userid predicate")
		}
		plan.site, err = replyGuardRawInteger(body[:at])
		if err != nil {
			return plan, err
		}
		raw, rest, e := replyGuardLiteral(body[at+len(sep):])
		if e != nil {
			return plan, e
		}
		if !slices.Equal(rest, legacy.TextFromString(replyGuardDailyBBSSuffix)) {
			return plan, replyGuardReadPending("bbs daily date predicate")
		}
		plan.key, err = replyGuardReadKey(raw)
		plan.kind = "daily-bbs"
	case strings.HasPrefix(s, replyGuardLockPrefix):
		body := strings.TrimPrefix(s, replyGuardLockPrefix)
		parts := strings.Split(body, " and (classid=")
		if len(parts) != 2 {
			return plan, replyGuardReadPending("lock site predicate")
		}
		plan.site, err = replyGuardRawInteger(legacy.TextFromString(parts[0]))
		if err != nil {
			return plan, err
		}
		parts = strings.Split(parts[1], " or classid=0) and lockuserid=")
		if len(parts) != 2 {
			return plan, replyGuardReadPending("lock class/user predicates")
		}
		plan.class, err = replyGuardRawInteger(legacy.TextFromString(parts[0]))
		if err != nil {
			return plan, err
		}
		plan.user, err = replyGuardRawInteger(legacy.TextFromString(parts[1]))
		plan.kind = "lock"
	default:
		return plan, replyGuardReadPending("original SELECT shape")
	}
	return plan, err
}

func concatGuardText(parts ...legacy.Text) legacy.Text {
	var out legacy.Text
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func replyGuardDateDiffSQL(clock string) string {
	return "DATEDIFF(DATE(" + visitDateTimeClockSQL(clock) + "),DATE(`redate`))"
}
func replyGuardReadSQL(plan replyGuardReadPlan, clock string) (string, []any) {
	switch plan.kind {
	case "today":
		return "SELECT `id`,`devid`,`redate`," + replyGuardDateDiffSQL(clock) + " AS `dd` FROM `wap_bbsre` WHERE `userid`=? AND `bookid`=?", []any{plan.user, plan.book}
	case "daily":
		return "SELECT `id`,`devid`,`redate`," + replyGuardDateDiffSQL(clock) + " AS `dd` FROM `wap_bbsre` WHERE `userid`=?", []any{plan.user}
	case "daily-bbs":
		return "SELECT `id`,`book_pub`,`book_date`,DATEDIFF(DATE(" + visitDateTimeClockSQL(clock) + "),DATE(`book_date`)) AS `dd` FROM `wap_bbs` WHERE `userid`=?", []any{plan.site}
	default:
		return "SELECT `lockdate`,`operdate`,DATE(" + visitDateTimeClockSQL(clock) + ") AS `today` FROM `user_lock` WHERE `siteid`=? AND (`classid`=? OR `classid`=0) AND `lockuserid`=?", []any{plan.site, plan.class, plan.user}
	}
}

type WAPReplyGuardDateArithmeticOverflow struct{}

func (*WAPReplyGuardDateArithmeticOverflow) Error() string {
	return "Arithmetic overflow error converting expression to data type datetime."
}
func (*WAPReplyGuardDateArithmeticOverflow) CLRType() string {
	return "System.Data.SqlClient.SqlException"
}
func (*WAPReplyGuardDateArithmeticOverflow) SQLNumber() int { return 8115 }

func replyGuardDateTime(value string) (time.Time, error) {
	d, err := time.Parse("2006-01-02 15:04:05.999999", value)
	if err != nil || d.Year() < 1753 || d.Year() > 9999 || d.Nanosecond()%1000000 != 0 {
		return time.Time{}, replyGuardReadPending("original DATETIME storage/range")
	}
	ms := d.Nanosecond() / 1000000
	if ms%10 != 0 && ms%10 != 3 && ms%10 != 7 {
		return time.Time{}, replyGuardReadPending("original DATETIME 300Hz storage")
	}
	return d, nil
}
func replyGuardDateAdd(value string, lock int64) (time.Time, error) {
	d, err := replyGuardDateTime(value)
	if err != nil {
		return time.Time{}, err
	}
	// SQL datetime+bigint converts the integer to datetime before addition.
	// A valid final date does not rescue an out-of-range intermediate date.
	if lock < -53690 || lock > 2958463 {
		return time.Time{}, &WAPReplyGuardDateArithmeticOverflow{}
	}
	added := d.AddDate(0, 0, int(lock))
	if added.Year() < 1753 || added.Year() > 9999 {
		return time.Time{}, &WAPReplyGuardDateArithmeticOverflow{}
	}
	return added, nil
}
func replyGuardCivilDay(d time.Time) int64 {
	return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC).Unix() / 86400
}

// This reader owns only a saved CommandDB handle and SELECT. SQL's GETDATE is
// lowered inside the same statement; no page/host clock is sampled here.
func (c *WAPBLLConnection) QueryWAPReplyGuard(ctx context.Context, command int32, source legacy.Text) (*auth.WAPCounterDataset, error) {
	if c == nil || c.CommandDB == nil {
		return nil, replyGuardReadPending("saved WapTool CommandDB")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	if command != 1 {
		return nil, replyGuardReadPending("CommandType.Text")
	}
	plan, err := planWAPReplyGuard(source)
	if err != nil {
		return nil, err
	}
	return queryWAPReplyGuardPlan(ctx, conn, plan)
}

func queryWAPReplyGuardPlan(ctx context.Context, conn *sql.Conn, plan replyGuardReadPlan) (*auth.WAPCounterDataset, error) {
	query, args := replyGuardReadSQL(plan, "CURRENT_TIMESTAMP(6)")
	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	want := []string{"id", "devid", "redate", "dd"}
	types := []string{"BIGINT", "VARCHAR", "DATETIME", "BIGINT"}
	nullable := []bool{false, true, true, true}
	if plan.kind == "daily-bbs" {
		want = []string{"id", "book_pub", "book_date", "dd"}
	}
	if plan.kind == "lock" {
		want = []string{"lockdate", "operdate", "today"}
		types = []string{"BIGINT", "DATETIME", "DATE"}
		nullable = []bool{false, false, true}
	}
	if !slices.Equal(names, want) {
		return nil, replyGuardReadPending("candidate projection")
	}
	columnTypes, err := rows.ColumnTypes()
	if err != nil {
		return nil, err
	}
	for i, t := range columnTypes {
		null, known := t.Nullable()
		if t.DatabaseTypeName() != types[i] || !known || null != nullable[i] {
			return nil, replyGuardReadPending("projection boxed type/nullability")
		}
	}
	var candidates [][]sql.NullString
	for rows.Next() {
		v := make([]sql.NullString, len(want))
		dest := make([]any, len(v))
		for i := range v {
			dest[i] = &v[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		candidates = append(candidates, v)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if plan.kind == "lock" {
		if len(candidates) > 1 {
			return nil, replyGuardReadPending("unordered user_lock first-row winner")
		}
		if len(candidates) == 0 {
			return auth.NewWAPCounterDataset(nil), nil
		}
		v := candidates[0]
		if !v[0].Valid || !v[1].Valid || !v[2].Valid {
			return nil, replyGuardReadPending("non-null lock/date clock")
		}
		lock, err := bbsHasReplyInteger(legacy.TextFromString(v[0].String))
		if err != nil {
			return nil, replyGuardReadPending("lockdate BIGINT storage")
		}
		added, err := replyGuardDateAdd(v[1].String, lock)
		if err != nil {
			return nil, err
		}
		today, err := time.Parse("2006-01-02", v[2].String)
		if err != nil || today.Format("2006-01-02") != v[2].String {
			return nil, replyGuardReadPending("SQL date clock representation")
		}
		dd := replyGuardCivilDay(added) - replyGuardCivilDay(today)
		return auth.NewWAPCounterDataset([]*auth.WAPCounterRow{{Cells: map[string]any{"lockdate": &auth.WAPCountInt64{Value: lock}, "dd": &auth.WAPCounterInt32{Value: int32(dd)}}}}), nil
	}
	var count int64
	var unresolved error
	for _, v := range candidates {
		if !v[1].Valid {
			continue
		}
		limit := 255
		if plan.kind == "daily-bbs" {
			limit = 50
		}
		if !utf8.ValidString(v[1].String) || len(legacy.TextFromString(v[1].String)) > limit {
			unresolved = replyGuardReadPending("candidate NVARCHAR storage")
			continue
		}
		key, err := bbsHasReplyKey(legacy.TextFromString(v[1].String))
		if err != nil {
			unresolved = replyGuardReadPending("candidate source-collation key")
			continue
		}
		if key != plan.key {
			continue
		}
		if !v[2].Valid {
			continue
		}
		if _, err := counterSmallDate(v[2].String); err != nil {
			return nil, replyGuardReadPending("original reply/post SMALLDATETIME storage")
		}
		if !v[3].Valid {
			return nil, replyGuardReadPending("DATEDIFF non-null dated candidate")
		}
		dd, err := bbsHasReplyInteger(legacy.TextFromString(v[3].String))
		if err != nil || dd < -2147483648 || dd > 2147483647 {
			return nil, replyGuardReadPending("DATEDIFF boxed Int32")
		}
		if dd >= 1 {
			continue
		}
		if !v[0].Valid {
			return nil, replyGuardReadPending("original non-null id")
		}
		if _, err := bbsHasReplyInteger(legacy.TextFromString(v[0].String)); err != nil {
			return nil, replyGuardReadPending("id BIGINT storage")
		}
		count++
	}
	if plan.kind == "today" && count > 0 {
		// Only Rows.Count is observed; do not fabricate TOP's id winner.
		return auth.NewWAPCounterDataset([]*auth.WAPCounterRow{{Cells: map[string]any{}}}), nil
	}
	if unresolved != nil {
		return nil, unresolved
	}
	if plan.kind == "today" {
		return auth.NewWAPCounterDataset(nil), nil
	}
	if count > 2147483647 {
		return nil, replyGuardReadPending("SQL count(id) Int32 overflow")
	}
	return auth.NewWAPCounterDataset([]*auth.WAPCounterRow{{Cells: map[string]any{"n": &auth.WAPCounterInt32{Value: int32(count)}}}}), nil
}
