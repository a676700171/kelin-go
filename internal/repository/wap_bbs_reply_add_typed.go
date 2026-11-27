package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf16"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const replyCLRTicksPerDay int64 = 864000000000
const replySQLTicksPerDay int64 = 25920000
const replyContentUTF16Limit = 1 << 20

var replyAddNames = strings.Split("devid,userid,nickname,classid,bookid,content,redate,myGetMoney,book_top,HangBiaoShi,ischeck,isdown,reply", ",")
var replyAddTypes = []int32{12, 0, 12, 0, 0, 11, 4, 8, 16, 8, 8, 8, 0}

func replyAddPending(domain string) error {
	return fmt.Errorf("%w: %s", auth.ErrWAPBBSReplyAddPending, domain)
}

type replyDateSqlTypeError struct{}

func (*replyDateSqlTypeError) Error() string {
	return "legacy SqlDateTime overflow before reply execution"
}
func (*replyDateSqlTypeError) CLRType() string { return "System.Data.SqlTypes.SqlTypeException" }

func replyCivilTicks(year int, month time.Month, day int) int64 {
	return (time.Date(year, month, day, 0, 0, 0, 0, time.UTC).Unix() + 62135596800) * 10000000
}

// SqlParameter(DateTime) first quantizes to SQL DATETIME's 300 Hz clock.
// The CLR's exact MaxValue is specially clamped, unlike its preceding tick.
func replySQLDateTime300(value legacy.CLRDateTimeValue) (int64, int64, error) {
	if err := value.Validate(); err != nil {
		return 0, 0, err
	}
	if value.Ticks < replyCivilTicks(1753, 1, 1) {
		return 0, 0, &replyDateSqlTypeError{}
	}
	day, civil := value.Ticks/replyCLRTicksPerDay, value.Ticks%replyCLRTicksPerDay
	clock := (civil*3 + 50000) / 100000
	if value.Ticks == legacy.CLRDateTimeMaxTicks {
		clock = replySQLTicksPerDay - 1
	}
	if clock == replySQLTicksPerDay {
		day++
		clock = 0
	}
	if day > legacy.CLRDateTimeMaxTicks/replyCLRTicksPerDay {
		return 0, 0, legacy.ErrCLROverflow
	}
	return day - replyCivilTicks(1900, 1, 1)/replyCLRTicksPerDay, clock, nil
}

func replySmallDateTime(value legacy.CLRDateTimeValue) (string, error) {
	day, clock, err := replySQLDateTime300(value)
	if err != nil {
		return "", err
	}
	// SQL checks the DATETIME lower range before minute rounding.
	if day < 0 {
		return "", replyAddPending("DateTime SQL242 / INSERT failure identity allocation")
	}
	minute := (clock + 9000) / 18000
	if minute == 1440 {
		day++
		minute = 0
	}
	if day > (replyCivilTicks(2079, 6, 6)-replyCivilTicks(1900, 1, 1))/replyCLRTicksPerDay {
		return "", replyAddPending("DateTime SQL242 / INSERT failure identity allocation")
	}
	ticks := replyCivilTicks(1900, 1, 1) + day*replyCLRTicksPerDay + minute*600000000
	return time.Unix(ticks/10000000-62135596800, 0).UTC().Format("2006-01-02 15:04:05"), nil
}

func replyInt64Provider(value int64, sqlType int32) (int64, error) {
	if sqlType == 8 && (value < math.MinInt32 || value > math.MaxInt32) || sqlType == 16 && (value < math.MinInt16 || value > math.MaxInt16) {
		return 0, legacy.ErrCLROverflow
	}
	if sqlType != 0 && sqlType != 8 && sqlType != 16 {
		return 0, replyAddPending("integer provider type")
	}
	return value, nil
}

type replyAddTypedPlan struct {
	query       string
	args        []any
	packetBytes int64
}

