package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"kelin-go/internal/legacy"
)

var ErrNativeMemberCountUnavailable = errors.New("native member Count storage unavailable")
var ErrNativeMemberCountUnconfirmed = errors.New("native member Count write unconfirmed")
var ErrNativeMemberCountRepairUnavailable = errors.New("native Count detail repair requires an approved Form_List migration")

type NativeMemberCountBinding = NativeMemberOnlineVisitBinding

type NativeMemberCountReceipt struct {
	Stage                string
	Attempted, Confirmed bool
	Affected             int64
}

type NativeMemberCountDaily struct {
	ID, SiteID, Types int64
	Date              time.Time
	Counters          [25]int64
	Marker            int64
}

// Cells retain SQL NULL and the original full row for a write/readback CAS.
type NativeMemberCountDailyRecord struct {
	Model NativeMemberCountDaily
	cells [30]sql.NullString
	owner *nativeMemberCountOperation
}

type NativeMemberCountDetail struct {
	SiteID, Types, BookID, UserID                    int64
	URL, WelcomeURL, From, Search, SearchKey, UA     legacy.Text
	Browser, IP, City1, City2, Network, Mobile, GUID legacy.Text
	ClassName, Title                                 legacy.Text
	Date                                             time.Time
	Marker                                           int64
}

type NativeMemberCountDetailError struct {
	RepairRequired bool
	Cause          error
}

func (e *NativeMemberCountDetailError) Error() string { return "native Count detail INSERT failed" }
func (e *NativeMemberCountDetailError) Unwrap() error { return e.Cause }

type NativeMemberCountOperation interface {
	ReadDaily(int64, int64) (*NativeMemberCountDailyRecord, NativeMemberCountReceipt, error)
	SaveDaily(*NativeMemberCountDailyRecord, NativeMemberCountDaily) (int64, NativeMemberCountReceipt, error)
	AddSiteTotals(legacy.Text, int64, bool) (NativeMemberCountReceipt, error)
	InsertDetail(NativeMemberCountDetail) (NativeMemberCountReceipt, error)
	Close() error
}

type NativeMemberCountStore interface {
	OpenNativeMemberCount(context.Context, NativeMemberCountBinding) (NativeMemberCountOperation, error)
}

type NativeMemberCountRepository struct {
	DB      *sql.DB
	Timeout time.Duration
	Binding NativeMemberCountBinding
}

var nativeMemberCountColumns = []string{"id", "siteid", "types", "everyDate", "PV", "UV", "VV", "IP",
	"SH_google", "SH_soso", "SH_baidu", "SH_sogou", "SH_yahoo", "SH_bing", "SH_youdao", "SH_gougou",
	"CT_beijing", "CT_shanghai", "CT_guangzhou", "CT_shenzhen", "NT_ChinaMobile", "NT_ChinaUnicom", "NT_ChinaTelecom",
	"BS_Safari", "BS_Chrome", "BS_Opera", "BS_IE", "BS_UC", "BS_QQ", "HangBiaoShi"}

var nativeMemberCountDetailColumns = []string{"id", "siteid", "types", "bookid", "localURL", "welcomeURL", "fromTypes", "search", "searchKey", "UA",
	"browser", "IP", "city1", "city2", "net", "everyDate", "HangBiaoShi", "mobile", "cookies", "userid", "classname", "book_title"}

var nativeMemberCountTotalsColumns = []string{"startcount", "vid", "vtoday", "vyestaday", "vtotal", "vstarttime", "vdate", "vtotal1", "vip", "vmonth",
	"vnowmonth", "vpremonth", "vyear", "vnowyear", "vweek", "vweeknum", "vuser", "vpass", "vemail", "vtitle", "vurl", "vcontent", "vbanzhu", "vregtime", "HangBiaoShi"}

