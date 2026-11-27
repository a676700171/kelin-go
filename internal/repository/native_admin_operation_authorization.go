package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var (
	ErrNativeAdminOperationStorageConflict = errors.New("native admin operation row changed or is ambiguous")
	ErrNativeAdminOperationStoragePending  = errors.New("native admin operation storage is unavailable")
)

// Construct this per request from the real authenticated user/site and request.
// Key-only authorization lacks the nickname, owner, level rule and request data
// required by Visit; missing input must not turn Visit into a successful no-op.
type NativeAdminOperationVisitInput struct {
	Key                           auth.NativeAdminOperationKey
	Nickname, Owner, LevelRegular legacy.Text
	ClassID                       int64
	UserAgent                     string
	Referer                       legacy.Text
}

type NativeAdminOperationRepository struct {
	Runtime    *WAPBLLRuntime
	Instance   legacy.Text
	VisitInput *NativeAdminOperationVisitInput
	Now        func() time.Time
}

// Earlier Visit statements are independent autocommit operations. A later
// failure must not be described as a rollback or retried as a complete Visit.
type NativeAdminOperationVisitError struct {
	Stage             string
	ConfirmedCommands int
	Cause             error
}

func (e *NativeAdminOperationVisitError) Error() string {
	return fmt.Sprintf("native admin Visit failed at %s after %d confirmed commands: %v", e.Stage, e.ConfirmedCommands, e.Cause)
}

func (e *NativeAdminOperationVisitError) Unwrap() error { return e.Cause }

var _ auth.NativeAdminOperationStore = NativeAdminOperationRepository{}

type nativeAdminOperationRow struct {
	ID     int64
	IP     string
	Flag   sql.NullString
	Nick   sql.NullString
	Class  sql.NullInt64
	Action sql.NullString
}

const nativeAdminOperationReadSQL = "SELECT `fid`,`fip`,`SubMoneyFlag`,`nickname`,`classid`,`classname` FROM `fcount` WHERE `fuserid`=? AND `userid`=?"
const nativeAdminOperationScopeSQL = "CASE WHEN `fuserid`=? AND `userid`=? THEN CASE WHEN `fip` IS NULL THEN 0 WHEN CHAR_LENGTH(`fip`)<=200 AND NOT REGEXP_LIKE(`fip`,'[^-a-fA-F0-9.: ]','c') THEN CAST(LOWER(RTRIM(`fip`)) AS BINARY)=CAST(? AS BINARY) ELSE CAST(JSON_EXTRACT(CONCAT('KELIN_FCOUNT_COMPARISON_PENDING:',`fip`),'$') AS SIGNED) END ELSE 0 END"
const nativeAdminOperationAppendSQL = "UPDATE `fcount` SET `SubMoneyFlag`=? WHERE (" + nativeAdminOperationScopeSQL + ") AND BINARY `SubMoneyFlag` <=> BINARY ?"

var nativeAdminOperationVisitSQL = "UPDATE `fcount` SET `userid`=?,`nickname`=?,`classid`=?,`classname`=?,`ftime`=" + visitSmallClockSQL("CURRENT_TIMESTAMP(6)") + " WHERE " + nativeAdminOperationScopeSQL
var nativeAdminOperationInsertSQL = "INSERT INTO `fcount` (`fuser`,`fyear`,`fmonth`,`fday`,`fweek`,`fweeknum`,`fhour`,`fsystem`,`fwindows`,`furl`,`fip`,`userid`,`nickname`,`classname`,`fuserid`,`classid`,`ftime`) SELECT ?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?," + visitSmallClockSQL("CURRENT_TIMESTAMP(6)") + " WHERE NOT EXISTS (SELECT 1 FROM `fcount` WHERE " + nativeAdminOperationScopeSQL + ")"
var nativeAdminOperationOnlineUserSQL = "UPDATE `user` SET `LastLoginTime`=" + visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)") + ",`LoginTimes`=CAST(`LoginTimes` AS DECIMAL(38,0))+?,`expR`=CAST(`expR` AS DECIMAL(38,0))+? WHERE `userid`=?"
var nativeAdminOperationNewUserSQL = "UPDATE `user` SET `LastLoginIP`=?,`LoginTimes`=CAST(`LoginTimes` AS DECIMAL(38,0))+100,`LastLoginTime`=" + visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)") + " WHERE `userid`=?"

