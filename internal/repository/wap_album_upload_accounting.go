package repository

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func planAlbumUploadSpace(source legacy.Text) (wapUserPersonalPlan, error) {
	tokens, literals, err := userVisitWriteTokens(source)
	if err != nil || len(literals) != 0 {
		return wapUserPersonalPlan{}, albumUploadStoragePending("space raw SQL tokens")
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}}
	if !p.take("update") || p.ident() != "user" || !p.take("set") || p.ident() != "myspace" || !p.take("=") {
		return wapUserPersonalPlan{}, albumUploadStoragePending("space raw UPDATE shape")
	}
	space, err := p.number()
	if err != nil {
		return wapUserPersonalPlan{}, albumUploadStoragePending("space SQL literal outside qualified integer domain")
	}
	if !p.take("where") || p.ident() != "userid" || !p.take("=") {
		return wapUserPersonalPlan{}, albumUploadStoragePending("space raw predicate")
	}
	site, err := p.number()
	if err != nil || p.pos != len(tokens) {
		return wapUserPersonalPlan{}, albumUploadStoragePending("space SQL predicate outside qualified integer domain")
	}
	return wapUserPersonalPlan{query: "UPDATE `user` SET `myspace`=" + space + " WHERE `userid`=" + site, packetBytes: 4096}, nil
}

func guardAlbumUploadSpace(ctx context.Context, conn *sql.Conn, bytes int64) error {
	return guardWAPUserPersonalWithDDL(ctx, conn, bytes, albumHeadDDLProven)
}

func (b *WAPUserBLL) UpdateSQLAlbumUploadSpace(ctx context.Context, source legacy.Text) error {
	return b.executePersonalWithGuard(ctx, true, func() (wapUserPersonalPlan, error) { return planAlbumUploadSpace(source) }, guardAlbumUploadSpace)
}

// S constructs its parameters before evaluating the dynamic ConnStr getter.
func (r *WAPBLLRuntime) UpdateAlbumUploadSpace(ctx context.Context, site legacy.Text, space int64, instance func() (legacy.Text, error)) error {
	siteID, err := legacy.ParseCLRInt64ZhCN(site)
	if err != nil {
		return err
	}
	if instance == nil {
		return albumUploadStoragePending("space WapTool.InstanceName getter")
	}
	name, err := instance()
	if err != nil {
		return err
	}
	if r == nil || r.Resolve == nil {
		return albumUploadStoragePending("space dynamic connection provider")
	}
	c, err := r.Resolve(name)
	if err != nil {
		return err
	}
	conn, ctx, cancel, err := (&WAPReferenceUserInfoBLL{connection: c}).open(ctx)
	defer cancel()
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := guardAlbumUploadSpace(ctx, conn, 4096); err != nil {
		return err
	}
	_, err = conn.ExecContext(ctx, "UPDATE `user` SET `myspace`=? WHERE `userid`=?", space, siteID)
	return err
}

const albumUploadLogDDL = "CREATE TABLE `sys_wap_files` (\n" +
	"  `id` bigint NOT NULL AUTO_INCREMENT,\n  `userid` bigint DEFAULT NULL,\n" +
	"  `username` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL,\n  `book_classid` bigint NOT NULL,\n" +
	"  `book_title` varchar(200) COLLATE utf8mb4_bin DEFAULT NULL,\n  `book_ext` varchar(10) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `book_size` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL,\n  `book_file` varchar(200) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `book_date` datetime(3) DEFAULT NULL,\n  `HangBiaoShi` int DEFAULT NULL,\n  `isCheck` int NOT NULL DEFAULT '0',\n" +
	"  UNIQUE KEY `PK_id` (`id`),\n  KEY `PK_sys_wap_files` (`userid`,`book_file`)\n" +
	") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC"

func albumUploadLogDDLProven(ddl string) bool {
	if i := strings.LastIndex(ddl, "\n) ENGINE="); i >= 0 {
		ddl = ddl[:i] + strings.ReplaceAll(userVisitWriteAutoIncrement.ReplaceAllString(ddl[i:], ""), "  ", " ")
	}
	return ddl == albumUploadLogDDL
}

var albumUploadLogInsertSQL = "INSERT INTO `sys_wap_files` (`userid`,`username`,`book_classid`,`book_title`,`book_ext`,`book_size`,`book_file`,`ischeck`,`book_date`) VALUES (?,?,?,?,?,?,?,?," + visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)") + ")"

// Ordinary method-body failures are wrapped, not rethrown. Exact original
// Exception.ToString/stack text is a separate, still-unqualified F boundary.
type WAPAlbumUploadLogException struct{ Cause error }