func nativeCountProjection(columns []string, dates map[string]bool) string {
	parts := make([]string, len(columns))
	for n, column := range columns {
		parts[n] = "`" + column + "`"
		if dates[column] {
			parts[n] = "DATE_FORMAT(`" + column + "`,'%Y-%m-%d %H:%i:%s.%f') AS `" + column + "`"
		}
	}
	return strings.Join(parts, ",")
}

var nativeMemberCountDailyProjection = nativeCountProjection(nativeMemberCountColumns, map[string]bool{"everyDate": true})
var nativeMemberCountDetailProjection = nativeCountProjection(nativeMemberCountDetailColumns, map[string]bool{"everyDate": true})
var nativeMemberCountTotalsProjection = nativeCountProjection(nativeMemberCountTotalsColumns, map[string]bool{"vstarttime": true, "vdate": true, "vregtime": true})

// Both rows are in the same current-day interval. Range predicates preserve
// the minimum-ID duplicate rule while allowing the existing date index.
const nativeMemberCountCleanupSQL = "DELETE `a` FROM `wap_vcount_everydate` AS `a` JOIN `wap_vcount_everydate` AS `b` ON `b`.`siteid`=`a`.`siteid` AND `b`.`types`=`a`.`types` AND `b`.`everyDate`>=CURRENT_DATE() AND `b`.`everyDate`<CURRENT_DATE()+INTERVAL 1 DAY AND `b`.`id`<`a`.`id` WHERE `a`.`siteid`=? AND `a`.`types`=? AND `a`.`everyDate`>=CURRENT_DATE() AND `a`.`everyDate`<CURRENT_DATE()+INTERVAL 1 DAY"

var nativeMemberCountReadSQL = "SELECT " + nativeMemberCountDailyProjection + " FROM `wap_vcount_everydate` WHERE `siteid`=? AND `types`=? AND `everyDate`>=CURRENT_DATE() AND `everyDate`<CURRENT_DATE()+INTERVAL 1 DAY ORDER BY `id`"
var nativeMemberCountReadIDSQL = "SELECT " + nativeMemberCountDailyProjection + " FROM `wap_vcount_everydate` WHERE `id`=?"
var nativeMemberCountInsertSQL = "INSERT INTO `wap_vcount_everydate` (`" + strings.Join(nativeMemberCountColumns[1:], "`,`") + "`) VALUES (" + strings.TrimSuffix(strings.Repeat("?,", 29), ",") + ")"
var nativeMemberCountDetailInsertSQL = "INSERT INTO `wap_vcount_detail` (`" + strings.Join(nativeMemberCountDetailColumns[1:], "`,`") + "`) VALUES (" + strings.TrimSuffix(strings.Repeat("?,", 21), ",") + ")"
var nativeMemberCountDetailReadSQL = "SELECT " + nativeMemberCountDetailProjection + " FROM `wap_vcount_detail` WHERE `id`=?"
var nativeMemberCountTotalsReadSQL = "SELECT " + nativeMemberCountTotalsProjection + " FROM `vcount` WHERE " + vcountVisitStoredKeySQL("`vuser`") + "=CAST(? AS BINARY) ORDER BY `vid`"

func nativeCountCAS(columns []string, dates map[string]bool) string {
	parts := make([]string, len(columns))
	for n, column := range columns {
		name := "`" + column + "`"
		if dates[column] {
			name = "DATE_FORMAT(" + name + ",'%Y-%m-%d %H:%i:%s.%f')"
		}
		parts[n] = "BINARY " + name + " <=> BINARY ?"
	}
	return strings.Join(parts, " AND ")
}

var nativeMemberCountUpdateSQL = func() string {
	parts := make([]string, 29)
	for n, name := range nativeMemberCountColumns[1:] {
		parts[n] = "`" + name + "`=?"
	}
	return "UPDATE `wap_vcount_everydate` SET " + strings.Join(parts, ",") + " WHERE " + nativeCountCAS(nativeMemberCountColumns, map[string]bool{"everyDate": true})
}()

