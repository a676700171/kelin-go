package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const favoriteDetailInsertSQL = "INSERT INTO `favdetail` (`siteid`,`userid`,`favtypeid`,`title`,`url`,`adddate`,`HangBiaoShi`) VALUES (?,?,?,?,?,?,?)"
const favoriteSubjectInsertSQL = "INSERT INTO `favsubject` (`siteid`,`userid`,`subjectname`,`subjectlognum`,`ordernum`,`HangBiaoShi`) VALUES (?,?,?,?,?,?)"
const favoriteDetailUpdateSQL = "UPDATE `favdetail` SET `siteid`=?,`userid`=?,`favtypeid`=?,`title`=?,`url`=?,`adddate`=?,`HangBiaoShi`=? WHERE `id`=?"
const favoriteSubjectUpdateSQL = "UPDATE `favsubject` SET `siteid`=?,`userid`=?,`subjectname`=?,`subjectlognum`=?,`ordernum`=?,`HangBiaoShi`=? WHERE `id`=?"
const favoritesWriteSessionSQL = bbsUpdateSessionSQL + ",@@session.auto_increment_increment,@@session.auto_increment_offset"

// Current restored Work metadata, captured read-only on 2026-11-10. All typed
// writes supply adddate, so this guard does not claim GETDATE default parity.
const favoriteDetailWriteDDL = "CREATE TABLE `favdetail` (\n" +
	"  `id` bigint NOT NULL AUTO_INCREMENT,\n" +
	"  `siteid` bigint NOT NULL DEFAULT '0',\n" +
	"  `userid` bigint NOT NULL DEFAULT '0',\n" +
	"  `favtypeid` int DEFAULT '0',\n" +
	"  `title` varchar(255) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `url` varchar(255) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `adddate` datetime DEFAULT NULL,\n" +
	"  `HangBiaoShi` int DEFAULT NULL,\n" +
	"  PRIMARY KEY (`id`),\n" +
	"  KEY `PK_siteid` (`siteid`),\n" +
	"  KEY `PK_userid` (`userid`)\n" +
	") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC"

const favoriteSubjectWriteDDL = "CREATE TABLE `favsubject` (\n" +
	"  `id` bigint NOT NULL AUTO_INCREMENT,\n" +
	"  `siteid` bigint DEFAULT '0',\n" +
	"  `userid` bigint DEFAULT '0',\n" +
	"  `subjectname` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `subjectlognum` int DEFAULT '0',\n" +
	"  `ordernum` int DEFAULT '0',\n" +
	"  `HangBiaoShi` int DEFAULT NULL,\n" +
	"  PRIMARY KEY (`id`),\n" +
	"  KEY `PK_siteid` (`siteid`),\n" +
	"  KEY `PK_userid` (`userid`)\n" +
	") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC"

var favoritesDDLAllocator = regexp.MustCompile(` AUTO_INCREMENT=[0-9]+`)

func favoritesWriteDDLProven(ddl string, subject bool) bool {
	i := strings.LastIndexByte(ddl, '\n')
	if i < 0 {
		return false
	}
	ddl = ddl[:i+1] + favoritesDDLAllocator.ReplaceAllString(ddl[i+1:], "")
	want := favoriteDetailWriteDDL
	if subject {
		want = favoriteSubjectWriteDDL
	}
	return ddl == want
}

type favoritesWriteValues []any
type favoritesWritePlan struct {
	query       string
	args        []any
	packetBytes int64
}

func snapshotFavoriteDetailWrite(m *auth.WAPFavoriteDetail, update bool) (favoritesWriteValues, error) {
	if m == nil {
		return nil, legacy.ErrCLRNullString
	}
	values := favoritesWriteValues{}
	if update {
		values = append(values, m.ID)
	}
	return append(values, m.SiteID, m.UserID, m.FavoriteTypeID, m.Title, m.URL, m.AddDate, m.HangBiaoShi), nil
}

func snapshotFavoriteSubjectWrite(m *auth.WAPFavoriteSubject, update bool) (favoritesWriteValues, error) {
	if m == nil {
		return nil, legacy.ErrCLRNullString
	}
	values := favoritesWriteValues{}
	if update {
		values = append(values, m.ID)
	}
	return append(values, m.SiteID, m.UserID, m.SubjectName, m.SubjectLogNum, m.OrderNum, m.HangBiaoShi), nil
}