func (e *WAPAlbumUploadLogException) Error() string { return "SaveUploadFileToLog: " + e.Cause.Error() }
func (e *WAPAlbumUploadLogException) Unwrap() error { return e.Cause }
func (*WAPAlbumUploadLogException) CLRType() string { return "System.Exception" }

func albumUploadLogParameters(values []legacy.Text) ([]any, int64, error) {
	if len(values) != 8 {
		return nil, 0, albumUploadStoragePending("log eight inferred string parameters")
	}
	limits := []int{0, 50, 0, 200, 10, 50, 200, 0}
	args := make([]any, len(values))
	var bytes int64 = 4096
	for i, value := range values {
		if value == nil {
			continue
		}
		if !replyAddWellFormed(value) || limits[i] != 0 && len(value) > limits[i] {
			return nil, 0, albumUploadStoragePending("log inferred NVARCHAR surrogate/column overflow failed-INSERT domain")
		}
		args[i] = value.String()
		bytes += int64(len(value.String()))*2 + 32
	}
	// Adapt witnessed SQL NVARCHAR coercions only after Open. Captured string
	// parameters remain untouched; MySQL's broader implicit coercions are not used.
	for _, field := range []struct {
		index     int
		low, high int64
		required  bool
	}{
		{0, math.MinInt64, math.MaxInt64, false}, {2, math.MinInt64, math.MaxInt64, true}, {7, math.MinInt32, math.MaxInt32, true},
	} {
		if field.required && values[field.index] == nil {
			return nil, 0, albumUploadStoragePending("log required NULL failed-INSERT/identity domain")
		}
		value, err := baseSiteInfoInteger(values[field.index], field.low, field.high)
		if err != nil {
			return nil, 0, fmt.Errorf("%w: log inferred SQL integer parameter %d: %w", auth.ErrWAPAlbumUploadPending, field.index, err)
		}
		args[field.index] = value
	}
	return args, bytes, nil
}

// The caller initializes WapTool before entering this method body; handle is
// read here after transforms, not at page binding time or via InstanceName.
func SaveAlbumUploadLog(ctx context.Context, entry auth.WAPAlbumUploadLog, handle func() (*WAPBLLConnection, error)) (err error) {
	defer func() {
		if err != nil {
			err = &WAPAlbumUploadLogException{Cause: err}
		}
	}()
	if entry.Size.String() == "0" {
		entry.Size = legacy.TextFromString("1")
	}
	if entry.Extension == nil {
		return legacy.ErrCLRNullString
	}
	ext := entry.Extension.Replace(".", "")
	values := []legacy.Text{entry.SiteID, entry.UserID, entry.ClassID, entry.Title, ext.Replace(".", ""), entry.Size, entry.Path, entry.IsCheck}
	if handle == nil {
		return albumUploadStoragePending("log static connection handle getter")
	}
	c, err := handle()
	if err != nil {
		return err
	}
	conn, ctx, cancel, err := (&WAPReferenceUserInfoBLL{connection: c}).open(ctx)
	defer cancel()
	if err != nil {
		return err
	}
	defer conn.Close()
	args, bytes, err := albumUploadLogParameters(values)
	if err != nil {
		return err
	}
	var mode, zone, clock, client, connection, results, catalog, roles string
	var auto, packet int64
	query := bbsUpdateSessionSQL + ",DATE_FORMAT(CURRENT_TIMESTAMP(6),'%Y-%m-%d %H:%i:%s.%f')"
	if err := conn.QueryRowContext(ctx, query).Scan(&mode, &zone, &auto, &client, &connection, &results, &catalog, &roles, &packet, &clock); err != nil {
		return err
	}
	strict := false
	for _, flag := range strings.Split(mode, ",") {
		strict = strict || flag == "STRICT_TRANS_TABLES" || flag == "STRICT_ALL_TABLES"
	}
	if !strict || zone != "+08:00" || auto != 1 || client != "utf8mb4" || connection != "utf8mb4" || results != "utf8mb4" || roles != "NONE" || bytes >= packet || clock < "1753-01-01" || clock >= "9999-12-31 23:59:59.998500" {
		return albumUploadStoragePending("log strict/autocommit/Shanghai/DATETIME/UTF8/packet profile")
	}
	if err := guardWAPWriteTableMetadata(ctx, conn, "sys_wap_files", albumUploadLogDDLProven, catalog); err != nil {
		return err
	}
	_, err = conn.ExecContext(ctx, albumUploadLogInsertSQL, args...)
	return err
}
