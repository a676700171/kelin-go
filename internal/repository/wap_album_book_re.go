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

func albumReStoragePending(stage string) error {
	return fmt.Errorf("%w: %s", auth.ErrWAPAlbumBookRePending, stage)
}

func (b *WAPAlbumBookViewBLL) CommentList(ctx context.Context, q auth.WAPMyAlbumQuery) ([]*auth.WAPAlbumReply, error) {
	return b.albumReplies(ctx, q, b != nil && b.reference)
}

func (b *WAPAlbumBookViewBLL) CommentCount(ctx context.Context, where legacy.Text) (int32, error) {
	if b == nil || !b.replies {
		return 0, albumReStoragePending("count owner")
	}
	conn, ctx, cancel, err := (&WAPReferenceUserInfoBLL{connection: b.connection}).open(ctx)
	defer cancel()
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	plan, err := planAlbumReplyPredicate(where)
	if err != nil {
		return 0, err
	}
	rows, err := readReferenceUserInfoRows(ctx, conn, strings.Replace(plan.query, "SELECT *", "SELECT `devid`", 1), plan.args...)
	if err != nil {
		return 0, err
	}
	var count int64
	for _, row := range rows {
		cell, ok := row["devid"]
		if !ok {
			return 0, albumReStoragePending("count devid column")
		}
		if !cell.Valid {
			continue
		}
		text, err := row.text("devid")
		if err != nil {
			return 0, err
		}
		key, err := bbsHasReplyKey(text)
		if err != nil {
			return 0, err
		}
		if key == plan.siteKey {
			count++
		}
	}
	if count > math.MaxInt32 {
		return 0, legacy.ErrCLROverflow
	}
	return int32(count), nil
}

// Independent from Click: the original Add commits this before model parsing.
func (b *WAPAlbumBookViewBLL) CommentCounter(ctx context.Context, site, id, kind legacy.Text) error {
	if b == nil || b.replies || kind.String() != "1" {
		return albumReStoragePending("comment counter owner/type")
	}
	siteID, err := legacy.ParseCLRInt64ZhCN(site)
	if err != nil {
		return err
	}
	bookID, err := legacy.ParseCLRInt64ZhCN(id)
	if err != nil {
		return err
	}
	return b.connection.referenceUserInfoExecute(ctx, "UPDATE `wap_album` SET `book_re`=`book_re`+1 WHERE `userid`=? AND `id`=?", siteID, bookID)
}

const albumCommentInsertSQL = "INSERT INTO `wap_albumre` (`devid`,`userid`,`nickname`,`classid`,`bookid`,`content`,`redate`,`ischeck`,`HangBiaoShi`) VALUES (?,?,?,?,?,?,?,?,?)"

const albumCommentDDL = "CREATE TABLE `wap_albumre` (\n" +
	"  `id` bigint NOT NULL AUTO_INCREMENT,\n" +
	"  `devid` varchar(255) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `userid` bigint DEFAULT NULL,\n" +
	"  `nickname` varchar(100) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `classid` bigint DEFAULT NULL,\n" +
	"  `bookid` bigint DEFAULT NULL,\n" +
	"  `content` longtext COLLATE utf8mb4_bin,\n" +
	"  `redate` datetime DEFAULT NULL,\n" +
	"  `isCheck` smallint DEFAULT '0',\n" +
	"  `HangBiaoShi` int DEFAULT NULL,\n" +
	"  PRIMARY KEY (`id`)\n" +
	") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC"

func albumCommentDDLProven(ddl string) bool {
	if i := strings.LastIndex(ddl, "\n) ENGINE="); i >= 0 {
		tail := userVisitWriteAutoIncrement.ReplaceAllString(ddl[i:], "")
		ddl = ddl[:i] + strings.ReplaceAll(tail, "  ", " ")
	}
	return ddl == albumCommentDDL
}

func guardAlbumComment(ctx context.Context, conn *sql.Conn, bytes int64) error {
	var mode, zone, client, connection, results, catalog, roles string
	var auto, packet int64
	if err := conn.QueryRowContext(ctx, bbsUpdateSessionSQL).Scan(&mode, &zone, &auto, &client, &connection, &results, &catalog, &roles, &packet); err != nil {
		return err
	}
	strict := false
	for _, flag := range strings.Split(mode, ",") {
		strict = strict || flag == "STRICT_TRANS_TABLES" || flag == "STRICT_ALL_TABLES"
	}
	if !strict || zone != "+08:00" || auto != 1 || client != "utf8mb4" || connection != "utf8mb4" || results != "utf8mb4" || roles != "NONE" || bytes >= packet {
		return albumReStoragePending("strict/autocommit/UTF8/packet profile")
	}
	return guardWAPWriteTableMetadata(ctx, conn, "wap_albumre", albumCommentDDLProven, catalog)
}

func albumCommentParameters(item *auth.WAPAlbumReply) ([]any, int64, error) {
	if item == nil {
		return nil, 0, legacy.ErrCLRNullString
	}
	var bytes int64 = 4096
	for _, pair := range []struct {
		value legacy.Text
		limit int
	}{{item.DeviceID, 255}, {item.Nickname, 100}, {item.Content, replyContentUTF16Limit}} {
		if pair.value == nil || !replyAddWellFormed(pair.value) || len(pair.value) > pair.limit {
			return nil, 0, albumReStoragePending("NVARCHAR/NTEXT provider or failed-INSERT domain")
		}
		bytes += int64(len(pair.value.String()))*2 + 32
	}
	date, err := bbsAddDateTime(item.Date, true)
	if err != nil {
		return nil, 0, err
	}
	if item.IsCheck < math.MinInt16 || item.IsCheck > math.MaxInt16 {
		return nil, 0, albumReStoragePending("SMALLINT conversion / failed-INSERT identity domain")
	}
	return []any{item.DeviceID.String(), item.UserID, item.Nickname.String(), item.ClassID, item.BookID, item.Content.String(), date, item.IsCheck, item.HangBiaoShi}, bytes, nil
}

func (b *WAPAlbumBookViewBLL) AddComment(ctx context.Context, item *auth.WAPAlbumReply) (int32, error) {
	if b == nil || !b.replies {
		return 0, albumReStoragePending("comment Add owner")
	}
	if item == nil {
		return 0, legacy.ErrCLRNullString
	}
	// Property reads attach parameters before Open; provider coercion is later.
	copy := *item
	conn, ctx, cancel, err := (&WAPReferenceUserInfoBLL{connection: b.connection}).open(ctx)
	defer cancel()
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	args, bytes, err := albumCommentParameters(&copy)
	if err != nil {
		return 0, err
	}
	if err := guardAlbumComment(ctx, conn, bytes); err != nil {
		return 0, err
	}
	if _, err := conn.ExecContext(ctx, albumCommentInsertSQL, args...); err != nil {
		return 0, err
	}
	var id sql.NullInt64
	if err := conn.QueryRowContext(ctx, "SELECT LAST_INSERT_ID()").Scan(&id); err != nil {
		return 0, err
	}
	if !id.Valid {
		return 1, nil
	}
	if id.Int64 < math.MinInt32 || id.Int64 > math.MaxInt32 {
		return 0, legacy.ErrCLROverflow
	}
	return int32(id.Int64), nil
}