type nativeMemberCountOperation struct {
	mu                   sync.Mutex
	conn                 *sql.Conn
	ctx                  context.Context
	cancel               context.CancelFunc
	storage              NativeMemberCountRepository
	phase                int
	site, types, savedID int64
}

func (r NativeMemberCountRepository) OpenNativeMemberCount(ctx context.Context, binding NativeMemberCountBinding) (NativeMemberCountOperation, error) {
	if ctx == nil || r.DB == nil || r.Timeout <= 0 || r.Binding != binding || binding.ServerUUID == "" || binding.Schema == "" || binding.Actor == "" {
		return nil, ErrNativeMemberCountUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	conn, err := r.DB.Conn(ctx)
	if err != nil {
		cancel()
		return nil, err
	}
	op := &nativeMemberCountOperation{conn: conn, ctx: ctx, cancel: cancel, storage: r}
	if err := op.guard(); err != nil {
		return nil, errors.Join(err, op.Close())
	}
	return op, nil
}

func (o *nativeMemberCountOperation) guard() error {
	var server, catalog, actor, client, connection, results, zone, roles, mode string
	var auto int
	if err := o.conn.QueryRowContext(o.ctx, nativeMemberOnlineBindingSQL).Scan(&server, &catalog, &actor, &auto, &client, &connection, &results, &zone, &roles, &mode); err != nil {
		return err
	}
	b := o.storage.Binding
	if server != b.ServerUUID || catalog != b.Schema || actor != b.Actor || auto != 1 || client != "utf8mb4" || connection != "utf8mb4" || results != "utf8mb4" || zone != "+08:00" || roles != "NONE" ||
		!slices.Contains(strings.Split(mode, ","), "STRICT_TRANS_TABLES") && !slices.Contains(strings.Split(mode, ","), "STRICT_ALL_TABLES") {
		return ErrNativeMemberCountUnavailable
	}
	if err := guardNativeMemberCountTable(o.ctx, o.conn, "wap_vcount_everydate", catalog); err != nil {
		return err
	}
	if err := guardWAPWriteTableMetadata(o.ctx, o.conn, "vcount", func(ddl string) bool { return onlineVisitDDLProven("vcount", ddl) }, catalog); err != nil {
		return err
	}
	var foreign int
	if err := o.conn.QueryRowContext(o.ctx, "SELECT COUNT(*) FROM information_schema.REFERENTIAL_CONSTRAINTS WHERE (CONSTRAINT_SCHEMA=DATABASE() AND TABLE_NAME IN ('wap_vcount_everydate','vcount')) OR (UNIQUE_CONSTRAINT_SCHEMA=DATABASE() AND REFERENCED_TABLE_NAME IN ('wap_vcount_everydate','vcount'))").Scan(&foreign); err != nil {
		return err
	}
	if foreign != 0 {
		return ErrNativeMemberCountUnavailable
	}
	return nil
}

func (o *nativeMemberCountOperation) ready(phase int) error {
	if o.conn == nil || o.phase != phase {
		return ErrNativeMemberCountUnavailable
	}
	return o.ctx.Err()
}

func (o *nativeMemberCountOperation) Close() error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.conn == nil {
		return nil
	}
	err := o.conn.Close()
	o.conn = nil
	o.cancel()
	return err
}