func nativeAdminOperationPending(stage string) error {
	return fmt.Errorf("%w: %s", ErrNativeAdminOperationStoragePending, stage)
}

func nativeAdminOperationKey(key auth.NativeAdminOperationKey) (string, error) {
	if key.SiteID <= 0 || key.UserID <= 0 || !utf8.ValidString(key.IP) || len(legacy.TextFromString(key.IP)) > 200 {
		return "", nativeAdminOperationPending("authenticated site/user/IP")
	}
	return fcountFlagComparisonKey(legacy.TextFromString(key.IP))
}

func (r NativeAdminOperationRepository) open(ctx context.Context, foundRows bool) (*sql.Conn, context.Context, context.CancelFunc, error) {
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	if r.Runtime == nil || r.Runtime.Resolve == nil {
		return nil, ctx, cancel, nativeAdminOperationPending("provider")
	}
	connection, err := r.Runtime.Resolve(r.Instance)
	if err != nil {
		return nil, ctx, cancel, err
	}
	if connection == nil || connection.CommandDB == nil || foundRows && !connection.userVisitWriteFoundRows {
		return nil, ctx, cancel, nativeAdminOperationPending("CommandDB/matched-row capability")
	}
	conn, err := connection.CommandDB.Conn(ctx)
	return conn, ctx, cancel, err
}

func guardNativeAdminOperation(ctx context.Context, conn *sql.Conn, table string) error {
	// Reuse the current dispatcher's complete old/online witnesses; no new DDL
	// or table/default normalization is admitted by this native adapter.
	proven := visitCommandDDLProven(userVisitWritePlan{table: table})
	if proven == nil {
		return nativeAdminOperationPending("complete table witness")
	}
	if err := guardWAPVisitWrite(ctx, conn, table, proven); err != nil {
		return fmt.Errorf("%w: %w", ErrNativeAdminOperationStoragePending, err)
	}
	return nil
}

