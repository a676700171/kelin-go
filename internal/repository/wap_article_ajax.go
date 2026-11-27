package repository

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const articleAjaxProjection = "`id`,`userid`,`book_classid`,`book_title`,`book_author`,`book_pub`,`book_content`,`book_re`,`book_click`,`book_date`,`sysid`,`isCheck` AS `ischeck`,`xi`,`nu`,`han`,`book_file`,`book_fileInfo` AS `book_fileINFO`,`MakerID` AS `makerid`,`book_img`,`keywords`,`descriptions`"
const articleAjaxSelect = "SELECT " + articleAjaxProjection + " FROM `wap_book` WHERE `id`=? LIMIT 1"
const articleAjaxUpdate = "UPDATE `wap_book` SET `xi`=`xi`+1 WHERE `userid`=? AND `id`=?"
const articleAjaxSession = "SELECT @@session.sql_mode,@@session.time_zone,@@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE()"

const articleAjaxDDL = "CREATE TABLE `wap_book` (\n" +
	"  `id` bigint NOT NULL AUTO_INCREMENT,\n  `userid` bigint DEFAULT '0',\n  `book_classid` bigint DEFAULT '0',\n" +
	"  `book_title` longtext COLLATE utf8mb4_bin,\n  `book_author` longtext COLLATE utf8mb4_bin,\n  `book_pub` longtext COLLATE utf8mb4_bin,\n  `book_content` longtext COLLATE utf8mb4_bin,\n" +
	"  `book_re` bigint DEFAULT '0',\n  `book_click` bigint DEFAULT '0',\n  `book_date` datetime DEFAULT NULL,\n  `sysid` bigint DEFAULT '0',\n" +
	"  `xi` bigint NOT NULL DEFAULT '0',\n  `nu` bigint NOT NULL DEFAULT '0',\n  `han` bigint NOT NULL DEFAULT '0',\n  `isCheck` smallint DEFAULT '0',\n  `smalltype` bigint DEFAULT NULL,\n  `MakerID` bigint DEFAULT NULL,\n  `HangBiaoShi` int DEFAULT NULL,\n" +
	"  `book_file` longtext COLLATE utf8mb4_bin,\n  `book_fileInfo` longtext COLLATE utf8mb4_bin,\n  `book_img` varchar(200) COLLATE utf8mb4_bin DEFAULT NULL,\n  `keywords` varchar(200) COLLATE utf8mb4_bin DEFAULT NULL,\n  `descriptions` varchar(200) COLLATE utf8mb4_bin DEFAULT NULL,\n  `urlfrom` varchar(250) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  PRIMARY KEY (`id`),\n  KEY `PK_userid` (`userid`),\n  KEY `PK_book_classid` (`book_classid`)\n) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC"

func articleAjaxDDLProven(ddl string) bool {
	ddl = strings.ReplaceAll(ddl, "\r\n", "\n")
	if i := strings.LastIndex(ddl, "\n) ENGINE="); i >= 0 {
		ddl = ddl[:i] + strings.ReplaceAll(userVisitWriteAutoIncrement.ReplaceAllString(ddl[i:], ""), "  ", " ")
	}
	return ddl == articleAjaxDDL
}

type WAPArticleAjaxBLL struct{ connection *WAPBLLConnection }

func (r *WAPBLLRuntime) NewArticleAjaxBLL(instance legacy.Text) (*WAPArticleAjaxBLL, error) {
	if r == nil || r.Resolve == nil {
		return nil, auth.ErrWAPArticleAjaxPending
	}
	c, e := r.Resolve(instance)
	if e != nil {
		return nil, e
	}
	return &WAPArticleAjaxBLL{connection: c}, nil
}

func guardArticleAjax(ctx context.Context, conn *sql.Conn, write bool) error {
	var mode, zone, client, encoding, results, catalog, roles string
	var auto int
	if e := conn.QueryRowContext(ctx, articleAjaxSession).Scan(&mode, &zone, &auto, &client, &encoding, &results, &catalog, &roles); e != nil {
		return e
	}
	strict := false
	for _, v := range strings.Split(mode, ",") {
		strict = strict || v == "STRICT_TRANS_TABLES" || v == "STRICT_ALL_TABLES"
	}
	if !strict || zone != "+08:00" || auto != 1 || client != "utf8mb4" || encoding != "utf8mb4" || results != "utf8mb4" || catalog == "" || roles != "NONE" {
		return auth.ErrWAPArticleAjaxPending
	}
	var name, ddl string
	if e := conn.QueryRowContext(ctx, "SHOW CREATE TABLE `wap_book`").Scan(&name, &ddl); e != nil {
		return e
	}
	if name != "wap_book" || !articleAjaxDDLProven(ddl) {
		return auth.ErrWAPArticleAjaxPending
	}
	if !write {
		return nil
	}
	rows, e := conn.QueryContext(ctx, "SHOW GRANTS")
	if e != nil {
		return e
	}
	var grants []string
	for rows.Next() {
		var grant string
		if e := rows.Scan(&grant); e != nil {
			return errors.Join(e, rows.Close())
		}
		grants = append(grants, grant)
	}
	if e := errors.Join(rows.Err(), rows.Close()); e != nil {
		return e
	}
	var partial int
	if e := conn.QueryRowContext(ctx, "SELECT @@global.partial_revokes").Scan(&partial); e != nil {
		return e
	}
	if !nativeAdminDeleteMetadataGrantsVisible(catalog, []string{"wap_book"}, grants, partial) || !nativeAdminForumReplyDeletePrivileges(catalog, map[string][]string{"wap_book": {"SELECT", "UPDATE"}}, grants, partial) {
		return auth.ErrWAPArticleAjaxPending
	}
	var effects int64
	q := "SELECT (SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE EVENT_OBJECT_SCHEMA=? AND EVENT_OBJECT_TABLE=?) + (SELECT COUNT(*) FROM information_schema.REFERENTIAL_CONSTRAINTS WHERE (CONSTRAINT_SCHEMA=? AND TABLE_NAME=?) OR (UNIQUE_CONSTRAINT_SCHEMA=? AND REFERENCED_TABLE_NAME=?))"
	if e := conn.QueryRowContext(ctx, q, catalog, "wap_book", catalog, "wap_book", catalog, "wap_book").Scan(&effects); e != nil {
		return e
	}
	if effects != 0 {
		return auth.ErrWAPArticleAjaxPending
	}
	return nil
}