func nativeCountReadCells(ctx context.Context, conn *sql.Conn, query string, columns []string, args ...any) ([][]sql.NullString, error) {
	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	actual, err := rows.Columns()
	if err != nil || !slices.Equal(actual, columns) {
		return nil, errors.Join(ErrNativeMemberCountUnavailable, err)
	}
	var out [][]sql.NullString
	for rows.Next() {
		cells := make([]sql.NullString, len(columns))
		dest := make([]any, len(columns))
		for n := range cells {
			dest[n] = &cells[n]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		out = append(out, cells)
	}
	return out, errors.Join(rows.Err(), rows.Close())
}

func nativeCountNumber(cell sql.NullString) (int64, error) {
	if !cell.Valid {
		return 0, ErrNativeMemberCountUnavailable
	}
	n, err := strconv.ParseInt(cell.String, 10, 64)
	if err != nil || strconv.FormatInt(n, 10) != cell.String {
		return 0, ErrNativeMemberCountUnavailable
	}
	return n, nil
}

func nativeCountParseDaily(cells []sql.NullString, owner *nativeMemberCountOperation) (*NativeMemberCountDailyRecord, error) {
	if len(cells) != 30 {
		return nil, ErrNativeMemberCountUnavailable
	}
	r := &NativeMemberCountDailyRecord{owner: owner}
	copy(r.cells[:], cells)
	var err error
	for n, target := range []*int64{&r.Model.ID, &r.Model.SiteID, &r.Model.Types} {
		*target, err = nativeCountNumber(cells[n])
		if err != nil {
			return nil, err
		}
	}
	if r.Model.ID <= 0 || r.Model.SiteID <= 0 || !cells[3].Valid {
		return nil, ErrNativeMemberCountUnavailable
	}
	r.Model.Date, err = time.ParseInLocation("2006-01-02 15:04:05.000000", cells[3].String, legacy.Shanghai())
	if err != nil || r.Model.Date.Nanosecond()%1000000 != 0 {
		return nil, ErrNativeMemberCountUnavailable
	}
	for n := range r.Model.Counters {
		r.Model.Counters[n], err = nativeCountNumber(cells[n+4])
		if err != nil {
			return nil, err
		}
	}
	if cells[29].Valid {
		r.Model.Marker, err = nativeCountNumber(cells[29])
		if err != nil {
			return nil, err
		}
	}
	if r.Model.Marker < math.MinInt32 || r.Model.Marker > math.MaxInt32 {
		return nil, ErrNativeMemberCountUnavailable
	}
	return r, nil
}

func (o *nativeMemberCountOperation) ReadDaily(siteID, types int64) (*NativeMemberCountDailyRecord, NativeMemberCountReceipt, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	receipt := NativeMemberCountReceipt{Stage: "daily duplicate cleanup"}
	if err := o.ready(0); err != nil {
		return nil, receipt, err
	}
	if siteID <= 0 || types < 0 {
		return nil, receipt, ErrNativeMemberCountUnavailable
	}
	// A failed stage cannot be replayed on this lease, including uncertain SQL.
	o.phase = -1
	receipt.Attempted = true
	written, err := o.conn.ExecContext(o.ctx, nativeMemberCountCleanupSQL, siteID, types)
	if err != nil {
		return nil, receipt, err
	}
	receipt.Affected, err = written.RowsAffected()
	if err != nil || receipt.Affected < 0 {
		return nil, receipt, errors.Join(ErrNativeMemberCountUnconfirmed, err)
	}
	cells, err := nativeCountReadCells(o.ctx, o.conn, nativeMemberCountReadSQL, nativeMemberCountColumns, siteID, types)
	if err != nil || len(cells) > 1 {
		return nil, receipt, errors.Join(ErrNativeMemberCountUnconfirmed, err)
	}
	receipt.Confirmed = true
	o.site, o.types, o.phase = siteID, types, 1
	if len(cells) == 0 {
		return nil, receipt, nil
	}
	r, err := nativeCountParseDaily(cells[0], o)
	if err != nil || r.Model.SiteID != siteID || r.Model.Types != types {
		o.phase = -1
		return nil, receipt, errors.Join(ErrNativeMemberCountUnavailable, err)
	}
	return r, receipt, nil
}

// SqlDbType.DateTime rounds to 1/300-second storage; preserve its displayed
// .000/.003/.007 pattern before binding the witnessed MySQL DATETIME(3).
func nativeCountDateArgument(value time.Time) (string, error) {
	d := value.In(legacy.Shanghai())
	if d.Year() < 1753 || d.Year() > 9999 {
		return "", ErrNativeMemberCountUnavailable
	}
	ticks := (int64(d.Nanosecond())*300 + 500000000) / 1000000000
	ms := (ticks*1000 + 150) / 300
	d = d.Truncate(time.Second).Add(time.Duration(ms) * time.Millisecond)
	if d.Year() > 9999 {
		return "", ErrNativeMemberCountUnavailable
	}
	return d.Format("2006-01-02 15:04:05.000"), nil
}

func nativeCountDailyValues(row NativeMemberCountDaily) ([]any, [30]sql.NullString, error) {
	var expected [30]sql.NullString
	date, err := nativeCountDateArgument(row.Date)
	if err != nil || row.SiteID <= 0 || row.Types < 0 || row.Marker < math.MinInt32 || row.Marker > math.MaxInt32 {
		return nil, expected, ErrNativeMemberCountUnavailable
	}
	values := []any{row.SiteID, row.Types, date}
	for _, count := range row.Counters {
		values = append(values, count)
	}
	values = append(values, row.Marker)
	for n, value := range values {
		text := fmt.Sprint(value)
		if n == 2 {
			text += "000"
		}
		expected[n+1] = sql.NullString{String: text, Valid: true}
	}
	return values, expected, nil
}

func nativeCountCellArgs(cells []sql.NullString) []any {
	args := make([]any, len(cells))
	for n, cell := range cells {
		if cell.Valid {
			args[n] = cell.String
		}
	}
	return args
}

func (o *nativeMemberCountOperation) SaveDaily(before *NativeMemberCountDailyRecord, row NativeMemberCountDaily) (int64, NativeMemberCountReceipt, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	receipt := NativeMemberCountReceipt{Stage: "daily save"}
	if err := o.ready(1); err != nil {
		return 0, receipt, err
	}
	if row.SiteID != o.site || row.Types != o.types || before != nil && (before.owner != o || before.Model.ID != row.ID || before.Model.SiteID != row.SiteID || before.Model.Types != row.Types) || before == nil && row.ID != 0 {
		return 0, receipt, ErrNativeMemberCountUnavailable
	}
	values, expected, err := nativeCountDailyValues(row)
	if err != nil {
		return 0, receipt, err
	}
	query := nativeMemberCountInsertSQL
	if before != nil {
		query = nativeMemberCountUpdateSQL
		values = append(values, nativeCountCellArgs(before.cells[:])...)
	}
	if before == nil {
		if err := guardWAPVisitInsertIdentity(o.ctx, o.conn); err != nil {
			return 0, receipt, err
		}
	}
	o.phase = -1
	receipt.Attempted = true
	written, err := o.conn.ExecContext(o.ctx, query, values...)
	if err != nil {
		return 0, receipt, err
	}
	receipt.Affected, err = written.RowsAffected()
	if err != nil || receipt.Affected < 0 || receipt.Affected > 1 {
		return 0, receipt, errors.Join(ErrNativeMemberCountUnconfirmed, err)
	}
	id := row.ID
	if before == nil {
		id, err = written.LastInsertId()
		if err != nil || id <= 0 || id > math.MaxInt32 || receipt.Affected != 1 {
			return 0, receipt, errors.Join(ErrNativeMemberCountUnconfirmed, err)
		}
	}
	cells, err := nativeCountReadCells(o.ctx, o.conn, nativeMemberCountReadIDSQL, nativeMemberCountColumns, id)
	expected[0] = sql.NullString{String: strconv.FormatInt(id, 10), Valid: true}
	if receipt.Affected == 0 && (before == nil || !slices.Equal(before.cells[:], expected[:])) {
		return 0, receipt, ErrNativeMemberCountUnconfirmed
	}
	if err != nil || len(cells) != 1 || !slices.Equal(cells[0], expected[:]) {
		return 0, receipt, errors.Join(ErrNativeMemberCountUnconfirmed, err)
	}
	// An UPDATE may legitimately change zero cells. Full readback, not merely
	// affected=0, proves a no-op; mismatched CAS cannot be promoted to success.
	receipt.Confirmed = true
	o.phase, o.savedID = 2, id
	return id, receipt, nil
}

func nativeCountCheckedAdd(cell sql.NullString, increment int64) (sql.NullString, error) {
	if !cell.Valid {
		return cell, nil
	}
	n, err := nativeCountNumber(cell)
	if err != nil || increment > 0 && n > math.MaxInt64-increment || increment < 0 && n < math.MinInt64-increment {
		return sql.NullString{}, ErrNativeMemberCountUnconfirmed
	}
	return sql.NullString{String: strconv.FormatInt(n+increment, 10), Valid: true}, nil
}

func (o *nativeMemberCountOperation) AddSiteTotals(owner legacy.Text, pages int64, first bool) (NativeMemberCountReceipt, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	receipt := NativeMemberCountReceipt{Stage: "site totals"}
	if err := o.ready(2); err != nil {
		return receipt, err
	}
	key, err := wapVuserComparisonKey(owner.String())
	if owner == nil || err != nil {
		return receipt, ErrNativeMemberCountUnavailable
	}
	cells, err := nativeCountReadCells(o.ctx, o.conn, nativeMemberCountTotalsReadSQL, nativeMemberCountTotalsColumns, key)
	if err != nil || len(cells) > 1 {
		return receipt, errors.Join(ErrNativeMemberCountUnconfirmed, err)
	}
	if len(cells) == 0 {
		query := "UPDATE `vcount` SET `vtotal`=CAST(`vtotal` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0))"
		if first {
			query += ",`vtotal1`=CAST(`vtotal1` AS DECIMAL(38,0))+1"
		}
		query += " WHERE " + vcountVisitStoredKeySQL("`vuser`") + "=CAST(? AS BINARY)"
		o.phase, receipt.Attempted = -1, true
		written, err := o.conn.ExecContext(o.ctx, query, pages, key)
		if err != nil {
			return receipt, err
		}
		receipt.Affected, err = written.RowsAffected()
		if err != nil || receipt.Affected != 0 {
			return receipt, errors.Join(ErrNativeMemberCountUnconfirmed, err)
		}
		fresh, err := nativeCountReadCells(o.ctx, o.conn, nativeMemberCountTotalsReadSQL, nativeMemberCountTotalsColumns, key)
		if err != nil || len(fresh) != 0 {
			return receipt, errors.Join(ErrNativeMemberCountUnconfirmed, err)
		}
		receipt.Confirmed, o.phase = true, 3
		return receipt, nil
	}
	before := cells[0]
	vid, err := nativeCountNumber(before[1])
	if err != nil || vid <= 0 {
		return receipt, ErrNativeMemberCountUnavailable
	}
	expected := slices.Clone(before)
	expected[4], err = nativeCountCheckedAdd(before[4], pages)
	if err != nil {
		return receipt, err
	}
	query := "UPDATE `vcount` SET `vtotal`=CAST(`vtotal` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0))"
	args := []any{pages}
	if first {
		expected[7], err = nativeCountCheckedAdd(before[7], 1)
		if err != nil {
			return receipt, err
		}
		query += ",`vtotal1`=CAST(`vtotal1` AS DECIMAL(38,0))+1"
	}
	query += " WHERE " + nativeCountCAS(nativeMemberCountTotalsColumns, map[string]bool{"vstarttime": true, "vdate": true, "vregtime": true})
	args = append(args, nativeCountCellArgs(before)...)
	o.phase = -1
	receipt.Attempted = true
	written, err := o.conn.ExecContext(o.ctx, query, args...)
	if err != nil {
		return receipt, err
	}
	receipt.Affected, err = written.RowsAffected()
	if err != nil || receipt.Affected < 0 || receipt.Affected > 1 {
		return receipt, errors.Join(ErrNativeMemberCountUnconfirmed, err)
	}
	if receipt.Affected == 0 && !slices.Equal(before, expected) {
		return receipt, ErrNativeMemberCountUnconfirmed
	}
	fresh, err := nativeCountReadCells(o.ctx, o.conn, nativeMemberCountTotalsReadSQL, nativeMemberCountTotalsColumns, key)
	if err != nil || len(fresh) != 1 || !slices.Equal(fresh[0], expected) {
		return receipt, errors.Join(ErrNativeMemberCountUnconfirmed, err)
	}
	receipt.Confirmed, o.phase = true, 3
	return receipt, nil
}

func (o *nativeMemberCountOperation) InsertDetail(row NativeMemberCountDetail) (NativeMemberCountReceipt, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	receipt := NativeMemberCountReceipt{Stage: "detail insert"}
	if err := o.ready(3); err != nil {
		return receipt, err
	}
	if row.SiteID != o.site || row.Types != o.types || row.BookID != o.savedID || row.UserID < 0 || row.Marker < math.MinInt32 || row.Marker > math.MaxInt32 {
		return receipt, ErrNativeMemberCountUnavailable
	}
	if err := guardNativeMemberCountTable(o.ctx, o.conn, "wap_vcount_detail", o.storage.Binding.Schema); err != nil {
		return receipt, err
	}
	if err := guardWAPVisitInsertIdentity(o.ctx, o.conn); err != nil {
		return receipt, err
	}
	date, err := nativeCountDateArgument(row.Date)
	if err != nil {
		return receipt, err
	}
	values := []any{row.SiteID, row.Types, row.BookID}
	for _, text := range []legacy.Text{row.URL, row.WelcomeURL, row.From, row.Search, row.SearchKey, row.UA, row.Browser, row.IP, row.City1, row.City2, row.Network} {
		if text == nil {
			values = append(values, nil)
		} else if !slices.Equal(text, legacy.TextFromString(text.String())) {
			return receipt, ErrNativeMemberCountUnavailable
		} else {
			values = append(values, text.String())
		}
	}
	values = append(values, date, row.Marker)
	for _, text := range []legacy.Text{row.Mobile, row.GUID} {
		if text == nil {
			values = append(values, nil)
		} else if !slices.Equal(text, legacy.TextFromString(text.String())) {
			return receipt, ErrNativeMemberCountUnavailable
		} else {
			values = append(values, text.String())
		}
	}
	for _, text := range []legacy.Text{row.ClassName, row.Title} {
		if text != nil && !slices.Equal(text, legacy.TextFromString(text.String())) {
			return receipt, ErrNativeMemberCountUnavailable
		}
	}
	values = append(values, row.UserID, row.ClassName.String(), row.Title.String())
	o.phase = -1
	receipt.Attempted = true
	written, err := o.conn.ExecContext(o.ctx, nativeMemberCountDetailInsertSQL, values...)
	if err != nil {
		return receipt, &NativeMemberCountDetailError{RepairRequired: strings.Index(err.Error(), "classname") > 0, Cause: err}
	}
	receipt.Affected, err = written.RowsAffected()
	if err != nil || receipt.Affected != 1 {
		return receipt, errors.Join(ErrNativeMemberCountUnconfirmed, err)
	}
	id, err := written.LastInsertId()
	if err != nil || id <= 0 {
		return receipt, errors.Join(ErrNativeMemberCountUnconfirmed, err)
	}
	fresh, err := nativeCountReadCells(o.ctx, o.conn, nativeMemberCountDetailReadSQL, nativeMemberCountDetailColumns, id)
	expected := []sql.NullString{{String: strconv.FormatInt(id, 10), Valid: true}}
	for n, value := range values {
		cell := sql.NullString{Valid: value != nil}
		if value != nil {
			cell.String = fmt.Sprint(value)
			if n == 14 {
				cell.String += "000"
			}
		}
		expected = append(expected, cell)
	}
	if err != nil || len(fresh) != 1 || !slices.Equal(fresh[0], expected) {
		return receipt, errors.Join(ErrNativeMemberCountUnconfirmed, err)
	}
	receipt.Confirmed, o.phase = true, 4
	return receipt, nil
}
