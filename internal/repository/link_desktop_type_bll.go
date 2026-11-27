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

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrLinkDesktopTypeStoragePending = fmt.Errorf("%w: desktop addUser LoadType storage", auth.ErrLinkDesktopAddUserPagePending)

type LinkDesktopTypeBLL struct{ connection *WAPBLLConnection }

func linkDesktopTypePending(stage string) error {
	return fmt.Errorf("%w: %s", ErrLinkDesktopTypeStoragePending, stage)
}

func (r *WAPBLLRuntime) NewLinkDesktopTypeBLL(instance legacy.Text) (*LinkDesktopTypeBLL, error) {
	if r == nil {
		return nil, linkDesktopTypePending("sys_wap_all_type_BLL runtime")
	}
	// The original static assignment is before saved DAL construction.
	if instance != nil {
		instance = append(legacy.Text{}, instance...)
	}
	r.allTypeLast.Store(&instance)
	if r.Resolve == nil {
		return nil, linkDesktopTypePending("sys_wap_all_type_DAL named provider")
	}
	connection, err := r.Resolve(instance)
	if err != nil {
		return nil, err
	}
	return &LinkDesktopTypeBLL{connection: connection}, nil
}

func (r *WAPBLLRuntime) LastLinkDesktopTypeInstance() legacy.Text {
	if r != nil {
		if value := r.allTypeLast.Load(); value != nil {
			if *value == nil {
				return nil
			}
			return append(legacy.Text{}, (*value)...)
		}
	}
	return legacy.Text{}
}

const linkDesktopTypesPrefix = "select b.classid,b.classname,Cast(b.classid as nvarchar(32))+'_'+b.classname as link from [systype] a,[class] b where a.typeid=b.typeid and b.userid='"
const linkDesktopTypesSuffix = "' and (a.typepath='link/index.asp' or a.typepath='link/index.aspx') order by b.rank asc"
const linkDesktopTypesPathMarker = "KELIN_LINK_DESKTOP_TYPE_PATH_PENDING:"

func linkDesktopTypesPathPredicate() string {
	key := wapVuserNarrowSQL("a.`typepath`")
	return "CASE WHEN a.`typepath` IS NOT NULL AND CHAR_LENGTH(a.`typepath`)<=1000 AND NOT REGEXP_LIKE(" + key + ",'[^a-zA-Z0-9._@ ?''/-]','c') THEN CAST(LOWER(RTRIM(" + key + ")) AS BINARY) IN (CAST('link/index.asp' AS BINARY),CAST('link/index.aspx' AS BINARY)) ELSE CAST(JSON_EXTRACT(CONCAT('" + linkDesktopTypesPathMarker + "',COALESCE(a.`typepath`,'')),'$') AS SIGNED) END"
}

var linkDesktopTypesSQL = "SELECT b.`classid`,b.`classname`,CONCAT(CAST(b.`classid` AS CHAR(32) CHARACTER SET utf8mb4),'_',b.`classname`) AS `link` FROM `systype` a INNER JOIN `class` b ON a.`typeid`=b.`typeid` WHERE b.`userid`=CAST(? AS DECIMAL(38,0)) AND " + linkDesktopTypesPathPredicate() + " ORDER BY b.`rank` ASC"

func planLinkDesktopTypes(source legacy.Text) (string, error) {
	// Only this caller's raw query is admitted; no generic SQL translator or
	// inferred owner/site predicate is added to the original expression.
	for _, unit := range source {
		if unit > 127 {
			return "", linkDesktopTypePending("quoted UserID outside witnessed ASCII SQL domain")
		}
	}
	s := source.String()
	if len(s) < len(linkDesktopTypesPrefix)+len(linkDesktopTypesSuffix) || !strings.HasPrefix(s, linkDesktopTypesPrefix) || !strings.HasSuffix(s, linkDesktopTypesSuffix) {
		return "", linkDesktopTypePending("original three-column joined query")
	}
	user := s[len(linkDesktopTypesPrefix) : len(s)-len(linkDesktopTypesSuffix)]
	digits := user
	if strings.HasPrefix(digits, "+") || strings.HasPrefix(digits, "-") {
		digits = digits[1:]
	}
	if digits == "" {
		return "", linkDesktopTypePending("quoted SQL integer conversion")
	}
	for _, unit := range digits {
		if unit < '0' || unit > '9' {
			return "", linkDesktopTypePending("quoted SQL integer expression")
		}
	}
	n, err := strconv.ParseInt(user, 10, 64)
	if err != nil {
		return "", linkDesktopTypePending("quoted SQL integer range")
	}
	return strconv.FormatInt(n, 10), nil
}

