package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"regexp"
	"strings"

	"kelin-go/internal/auth"
)

var wapIndexEditIdentityDDL = regexp.MustCompile(` AUTO_INCREMENT=[0-9]+`)

// Only the changing allocator is omitted from the complete mapped DDL witness.
func wapIndexEditDDLHash(ddl string) string {
	return fmt.Sprintf("%X", sha256.Sum256([]byte(wapIndexEditIdentityDDL.ReplaceAllString(ddl, ""))))
}

func wapIndexEditStyleDDLProven(ddl string) bool {
	// Recreating the witnessed table makes MySQL spell out the already-effective
	// utf8mb4 on these three columns. Do not normalize unknown declarations.
	for name, kind := range map[string]string{"style_name": "varchar(20)", "style": "longtext", "style_color": "varchar(7)"} {
		prefix := "\n  `" + name + "` " + kind
		ddl = strings.Replace(ddl, prefix+" CHARACTER SET utf8mb4 COLLATE utf8mb4_bin", prefix+" COLLATE utf8mb4_bin", 1)
	}
	return wapIndexEditDDLHash(ddl) == "C0C01A49A6D5CDF70E03C9475A2D523829723F18B97814C2F7232AA6619AB154"
}

func wapIndexEditClassDDLProven(ddl string) bool {
	for name, kind := range map[string]string{
		"classname": "varchar(50)", "position": "varchar(50)", "smallimg": "longtext", "siteimg": "varchar(255)",
		"siterowremark": "longtext", "sitedowntip": "longtext", "adminusername": "varchar(200)", "introduce": "longtext",
		"password": "varchar(50)", "needMoney": "varchar(10)", "subMoney": "varchar(10)", "allowUser": "varchar(500)",
		"topicID": "varchar(50)", "bbsFace": "longtext", "bbsType": "longtext",
	} {
		prefix := "\n  `" + name + "` " + kind
		ddl = strings.Replace(ddl, prefix+" CHARACTER SET utf8mb4 COLLATE utf8mb4_bin", prefix+" COLLATE utf8mb4_bin", 1)
	}
	return wapIndexEditDDLHash(ddl) == "BB6BDCC25B5E4C00DC45E25BB420E1072BA7822C0B578060FF0E51A39CF1C6B2"
}

func guardWapIndexEditWrite(ctx context.Context, conn *sql.Conn, table string, proven func(string) bool) error {
	var mode, client, connection, results, catalog, roles string
	var auto int
	if err := conn.QueryRowContext(ctx, "SELECT @@session.sql_mode,@@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE()").Scan(&mode, &auto, &client, &connection, &results, &catalog, &roles); err != nil {
		return err
	}
	strict := false
	for _, item := range strings.Split(mode, ",") {
		strict = strict || item == "STRICT_ALL_TABLES" || item == "STRICT_TRANS_TABLES"
	}
	if !strict || auto != 1 || client != "utf8mb4" || connection != "utf8mb4" || results != "utf8mb4" || roles != "NONE" {
		return auth.ErrWapIndexEditPending
	}
	return guardWAPWriteTableMetadata(ctx, conn, table, proven, catalog)
}
