package repository

import (
	"context"
	"database/sql"
	"math"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPLinkBLL struct{ connection *WAPBLLConnection }

func (r *WAPBLLRuntime) NewLinkBLL(instance legacy.Text) (*WAPLinkBLL, error) {
	if r == nil {
		return nil, linkStoragePending("link BLL runtime")
	}
	r.linkLast.Store(&instance)
	if r.Resolve == nil {
		return nil, linkStoragePending("link DAL named connection")
	}
	c, err := r.Resolve(instance)
	if err != nil {
		return nil, err
	}
	return &WAPLinkBLL{connection: c}, nil
}

func (r *WAPBLLRuntime) LastLinkInstance() legacy.Text {
	if r != nil {
		if value := r.linkLast.Load(); value != nil {
			return *value
		}
	}
	return legacy.Text{}
}

// Exact observed actor SHOW CREATE, excluding only its moving allocator in
// the ENGINE tail. PK_wap_link is UNIQUE, not PRIMARY; defaults/NULL stay exact.
const linkAddDDL = "CREATE TABLE `wap_link` (\n" +
	"  `id` bigint NOT NULL AUTO_INCREMENT,\n" +
	"  `userid` bigint DEFAULT '0',\n" +
	"  `book_classid` bigint DEFAULT NULL,\n" +
	"  `book_title` varchar(255) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `book_author` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `book_pub` varchar(1000) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `book_content` varchar(2000) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `book_re` bigint DEFAULT '0',\n" +
	"  `book_click` bigint DEFAULT '0',\n" +
	"  `book_date` datetime DEFAULT NULL,\n" +
	"  `book_good` int DEFAULT '0',\n" +
	"  `book_top` int DEFAULT '0',\n" +
	"  `ishidden` smallint DEFAULT '0',\n" +
	"  `last_time` datetime(3) DEFAULT NULL,\n" +
	"  `smalltype` bigint DEFAULT NULL,\n" +
	"  `MakerID` bigint DEFAULT NULL,\n" +
	"  `HangBiaoShi` int DEFAULT NULL,\n" +
	"  `redirectURL` varchar(200) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `book_img` varchar(200) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `book_file` longtext COLLATE utf8mb4_bin,\n" +
	"  UNIQUE KEY `PK_wap_link` (`id`),\n" +
	"  KEY `PK_userid` (`userid`),\n" +
	"  KEY `PK_book_classid` (`book_classid`)\n" +
	") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC"

func linkAddDDLProven(ddl string) bool {
	if i := strings.LastIndex(ddl, "\n) ENGINE="); i >= 0 {
		tail := userVisitWriteAutoIncrement.ReplaceAllString(ddl[i:], "")
		ddl = ddl[:i] + strings.ReplaceAll(tail, "  ", " ")
	}
	return ddl == linkAddDDL
}

const linkAddSessionSQL = "SELECT @@session.sql_mode,@@session.time_zone,@@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE(),@@session.max_allowed_packet,@@session.auto_increment_increment,@@session.auto_increment_offset"

func guardWAPLinkAdd(ctx context.Context, conn *sql.Conn, packetBytes int64) error {
	var mode, zone, client, connection, results, catalog, roles string
	var auto, packet, increment, offset int64
	if err := conn.QueryRowContext(ctx, linkAddSessionSQL).Scan(&mode, &zone, &auto, &client, &connection, &results, &catalog, &roles, &packet, &increment, &offset); err != nil {
		return err
	}
	strict := false
	for _, flag := range strings.Split(mode, ",") {
		strict = strict || flag == "STRICT_TRANS_TABLES" || flag == "STRICT_ALL_TABLES"
	}
	if !strict || zone != "+08:00" || auto != 1 || client != "utf8mb4" || connection != "utf8mb4" || results != "utf8mb4" || roles != "NONE" || increment != 1 || offset != 1 || packetBytes >= packet {
		return linkStoragePending("Add strict/autocommit/UTF8/identity/packet profile")
	}
	if err := guardWAPWriteTableMetadata(ctx, conn, "wap_link", linkAddDDLProven, catalog); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx, "SET SESSION information_schema_stats_expiry=0"); err != nil {
		return err
	}
	var allocator sql.NullInt64
	if err := conn.QueryRowContext(ctx, "SELECT AUTO_INCREMENT FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='wap_link' AND TABLE_TYPE='BASE TABLE'").Scan(&allocator); err != nil {
		return err
	}
	if !allocator.Valid || allocator.Int64 <= 0 || allocator.Int64 >= math.MaxInt64 {
		return linkStoragePending("Add positive native BIGINT allocator")
	}
	return nil
}

func (b *WAPLinkBLL) Add(ctx context.Context, model *auth.WAPLinkModel) (int32, error) {
	if b == nil || model == nil {
		return 0, legacy.ErrCLRNullString
	}
	// Original property reads box parameters before ExecuteScalar constructs
	// and opens its connection. Provider conversion happens only after Open.
	snapshot := *model
	c := b.connection
	if c == nil || c.CommandDB == nil {
		return 0, linkStoragePending("Add saved command pool")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	plan, err := planWAPLinkAdd(&snapshot)
	if err != nil {
		return 0, err
	}
	if err := guardWAPLinkAdd(ctx, conn, plan.packetBytes); err != nil {
		return 0, err
	}
	return executeWAPLinkAdd(ctx, conn, plan)
}