func (b *WAPArticleAjaxBLL) GetModel(ctx context.Context, id int64) (*auth.WAPArticleAjaxModel, error) {
	if b == nil {
		return nil, legacy.ErrCLRNullString
	}
	if b.connection == nil || b.connection.CommandDB == nil {
		return nil, auth.ErrWAPArticleAjaxPending
	}
	conn, e := b.connection.CommandDB.Conn(ctx)
	if e != nil {
		return nil, e
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	if e := guardArticleAjax(ctx, conn, false); e != nil {
		return nil, e
	}
	rows, e := conn.QueryContext(ctx, articleAjaxSelect, id)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	columns, e := rows.Columns()
	if e != nil {
		return nil, e
	}
	want := strings.Split("id,userid,book_classid,book_title,book_author,book_pub,book_content,book_re,book_click,book_date,sysid,ischeck,xi,nu,han,book_file,book_fileINFO,makerid,book_img,keywords,descriptions", ",")
	if !slices.Equal(columns, want) {
		return nil, auth.ErrWAPArticleAjaxPending
	}
	var raw []sql.NullString
	if rows.Next() {
		raw = make([]sql.NullString, len(want))
		dest := make([]any, len(raw))
		for i := range raw {
			dest[i] = &raw[i]
		}
		if e := rows.Scan(dest...); e != nil {
			return nil, e
		}
	}
	if e := errors.Join(rows.Err(), rows.Close()); e != nil {
		return nil, e
	}
	if e := conn.Close(); e != nil {
		return nil, e
	}
	var decoded []*auth.WAPCounterRow
	if raw != nil {
		row := &auth.WAPCounterRow{Cells: map[string]any{}}
		for i, name := range want {
			v := raw[i]
			var cell any
			if !v.Valid {
				cell = &auth.WAPCountDBNull{}
			} else {
				switch name {
				case "book_date":
					cell, e = signinListDateCell(v.String)
				case "id", "userid", "book_classid", "book_re", "book_click", "sysid", "xi", "nu", "han", "makerid":
					var n int64
					n, e = strconv.ParseInt(v.String, 10, 64)
					cell = &auth.WAPCountInt64{Value: n}
				case "ischeck":
					var n int64
					n, e = strconv.ParseInt(v.String, 10, 16)
					cell = &auth.WAPLinkListInt16{Value: int16(n)}
				default:
					if !utf8.ValidString(v.String) {
						return nil, auth.ErrWAPArticleAjaxPending
					}
					cell = &auth.WAPCountString{Value: legacy.TextFromString(v.String)}
				}
			}
			if e != nil {
				return nil, e
			}
			row.Cells[name] = cell
		}
		decoded = append(decoded, row)
	}
	return auth.MapWAPArticleAjaxDataset(auth.NewWAPCounterDataset(decoded), auth.WAPLinkListDatasetSteps(auth.WAPCounterFormattingZhCN()))
}

func (b *WAPArticleAjaxBLL) IncrementGood(ctx context.Context, site, id legacy.Text) error {
	if b == nil {
		return legacy.ErrCLRNullString
	}
	if b.connection == nil || b.connection.CommandDB == nil {
		return auth.ErrWAPArticleAjaxPending
	}
	conn, e := b.connection.CommandDB.Conn(ctx)
	if e != nil {
		return e
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	// Original string SqlParameter(BigInt) conversion happens after Open.
	siteID, e := legacy.ParseCLRInt64ZhCN(site)
	if e != nil {
		return e
	}
	bookID, e := legacy.ParseCLRInt64ZhCN(id)
	if e != nil {
		return e
	}
	if e := guardArticleAjax(ctx, conn, true); e != nil {
		return e
	}
	_, e = conn.ExecContext(ctx, articleAjaxUpdate, siteID, bookID)
	return e
}