func planFavoritesWrite(values favoritesWriteValues, subject, update bool) (favoritesWritePlan, error) {
	// Coerce in the original SqlParameter order, not MySQL placeholder order.
	names := []string{"siteid", "userid", "favtypeid", "title", "url", "adddate", "HangBiaoShi"}
	types := []int{0, 0, 8, 12, 12, 4, 8}
	query := favoriteDetailInsertSQL
	if subject {
		names = []string{"siteid", "userid", "subjectname", "subjectlognum", "ordernum", "HangBiaoShi"}
		types = []int{0, 0, 12, 8, 8, 8}
		query = favoriteSubjectInsertSQL
	}
	if update {
		names = append([]string{"id"}, names...)
		types = append([]int{0}, types...)
		query = favoriteDetailUpdateSQL
		if subject {
			query = favoriteSubjectUpdateSQL
		}
	}
	p := favoritesWritePlan{query: query, packetBytes: 4096}
	if len(values) != len(names) {
		return p, favoritesStoragePending("write parameter count")
	}
	for i, value := range values {
		var converted any
		switch types[i] {
		case 0, 8:
			n, ok := value.(int64)
			if !ok {
				return p, favoritesStoragePending("boxed numeric write parameter")
			}
			if types[i] == 8 && (n < math.MinInt32 || n > math.MaxInt32) {
				return p, &WAPFavoritesParameterError{Parameter: "@" + names[i], Cause: legacy.ErrCLROverflow}
			}
			converted = n
		case 12:
			t, ok := value.(legacy.Text)
			if !ok {
				return p, favoritesStoragePending("boxed NVARCHAR write parameter")
			}
			if t != nil {
				limit := 255
				if subject {
					limit = 50
				}
				if !replyAddWellFormed(t) || len(t) > limit {
					return p, favoritesStoragePending("NVARCHAR width/surrogate native failure domain")
				}
				converted = t.String()
				p.packetBytes += int64(len(t.String()))*2 + 32
			}
		case 4:
			date, ok := value.(legacy.CLRDateTimeValue)
			if !ok {
				return p, favoritesStoragePending("boxed DateTime write parameter")
			}
			text, err := replySmallDateTime(date)
			if err != nil {
				var provider *replyDateSqlTypeError
				if errors.As(err, &provider) || errors.Is(err, legacy.ErrCLROverflow) {
					return p, &WAPFavoritesParameterError{Parameter: "@" + names[i], Cause: err}
				}
				return p, favoritesStoragePending("SMALLDATETIME native assignment/failure identity domain")
			}
			converted = text
		}
		p.args = append(p.args, converted)
	}
	if update {
		p.args = append(p.args[1:], p.args[0])
	}
	return p, nil
}

func guardFavoritesWrite(ctx context.Context, conn *sql.Conn, subject bool, packetBytes int64) error {
	var mode, zone, client, connection, results, catalog, roles string
	var auto, packet, increment, offset int64
	if err := conn.QueryRowContext(ctx, favoritesWriteSessionSQL).Scan(&mode, &zone, &auto, &client, &connection, &results, &catalog, &roles, &packet, &increment, &offset); err != nil {
		return err
	}
	flags := strings.Split(mode, ",")
	if !(slices.Contains(flags, "STRICT_TRANS_TABLES") || slices.Contains(flags, "STRICT_ALL_TABLES")) || zone != "+08:00" || auto != 1 || client != "utf8mb4" || connection != "utf8mb4" || results != "utf8mb4" || roles != "NONE" || increment != 1 || offset != 1 || packetBytes >= packet {
		return favoritesStoragePending("write strict/autocommit/UTF8/identity/packet session profile")
	}
	table, _, _ := favoritesTable(subject)
	if err := guardWAPWriteTableMetadata(ctx, conn, table, func(ddl string) bool { return favoritesWriteDDLProven(ddl, subject) }, catalog); err != nil {
		return fmt.Errorf("%w: %w", ErrWAPFavoritesStoragePending, err)
	}
	return nil
}

func favoritesWriteError(err error) error {
	var native *mysql.MySQLError
	if errors.As(err, &native) {
		return fmt.Errorf("%w: native SQL/error/identity compatibility: %w", ErrWAPFavoritesStoragePending, err)
	}
	return err
}

func (d *wapFavoritesDAL) write(values favoritesWriteValues, update bool) (int64, error) {
	conn, ctx, cancel, err := d.open()
	defer cancel()
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	plan, err := planFavoritesWrite(values, d.subject, update)
	if err != nil {
		return 0, err
	}
	if err = guardFavoritesWrite(ctx, conn, d.subject, plan.packetBytes); err != nil {
		return 0, err
	}
	if _, err = conn.ExecContext(ctx, plan.query, plan.args...); err != nil {
		return 0, favoritesWriteError(err)
	}
	if update {
		return 0, nil
	}
	// No transaction or RowsAffected gate: identity failure happens after INSERT.
	var id sql.NullInt64
	if err = conn.QueryRowContext(ctx, "SELECT LAST_INSERT_ID()").Scan(&id); errors.Is(err, sql.ErrNoRows) {
		return 1, nil
	} else if err != nil {
		return 0, err
	}
	if !id.Valid {
		return 0, favoritesStoragePending("DBNull identity is not null scalar object")
	}
	return id.Int64, nil
}