func replyAddWellFormed(value legacy.Text) bool {
	for i := 0; i < len(value); i++ {
		if !utf16.IsSurrogate(rune(value[i])) {
			continue
		}
		if value[i] < 0xD800 || value[i] > 0xDBFF || i+1 == len(value) || value[i+1] < 0xDC00 || value[i+1] > 0xDFFF {
			return false
		}
		i++
	}
	return true
}

func planWAPBBSReplyAdd(command int32, source legacy.Text, parameters []*auth.WAPBBSReplyParameter) (replyAddTypedPlan, error) {
	if command != 1 || !slices.Equal(source, legacy.TextFromString(auth.WAPBBSReplyAddCommand)) || len(parameters) != 13 {
		return replyAddTypedPlan{}, replyAddPending("original reply typed command shape")
	}
	if err := auth.WAPBBSReplyAddPrepareParameters(parameters); err != nil {
		return replyAddTypedPlan{}, err
	}
	plan := replyAddTypedPlan{packetBytes: 4096}
	var columns []string
	for i, parameter := range parameters {
		if parameter.Type != replyAddTypes[i] || !slices.Equal(parameter.Name, legacy.TextFromString("@"+replyAddNames[i])) {
			return replyAddTypedPlan{}, replyAddPending("original reply parameter name/type/order")
		}
		columns = append(columns, "`"+replyAddNames[i]+"`")
		if _, null := parameter.Value.(*auth.WAPCountDBNull); null {
			if i == 8 {
				return replyAddTypedPlan{}, replyAddPending("NULL book_top / failure identity allocation")
			}
			plan.args = append(plan.args, nil)
			continue
		}
		switch parameter.Type {
		case 12, 11:
			value, ok := parameter.Value.(legacy.Text)
			if !ok || !replyAddWellFormed(value) {
				return replyAddTypedPlan{}, replyAddPending("NVARCHAR/NTEXT boxed type or unpaired UTF16 surrogate")
			}
			limit := replyContentUTF16Limit
			if i == 0 {
				limit = 255
			} else if i == 2 {
				limit = 100
			}
			if len(value) > limit {
				return replyAddTypedPlan{}, replyAddPending("UTF16 column length / failure identity allocation / NTEXT size")
			}
			text := value.String()
			plan.args = append(plan.args, text)
			// This bound admits native prepared and worst-case escaped text packets.
			plan.packetBytes += int64(len(text))*2 + 32
		case 4:
			value, ok := parameter.Value.(legacy.CLRDateTimeValue)
			if !ok {
				return replyAddTypedPlan{}, replyAddPending("DateTime boxed provider conversion")
			}
			text, err := replySmallDateTime(value)
			if err != nil {
				return replyAddTypedPlan{}, replyAddPending("DateTime provider/INSERT error ordering: " + err.Error())
			}
			plan.args = append(plan.args, text)
		case 0, 8, 16:
			value, ok := parameter.Value.(int64)
			_, err := replyInt64Provider(value, parameter.Type)
			if !ok || err != nil {
				return replyAddTypedPlan{}, replyAddPending("Int/SmallInt boxed provider overflow / multi-parameter error order")
			}
			plan.args = append(plan.args, value)
		default:
			return replyAddTypedPlan{}, replyAddPending("unproved SqlParameter type")
		}
	}
	plan.query = "INSERT INTO `wap_bbsre` (" + strings.Join(columns, ",") + ") VALUES (" + strings.TrimSuffix(strings.Repeat("?,", 13), ",") + ")"
	return plan, nil
}

// ValidateAddModel never connects or inserts. The page may use this before any
// earlier write to refuse foreseeable unsupported provider/identity domains.
func (b *WAPBBSReplyBLL) ValidateAddModel(model *auth.WAPBBSReplyModel) error {
	_, err := b.AddControlled(model, auth.WAPBBSReplyAddSteps{ExecuteScalar: func(_ any, command int32, source legacy.Text, parameters []*auth.WAPBBSReplyParameter) (any, error) {
		_, err := planWAPBBSReplyAdd(command, source, parameters)
		return nil, err
	}})
	return err
}