func readNativeAdminOperation(ctx context.Context, conn *sql.Conn, key auth.NativeAdminOperationKey) (*nativeAdminOperationRow, error) {
	ip, err := nativeAdminOperationKey(key)
	if err != nil {
		return nil, err
	}
	rows, err := conn.QueryContext(ctx, nativeAdminOperationReadSQL, key.SiteID, key.UserID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !slices.Equal(columns, []string{"fid", "fip", "SubMoneyFlag", "nickname", "classid", "classname"}) {
		return nil, nativeAdminOperationPending("full operation projection")
	}
	var selected *nativeAdminOperationRow
	for rows.Next() {
		var id sql.NullInt64
		var address, flag, nick, action sql.NullString
		var class sql.NullInt64
		if err := rows.Scan(&id, &address, &flag, &nick, &class, &action); err != nil {
			return nil, err
		}
		if !address.Valid {
			continue
		}
		if !utf8.ValidString(address.String) || len(legacy.TextFromString(address.String)) > 200 {
			return nil, nativeAdminOperationPending("stored IP domain")
		}
		stored, err := fcountFlagComparisonKey(legacy.TextFromString(address.String))
		if err != nil {
			return nil, err
		}
		if stored != ip {
			continue
		}
		if selected != nil {
			return nil, ErrNativeAdminOperationStorageConflict
		}
		if !id.Valid || flag.Valid && !utf8.ValidString(flag.String) || nick.Valid && !utf8.ValidString(nick.String) || action.Valid && !utf8.ValidString(action.String) {
			return nil, nativeAdminOperationPending("stored operation value domain")
		}
		selected = &nativeAdminOperationRow{ID: id.Int64, IP: address.String, Flag: flag, Nick: nick, Class: class, Action: action}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return selected, nil
}

func (r NativeAdminOperationRepository) ReadAdminOperationFlag(ctx context.Context, key auth.NativeAdminOperationKey) (legacy.Text, error) {
	if _, err := nativeAdminOperationKey(key); err != nil {
		return nil, err
	}
	conn, ctx, cancel, err := r.open(ctx, false)
	defer cancel()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if err := guardNativeAdminOperation(ctx, conn, "fcount"); err != nil {
		return nil, err
	}
	row, err := readNativeAdminOperation(ctx, conn, key)
	if err != nil {
		return nil, err
	}
	if row == nil || !row.Flag.Valid {
		return legacy.Text{}, nil // Original no-row/DBNull.ToString gives empty.
	}
	return legacy.TextFromString(row.Flag.String), nil
}

func (r NativeAdminOperationRepository) AppendAdminOperationApproval(ctx context.Context, key auth.NativeAdminOperationKey, old legacy.Text) (bool, error) {
	if _, err := nativeAdminOperationKey(key); err != nil {
		return false, err
	}
	if old == nil || !replyAddWellFormed(old) {
		return false, nativeAdminOperationPending("old approval flag UTF16")
	}
	newFlag, err := legacy.ClassSQLText(append(slices.Clone(old), legacy.TextFromString("ADMPASS,")...), 0)
	if err != nil {
		return false, err
	}
	conn, ctx, cancel, err := r.open(ctx, true)
	defer cancel()
	if err != nil {
		return false, err
	}
	defer conn.Close()
	if err := guardNativeAdminOperation(ctx, conn, "fcount"); err != nil {
		return false, err
	}
	var packet int64
	if err := conn.QueryRowContext(ctx, "SELECT @@session.max_allowed_packet").Scan(&packet); err != nil {
		return false, err
	}
	if int64(len(newFlag))*4+4096 >= packet {
		return false, nativeAdminOperationPending("approval packet budget")
	}
	row, err := readNativeAdminOperation(ctx, conn, key)
	if err != nil {
		return false, err
	}
	if row == nil || !slices.Equal(legacy.TextFromString(row.Flag.String), old) {
		return false, ErrNativeAdminOperationStorageConflict
	}
	ip, _ := nativeAdminOperationKey(key)
	result, err := conn.ExecContext(ctx, nativeAdminOperationAppendSQL, newFlag, key.SiteID, key.UserID, ip, row.Flag)
	if err != nil {
		return false, fmt.Errorf("%w: %w", auth.ErrNativeAdminOperationUnconfirmed, err)
	}
	count, err := result.RowsAffected()
	if err != nil || count != 1 {
		if err == nil {
			err = ErrNativeAdminOperationStorageConflict
		}
		return false, fmt.Errorf("%w: %w", auth.ErrNativeAdminOperationUnconfirmed, err)
	}
	fresh, err := readNativeAdminOperation(ctx, conn, key)
	if err != nil || fresh == nil || fresh.ID != row.ID || fresh.IP != row.IP || !fresh.Flag.Valid || fresh.Flag.String != newFlag {
		if err == nil {
			err = ErrNativeAdminOperationStorageConflict
		}
		return false, fmt.Errorf("%w: %w", auth.ErrNativeAdminOperationUnconfirmed, err)
	}
	return true, nil
}

func nativeAdminVisitText(value legacy.Text, width int) (string, error) {
	if value == nil {
		value = legacy.Text{}
	}
	wire, err := legacy.EncodeSQLVarCharCP936(value)
	if err != nil || len(wire) > 8000 {
		return "", nativeAdminOperationPending("Visit original text encoding/width")
	}
	return legacy.ClassSQLText(value, width)
}

func nativeAdminVisitWrite(ctx context.Context, conn *sql.Conn, query string, args ...any) error {
	result, err := conn.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("%w: Visit command may have run: %w", auth.ErrNativeAdminOperationUnconfirmed, err)
	}
	count, err := result.RowsAffected()
	if err != nil || count != 1 {
		if err == nil {
			err = ErrNativeAdminOperationStorageConflict
		}
		return fmt.Errorf("%w: Visit matched-row result: %w", auth.ErrNativeAdminOperationUnconfirmed, err)
	}
	return nil
}

// Visit preserves the original nontransactional order and the fixed entering-
// admin action. It neither suppresses failures nor creates an approval flag.
func (r NativeAdminOperationRepository) VisitAdminOperation(ctx context.Context, key auth.NativeAdminOperationKey) (err error) {
	stage, confirmed := "input", 0
	defer func() {
		if err != nil {
			err = &NativeAdminOperationVisitError{Stage: stage, ConfirmedCommands: confirmed, Cause: err}
		}
	}()
	ip, err := nativeAdminOperationKey(key)
	if err != nil {
		return err
	}
	input := r.VisitInput
	if input == nil || input.Key != key || r.Now == nil || input.Owner == nil || input.Nickname == nil || input.LevelRegular == nil {
		return nativeAdminOperationPending("real per-request Visit input/clock required")
	}
	now := r.Now().In(legacy.Shanghai())
	nick, err := nativeAdminVisitText(input.Nickname, 50)
	if err != nil {
		return err
	}
	action, err := nativeAdminVisitText(legacy.TextFromString("\u8fdb\u5165\u540e\u53f0\u7ba1\u7406!"), 0)
	if err != nil {
		return err
	}
	conn, ctx, cancel, err := r.open(ctx, true)
	defer cancel()
	if err != nil {
		return err
	}
	defer conn.Close()
	stage = "fcount guard/read"
	if err := guardNativeAdminOperation(ctx, conn, "fcount"); err != nil {
		return err
	}
	row, err := readNativeAdminOperation(ctx, conn, key)
	if err != nil {
		return err
	}
	if row != nil {
		stage = "online fcount update"
		if err := nativeAdminVisitWrite(ctx, conn, nativeAdminOperationVisitSQL, key.UserID, nick, input.ClassID, action, key.SiteID, key.UserID, ip); err != nil {
			return err
		}
		confirmed++
		stage = "user duration guard/read"
		if err := guardNativeAdminOperation(ctx, conn, "user"); err != nil {
			return err
		}
		var elapsed sql.NullInt64
		query := "SELECT TIMESTAMPDIFF(MINUTE,DATE_FORMAT(`LastLoginTime`,'%Y-%m-%d %H:%i:00')," + visitMinuteClockSQL("CURRENT_TIMESTAMP(6)") + ") FROM `user` WHERE `siteid`=? AND `userid`=?"
		err := conn.QueryRowContext(ctx, query, key.SiteID, key.UserID).Scan(&elapsed)
		if err != nil || !elapsed.Valid {
			if err == nil {
				err = nativeAdminOperationPending("Visit duration did not have a real user row")
			}
			return err
		}
		if elapsed.Int64 > 0 && elapsed.Int64 <= 30 {
			stage = "online user timing/reward update"
			rate := legacy.LevelRegular(input.LevelRegular.String(), 10)
			if err := nativeAdminVisitWrite(ctx, conn, nativeAdminOperationOnlineUserSQL, elapsed.Int64*60, elapsed.Int64*rate, key.UserID); err != nil {
				return err
			}
			confirmed++
		}
		// The fixed action contains "entering": original Visit exits here and
		// does not insert a wap_log row or increment a new-visit counter.
		return nil
	}
	stage = "new fcount preparation"
	if err := guardWAPVisitInsertIdentity(ctx, conn); err != nil {
		return err
	}
	owner, err := nativeAdminVisitText(input.Owner, 50)
	if err != nil {
		return err
	}
	browser, system := legacy.VisitAgent(input.UserAgent)
	browser, err = nativeAdminVisitText(legacy.TextFromString(browser), 50)
	if err != nil {
		return err
	}
	system, err = nativeAdminVisitText(legacy.TextFromString(system), 50)
	if err != nil {
		return err
	}
	ref := input.Referer
	ref = ref[:min(250, len(ref))]
	referer, err := nativeAdminVisitText(ref, 250)
	if err != nil {
		return err
	}
	stage = "new fcount insert"
	if err := nativeAdminVisitWrite(ctx, conn, nativeAdminOperationInsertSQL,
		owner, strconv.Itoa(now.Year()), strconv.Itoa(int(now.Month())), strconv.Itoa(now.Day()), strconv.Itoa(int(now.Weekday())+1), strconv.Itoa(legacy.VisitWeek(now)), strconv.Itoa(now.Hour()), browser, system, referer, key.IP, key.UserID, nick, action, key.SiteID, input.ClassID, key.SiteID, key.UserID, ip); err != nil {
		return err
	}
	confirmed++
	stage = "new fcount readback"
	fresh, err := readNativeAdminOperation(ctx, conn, key)
	if err != nil || fresh == nil || !fresh.Nick.Valid || fresh.Nick.String != nick || !fresh.Class.Valid || fresh.Class.Int64 != input.ClassID || !fresh.Action.Valid || fresh.Action.String != action {
		if err == nil {
			err = ErrNativeAdminOperationStorageConflict
		}
		return fmt.Errorf("%w: new Visit row readback: %w", auth.ErrNativeAdminOperationUnconfirmed, err)
	}
	stage = "first-visit user guard"
	if err := guardNativeAdminOperation(ctx, conn, "user"); err != nil {
		return err
	}
	stage = "first-visit user update"
	if err := nativeAdminVisitWrite(ctx, conn, nativeAdminOperationNewUserSQL, key.IP, key.UserID); err != nil {
		return err
	}
	confirmed++
	stage = "new-visit counter guard/read/update"
	if err := guardNativeAdminOperation(ctx, conn, "vcount"); err != nil {
		return err
	}
	return nativeAdminVisitCounter(ctx, conn, input.Owner, key.IP, now)
}

const nativeAdminOperationCounterReadSQL = "SELECT `vid`,`vuser`,`vdate`,`vmonth`,`vyear`,`vweeknum`,`vip`,`vtoday`,`vnowmonth`,`vtotal` FROM `vcount`"

func nativeAdminVisitCounter(ctx context.Context, conn *sql.Conn, owner legacy.Text, ip string, now time.Time) error {
	parameter, err := legacy.SQLVarCharCP936(owner)
	if err != nil {
		return err
	}
	ownerKey, err := wapVuserComparisonKey(parameter.String())
	if err != nil {
		return nativeAdminOperationPending("Visit counter owner comparison")
	}
	rows, err := conn.QueryContext(ctx, nativeAdminOperationCounterReadSQL)
	if err != nil {
		return err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return err
	}
	if !slices.Equal(columns, []string{"vid", "vuser", "vdate", "vmonth", "vyear", "vweeknum", "vip", "vtoday", "vnowmonth", "vtotal"}) {
		return nativeAdminOperationPending("full Visit counter projection")
	}
	var counter *legacy.WAPVisitCounter
	groups := make(map[string]bool)
	for rows.Next() {
		var cells [10]sql.NullString
		dest := make([]any, len(cells))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return err
		}
		stored := "\x00null-key"
		if cells[1].Valid {
			if !utf8.ValidString(cells[1].String) || len(legacy.TextFromString(cells[1].String)) > 50 {
				return nativeAdminOperationPending("stored counter owner UTF16 width")
			}
			stored, err = wapVuserComparisonKey(cells[1].String)
			if err != nil {
				return nativeAdminOperationPending("stored counter owner comparison")
			}
		}
		if groups[stored] {
			return ErrNativeAdminOperationStorageConflict
		}
		groups[stored] = true
		if stored != ownerKey {
			continue
		}
		if !cells[0].Valid {
			return nativeAdminOperationPending("counter nonnullable identity")
		}
		id, err := strconv.ParseInt(cells[0].String, 10, 64)
		if err != nil || strconv.FormatInt(id, 10) != cells[0].String {
			return nativeAdminOperationPending("counter boxed identity")
		}
		for i, width := range map[int]int{3: 10, 4: 10, 5: 50, 6: 100} {
			if cells[i].Valid && (!utf8.ValidString(cells[i].String) || len(legacy.TextFromString(cells[i].String)) > width) {
				return nativeAdminOperationPending("counter original text storage")
			}
		}
		counter = &legacy.WAPVisitCounter{Date: time.Date(1, 1, 1, 0, 0, 0, 0, legacy.Shanghai()), Month: cells[3].String, Year: cells[4].String, Week: cells[5].String, IP: cells[6].String}
		if cells[2].Valid {
			if _, err := counterSmallDate(cells[2].String); err != nil {
				return err
			}
			counter.Date, err = parseDatabaseDate(cells[2].String)
			if err != nil {
				return err
			}
		}
		for i, dest := range []*int64{&counter.Today, &counter.NowMonth, &counter.Total} {
			if cells[i+7].Valid {
				*dest, err = strconv.ParseInt(cells[i+7].String, 10, 64)
				if err != nil || strconv.FormatInt(*dest, 10) != cells[i+7].String {
					return nativeAdminOperationPending("counter boxed integer storage")
				}
			}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if counter == nil {
		return legacy.ErrWAPVisitNullCounter
	}
	assignments := []string{}
	args := []any{}
	add := func(column, value string, values ...any) {
		assignments = append(assignments, "`v`.`"+column+"`="+value)
		args = append(args, values...)
	}
	inc := func(column string) { add(column, "CAST(`v`.`"+column+"` AS DECIMAL(38,0))+1") }
	date := now.Format("2006-01-02")
	if date == counter.Date.In(legacy.Shanghai()).Format("2006-01-02") {
		inc("vtoday")
		inc("vtotal")
	} else {
		add("vtoday", "1")
		add("vyestaday", "?", counter.Today)
		inc("vtotal")
		add("vdate", "?", date+" 00:00:00")
	}
	month, year, week := strconv.Itoa(int(now.Month())), strconv.Itoa(now.Year()), strconv.Itoa(legacy.VisitWeek(now))
	if month == counter.Month {
		inc("vnowmonth")
	} else {
		add("vpremonth", "?", counter.NowMonth)
		add("vnowmonth", "1")
		add("vmonth", "?", month)
	}
	if year == counter.Year {
		inc("vnowyear")
	} else {
		add("vnowyear", "1")
		add("vyear", "?", year)
	}
	if week == counter.Week {
		inc("vweek")
	} else {
		add("vweek", "1")
		add("vweeknum", "?", week)
	}
	if counter.Total == 0 {
		start, err := vcountVisitSmallLiteral("vstarttime", now.Format("2006/1/2 15:04:05"))
		if err != nil {
			return err
		}
		add("vstarttime", "?", start)
	}
	if ip != counter.IP {
		address, err := nativeAdminVisitText(legacy.TextFromString(ip), 100)
		if err != nil {
			return err
		}
		add("vip", "?", address)
		inc("vtotal1")
	}
	// The same existing SQL key classifier and materialized global uniqueness
	// guard are used without creating original raw SQL or invoking its parser.
	query := "UPDATE `vcount` AS `v` JOIN (SELECT `vid`,MAX(`__key_count`) OVER() AS `__max_key_count` FROM (SELECT `vid`,COUNT(*) OVER(PARTITION BY " + vcountVisitStoredKeySQL("`vuser`") + ") AS `__key_count` FROM `vcount`) AS `keys`) AS `guard` ON `guard`.`vid`=`v`.`vid` SET " + strings.Join(assignments, ",") + " WHERE CASE WHEN `guard`.`__max_key_count`>1 THEN CAST(JSON_EXTRACT(CONCAT('KELIN_VCOUNT_UNIQUE_PENDING:',`v`.`vid`),'$') AS SIGNED) ELSE " + vcountVisitStoredKeySQL("`v`.`vuser`") + "=CAST(? AS BINARY) END"
	args = append(args, ownerKey)
	return nativeAdminVisitWrite(ctx, conn, query, args...)
}
