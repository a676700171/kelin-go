package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const albumUploadInsertSQL = "INSERT INTO `wap_album` (`userid`,`book_classid`,`book_title`,`book_author`,`book_ext`,`book_size`,`book_img`,`book_file`,`book_content`,`book_re`,`book_click`,`book_date`,`ischeck`,`ishidden`,`smalltype`,`makerid`,`HangBiaoShi`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)"

const albumUploadAddSessionSQL = bbsUpdateSessionSQL + ",@@session.auto_increment_increment,@@session.auto_increment_offset"

const albumUploadDDL = "CREATE TABLE `wap_album` (\n" +
	"  `id` bigint NOT NULL AUTO_INCREMENT,\n" +
	"  `userid` bigint DEFAULT NULL,\n" +
	"  `book_classid` bigint DEFAULT NULL,\n" +
	"  `book_title` varchar(500) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `book_author` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `book_ext` varchar(10) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `book_size` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `book_img` longtext COLLATE utf8mb4_bin,\n" +
	"  `book_file` longtext COLLATE utf8mb4_bin,\n" +
	"  `book_content` longtext COLLATE utf8mb4_bin,\n" +
	"  `book_re` bigint DEFAULT '0',\n" +
	"  `book_click` bigint DEFAULT '0',\n" +
	"  `book_date` datetime(3) DEFAULT NULL,\n" +
	"  `isCheck` smallint DEFAULT '0',\n" +
	"  `ishidden` smallint DEFAULT '0',\n" +
	"  `smalltype` bigint DEFAULT NULL,\n" +
	"  `MakerID` bigint DEFAULT NULL,\n" +
	"  `HangBiaoShi` int DEFAULT NULL,\n" +
	"  PRIMARY KEY (`id`)\n" +
	") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC"

func albumUploadDDLProven(ddl string) bool {
	if i := strings.LastIndex(ddl, "\n) ENGINE="); i >= 0 {
		tail := userVisitWriteAutoIncrement.ReplaceAllString(ddl[i:], "")
		ddl = ddl[:i] + strings.ReplaceAll(tail, "  ", " ")
	}
	return ddl == albumUploadDDL
}

func guardAlbumUploadAdd(ctx context.Context, conn *sql.Conn, bytes int64) error {
	var mode, zone, client, connection, results, catalog, roles string
	var auto, packet, increment, offset int64
	if err := conn.QueryRowContext(ctx, albumUploadAddSessionSQL).Scan(&mode, &zone, &auto, &client, &connection, &results, &catalog, &roles, &packet, &increment, &offset); err != nil {
		return err
	}
	strict := false
	for _, flag := range strings.Split(mode, ",") {
		strict = strict || flag == "STRICT_TRANS_TABLES" || flag == "STRICT_ALL_TABLES"
	}
	if !strict || zone != "+08:00" || auto != 1 || client != "utf8mb4" || connection != "utf8mb4" || results != "utf8mb4" || roles != "NONE" || bytes >= packet || increment != 1 || offset != 1 {
		return albumUploadStoragePending("Add strict/autocommit/UTF8/packet profile")
	}
	return guardWAPWriteTableMetadata(ctx, conn, "wap_album", albumUploadDDLProven, catalog)
}

func albumUploadAddParameters(item *auth.WAPAlbumBook) ([]any, int64, error) {
	if item == nil {
		return nil, 0, legacy.ErrCLRNullString
	}
	// Provider coercion follows SqlParameter array order, not INSERT column order.
	values := []any{item.UserID, item.ClassID, item.Title, item.Author, item.Ext, item.Size,
		item.Image, item.File, item.Content, item.Replies, item.Clicks, item.Date, item.IsCheck,
		item.SmallType, item.MakerID, item.HangBiaoShi, item.IsHidden}
	args := make([]any, len(values))
	var bytes int64 = 4096
	for i, value := range values {
		switch v := value.(type) {
		case legacy.Text:
			if v == nil {
				continue // AttachParameters maps null Value to DBNull, not empty text.
			}
			limit := 0
			switch i {
			case 2:
				limit = 500
			case 3, 5:
				limit = 50
			case 4:
				limit = 10
			}
			if !replyAddWellFormed(v) || limit != 0 && len(v) > limit {
				return nil, 0, albumUploadStoragePending(fmt.Sprintf("Add parameter %d NVARCHAR/NTEXT or failed-INSERT domain", i))
			}
			args[i] = v.String()
			bytes += int64(len(v.String()))*2 + 32
		case int64:
			kind := int32(0)
			if i == 12 || i == 16 {
				kind = 16
			} else if i == 15 {
				kind = 8
			}
			if _, err := replyInt64Provider(v, kind); err != nil {
				return nil, 0, fmt.Errorf("Add parameter %d integer provider: %w", i, err)
			}
			args[i] = v
		case legacy.CLRDateTimeValue:
			date, err := bbsAddDateTime(v, false)
			if err != nil {
				return nil, 0, err
			}
			args[i] = date
		default:
			return nil, 0, albumUploadStoragePending("Add original typed parameter")
		}
	}
	return []any{args[0], args[1], args[2], args[3], args[4], args[5], args[6], args[7], args[8],
		args[9], args[10], args[11], args[12], args[16], args[13], args[14], args[15]}, bytes, nil
}

func (b *WAPAlbumBookViewBLL) AddUpload(ctx context.Context, item *auth.WAPAlbumBook) (int32, error) {
	if b == nil || b.replies {
		return 0, albumUploadStoragePending("Add saved album BLL owner")
	}
	if item == nil {
		return 0, legacy.ErrCLRNullString
	}
	copy := *item
	conn, ctx, cancel, err := (&WAPReferenceUserInfoBLL{connection: b.connection}).open(ctx)
	defer cancel()
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	args, bytes, err := albumUploadAddParameters(&copy)
	if err != nil {
		return 0, err
	}
	if err := guardAlbumUploadAdd(ctx, conn, bytes); err != nil {
		return 0, err
	}
	if _, err := conn.ExecContext(ctx, albumUploadInsertSQL, args...); err != nil {
		return 0, err
	}
	// No transaction: identity conversion failure must not undo the committed row.
	var id sql.NullInt64
	if err := conn.QueryRowContext(ctx, "SELECT LAST_INSERT_ID()").Scan(&id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 1, nil // ExecuteScalar null object is distinct from a DBNull cell.
		}
		return 0, err
	}
	if !id.Valid {
		return 0, albumUploadStoragePending("Add DBNull identity is not a null scalar object")
	}
	if id.Int64 < math.MinInt32 || id.Int64 > math.MaxInt32 {
		return 0, legacy.ErrCLROverflow
	}
	return int32(id.Int64), nil
}