func replyAddDDLProven(ddl string) bool {
	lines := strings.Split(ddl, "\n")
	for i, line := range lines {
		for _, column := range []struct{ name, typ string }{{"devid", "varchar(255)"}, {"nickname", "varchar(100)"}, {"content", "longtext"}} {
			prefix := "  `" + column.name + "` " + column.typ + " CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"
			if strings.HasPrefix(line, prefix) {
				lines[i] = "  `" + column.name + "` " + column.typ + " COLLATE utf8mb4_bin" + strings.TrimPrefix(line, prefix)
			}
		}
	}
	lines[len(lines)-1] = visitWriteDDLIdentityLine(lines[len(lines)-1])
	return fmt.Sprintf("%X", sha256.Sum256([]byte(strings.Join(lines, "\n")))) == "8212D180BAD92AE5E1B99CD76DA963A83FDA7F73E10250E82E83D4AD23144B7C"
}

func guardWAPBBSReplyAdd(ctx context.Context, conn *sql.Conn, packetBytes int64) error {
	if _, err := conn.ExecContext(ctx, "SET SESSION information_schema_stats_expiry=0"); err != nil {
		return err
	}
	var mode, zone, client, connection, results, catalog, roles string
	var auto, increment, offset int64
	var packet int64
	if err := conn.QueryRowContext(ctx, "SELECT @@session.sql_mode,@@session.time_zone,@@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE(),@@session.auto_increment_increment,@@session.auto_increment_offset,@@session.max_allowed_packet").Scan(&mode, &zone, &auto, &client, &connection, &results, &catalog, &roles, &increment, &offset, &packet); err != nil {
		return err
	}
	strict := false
	for _, flag := range strings.Split(mode, ",") {
		strict = strict || flag == "STRICT_TRANS_TABLES" || flag == "STRICT_ALL_TABLES"
	}
	if !strict || zone != "+08:00" || auto != 1 || client != "utf8mb4" || connection != "utf8mb4" || results != "utf8mb4" || roles != "NONE" || increment != 1 || offset != 1 || packetBytes >= packet {
		return replyAddPending("strict/autocommit/UTF8/identity/packet session profile")
	}
	if err := guardWAPWriteTableMetadata(ctx, conn, "wap_bbsre", bookReplyAddDDLProven, catalog); err != nil {
		return replyAddPending("full table/trigger identity profile: " + err.Error())
	}
	var allocator sql.NullInt64
	if err := conn.QueryRowContext(ctx, "SELECT AUTO_INCREMENT FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='wap_bbsre' AND TABLE_TYPE='BASE TABLE'").Scan(&allocator); err != nil {
		return err
	}
	if !allocator.Valid || allocator.Int64 <= 0 || allocator.Int64 >= math.MaxInt64 {
		return replyAddPending("positive bigint identity allocation / failure range")
	}
	return nil
}

func executeWAPBBSReplyAddTyped(ctx context.Context, c *WAPBLLConnection, command int32, source legacy.Text, parameters []*auth.WAPBBSReplyParameter) (any, error) {
	plan, err := planWAPBBSReplyAdd(command, source, parameters)
	if err != nil {
		return nil, err
	}
	if c == nil || c.CommandDB == nil {
		return nil, replyAddPending("saved reply DAL CommandDB")
	}
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if err := guardWAPBBSReplyAdd(ctx, conn, plan.packetBytes); err != nil {
		return nil, err
	}
	if _, err := conn.ExecContext(ctx, plan.query, plan.args...); err != nil {
		return nil, err
	}
	// No transaction or LastInsertId on a pooled second connection. In the
	// admitted no-trigger success domain this is the same session identity.
	var identity int64
	if err := conn.QueryRowContext(ctx, "SELECT LAST_INSERT_ID()").Scan(&identity); err != nil {
		return nil, err
	}
	return identity, nil
}