const linkDesktopTypesSessionSQL = "SELECT @@session.sql_mode,@@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE()"

func guardLinkDesktopTypes(ctx context.Context, conn *sql.Conn) error {
	var mode, client, connection, results, catalog, roles string
	var auto int
	if err := conn.QueryRowContext(ctx, linkDesktopTypesSessionSQL).Scan(&mode, &auto, &client, &connection, &results, &catalog, &roles); err != nil {
		return err
	}
	strict := false
	for _, flag := range strings.Split(mode, ",") {
		strict = strict || flag == "STRICT_TRANS_TABLES" || flag == "STRICT_ALL_TABLES"
	}
	if !strict || auto != 1 || client != "utf8mb4" || connection != "utf8mb4" || results != "utf8mb4" || catalog == "" || roles != "NONE" {
		return linkDesktopTypePending("strict/autocommit/UTF8/catalog/role profile")
	}
	for _, table := range []string{"class", "systype"} {
		var name, ddl string
		if err := conn.QueryRowContext(ctx, "SHOW CREATE TABLE `"+table+"`").Scan(&name, &ddl); err != nil {
			return err
		}
		proven := linkReturnClassDDLProven(ddl)
		if table == "systype" {
			proven = linkClassConfigAllSystypeDDLProven(ddl)
		}
		if name != table || !proven {
			return linkDesktopTypePending("complete witnessed " + table + " DDL")
		}
	}
	return nil
}

func (b *LinkDesktopTypeBLL) GetListBySQL(ctx context.Context, source legacy.Text) (*auth.LinkDesktopTypeDataset, error) {
	if b == nil {
		return nil, legacy.ErrCLRNullString
	}
	c := b.connection
	if c == nil || c.CommandDB == nil {
		return nil, linkDesktopTypePending("saved type DAL command pool")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	// DbHelperSQL opens before setting CommandTimeout=120.
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	user, err := planLinkDesktopTypes(source)
	if err != nil {
		return nil, err
	}
	if err := guardLinkDesktopTypes(ctx, conn); err != nil {
		return nil, err
	}
	rows, err := conn.QueryContext(ctx, linkDesktopTypesSQL, user)
	if err != nil {
		var native *mysql.MySQLError
		if errors.As(err, &native) && native.Number == 3141 {
			return nil, linkDesktopTypePending("unproved CI_AS typepath comparison domain")
		}
		return nil, err
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !slices.Equal(names, []string{"classid", "classname", "link"}) {
		return nil, linkDesktopTypePending("original three-column projection")
	}
	var values []*auth.WAPCounterRow
	for rows.Next() {
		var id sql.NullInt64
		var name, link sql.NullString
		if err := rows.Scan(&id, &name, &link); err != nil {
			return nil, err
		}
		row := &auth.WAPCounterRow{Cells: map[string]any{"classid": &auth.WAPCountDBNull{}, "classname": &auth.WAPCountDBNull{}, "link": &auth.WAPCountDBNull{}}}
		if id.Valid {
			row.Cells["classid"] = &auth.WAPCountInt64{Value: id.Int64}
		}
		for _, value := range []struct {
			column string
			cell   sql.NullString
		}{{"classname", name}, {"link", link}} {
			if value.cell.Valid {
				if !utf8.ValidString(value.cell.String) {
					return nil, linkDesktopTypePending("Unicode dataset string materialization")
				}
				row.Cells[value.column] = &auth.WAPCountString{Value: legacy.TextFromString(value.cell.String)}
			}
		}
		values = append(values, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return auth.NewLinkDesktopTypeDataset(values), nil
}