func (b *WAPFavoriteDetailBLL) Add(m *auth.WAPFavoriteDetail) (int32, error) {
	if b == nil || b.dal == nil {
		return 0, legacy.ErrCLRNullString
	}
	values, err := snapshotFavoriteDetailWrite(m, false)
	if err != nil {
		return 0, err
	}
	id, err := b.dal.write(values, false)
	if err != nil {
		return 0, err
	}
	if id < math.MinInt32 || id > math.MaxInt32 {
		return 0, legacy.ErrCLROverflow
	}
	return int32(id), nil
}

func (b *WAPFavoriteSubjectBLL) Add(m *auth.WAPFavoriteSubject) (int64, error) {
	if b == nil || b.dal == nil {
		return 0, legacy.ErrCLRNullString
	}
	values, err := snapshotFavoriteSubjectWrite(m, false)
	if err != nil {
		return 0, err
	}
	return b.dal.write(values, false)
}

func (b *WAPFavoriteDetailBLL) Update(m *auth.WAPFavoriteDetail) error {
	if b == nil || b.dal == nil {
		return legacy.ErrCLRNullString
	}
	values, err := snapshotFavoriteDetailWrite(m, true)
	if err != nil {
		return err
	}
	_, err = b.dal.write(values, true)
	return err
}

func (b *WAPFavoriteSubjectBLL) Update(m *auth.WAPFavoriteSubject) error {
	if b == nil || b.dal == nil {
		return legacy.ErrCLRNullString
	}
	values, err := snapshotFavoriteSubjectWrite(m, true)
	if err != nil {
		return err
	}
	_, err = b.dal.write(values, true)
	return err
}

func planFavoritesDelete(source legacy.Text) (favoritesWritePlan, bool, error) {
	var plan favoritesWritePlan
	tokens, literals, err := userVisitWriteTokens(source)
	if err != nil {
		return plan, false, favoritesStoragePending("delete token domain")
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}
	if !p.take("delete") || !p.take("from") {
		return plan, false, favoritesStoragePending("delete command")
	}
	table := p.ident()
	subject := table == "favsubject"
	if table != "favdetail" && !subject {
		return plan, false, favoritesStoragePending("delete table")
	}
	if !p.take("where") {
		return plan, subject, favoritesStoragePending("delete WHERE")
	}
	var clauses []string
	for i := 0; i < 3; i++ {
		if i > 0 && !p.take("and") {
			if i == 2 {
				break
			}
			return plan, subject, favoritesStoragePending("delete owner predicate")
		}
		column := p.ident()
		if (i == 0 && column != "siteid") || (i == 1 && column != "userid") || (i == 2 && column != "id" && (subject || column != "favtypeid")) || !p.take("=") {
			return plan, subject, favoritesStoragePending("delete scoped columns")
		}
		number, err := p.number()
		if err != nil {
			return plan, subject, favoritesStoragePending("delete original Int64 literal")
		}
		clauses = append(clauses, "`"+column+"`=CAST(? AS DECIMAL(38,0))")
		plan.args = append(plan.args, number)
	}
	if p.pos != len(tokens) {
		return plan, subject, favoritesStoragePending("complete delete")
	}
	plan.query = "DELETE FROM `" + table + "` WHERE " + strings.Join(clauses, " AND ")
	plan.packetBytes = int64(len(plan.query))*2 + 4096
	return plan, subject, nil
}

func (b *WAPUserBLL) UpdateSQLFavorites(ctx context.Context, source legacy.Text) error {
	if b == nil || b.dal == nil {
		return legacy.ErrCLRNullString
	}
	c := b.dal.connection
	if c == nil || c.CommandDB == nil {
		return favoritesStoragePending("saved MainBll CommandDB")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	plan, subject, err := planFavoritesDelete(source)
	if err != nil {
		return err
	}
	if err = guardFavoritesWrite(ctx, conn, subject, plan.packetBytes); err != nil {
		return err
	}
	result, err := conn.ExecContext(ctx, plan.query, plan.args...)
	if err != nil {
		return favoritesWriteError(err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n < math.MinInt32 || n > math.MaxInt32 {
		return favoritesStoragePending("ExecuteQuery Int32 result")
	}
	return nil
}
