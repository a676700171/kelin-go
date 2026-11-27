package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrWAPLinkClassConfigAllWritePending = fmt.Errorf("%w: original Link ClassConfigAll storage domain", auth.ErrWAPLinkPending)

const linkClassConfigAllSingleSQL = "UPDATE `class` SET `smallimg`=? WHERE `userid`=CAST(? AS DECIMAL(38,0)) AND `classid`=CAST(? AS DECIMAL(38,0))"
const linkClassConfigAllPathMarker = "KELIN_LINK_CLASS_CONFIG_ALL_PATH_PENDING:"

var linkClassConfigAllAllSQL = "UPDATE `class` SET `smallimg`=? WHERE `userid`=CAST(? AS DECIMAL(38,0)) AND `typeid`=(SELECT `typeid` FROM `systype` WHERE " + linkClassConfigAllPathPredicate() + ")"

func linkClassConfigAllPathPredicate() string {
	key := wapVuserNarrowSQL("`typepath`")
	// This is the existing finite CI_AS key, not MySQL collation equivalence.
	// A scalar without LIMIT rejects an unproved unordered TOP1 winner. Keep
	// the predicate in the UPDATE, rather than adding a read/write race window.
	return "CASE WHEN `typepath` IS NOT NULL AND CHAR_LENGTH(`typepath`)<=1000 AND NOT REGEXP_LIKE(" + key + ",'[^a-zA-Z0-9._@ ?''/-]','c') THEN CAST(LOWER(RTRIM(" + key + ")) AS BINARY)=CAST('link/index.aspx' AS BINARY) ELSE CAST(JSON_EXTRACT(CONCAT('" + linkClassConfigAllPathMarker + "',COALESCE(`typepath`,'')),'$') AS SIGNED) END"
}

type linkClassConfigAllWritePlan struct {
	query, value string
	args         []any
	all          bool
}

func linkClassConfigAllWritePending(stage string) error {
	return fmt.Errorf("%w: %s", ErrWAPLinkClassConfigAllWritePending, stage)
}

func linkClassConfigAllSystypeDDLProven(ddl string) bool {
	if toGroupViewSystypeDDLProven(ddl) {
		return true
	}
	// The current source table has a NULL date default and DYNAMIC row format.
	// Admit its complete witness only here; the older joined-read guard stays closed.
	for name, kind := range map[string]string{"typename": "varchar(50)", "typepath": "varchar(1000)", "remark": "varchar(1000)"} {
		prefix := "\n  `" + name + "` " + kind
		ddl = strings.Replace(ddl, prefix+" CHARACTER SET utf8mb4 COLLATE utf8mb4_bin", prefix+" COLLATE utf8mb4_bin", 1)
	}
	return wapIndexEditDDLHash(ddl) == "C773F5CF3A9D689CA72DB2110FEBFB0B3C58E8C298C8F66E9B49A55219824B9B"
}

func planWAPLinkClassConfigAllWrite(source legacy.Text) (linkClassConfigAllWritePlan, error) {
	fail := func(stage string) (linkClassConfigAllWritePlan, error) {
		return linkClassConfigAllWritePlan{}, linkClassConfigAllWritePending(stage)
	}
	tokens, literals, err := userVisitWriteTokens(source)
	if err != nil {
		return fail("original SQL token/literal domain")
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}
	if !p.take("update") || p.ident() != "class" || !p.take("set") || p.ident() != "smallimg" || !p.take("=") || p.pos >= len(tokens) || tokens[p.pos].kind != "string" {
		return fail("only the original non-N smallimg assignment")
	}
	index, _ := strconv.Atoi(tokens[p.pos].text)
	value := literals[index]
	p.pos++
	for _, unit := range value {
		if unit == '\'' || unit == 0 {
			return fail("quoted/embedded-NUL assignment domain")
		}
	}
	// smallimg is original NTEXT. Sixteen is a LOB pointer size, not a cap;
	// do not revalidate submitted slots or trim their text here.
	text, err := legacy.ClassSQLText(value, 0)
	if err != nil {
		return linkClassConfigAllWritePlan{}, err
	}
	if !p.take("where") || p.ident() != "userid" || !p.take("=") {
		return fail("original site predicate")
	}
	site, err := linkReturnNumber(&p)
	if err != nil || !p.take("and") {
		return fail("site SQL integer literal/conjunction")
	}
	plan := linkClassConfigAllWritePlan{value: text, args: []any{text, site}}
	switch p.ident() {
	case "classid":
		if !p.take("=") {
			return fail("single-class equality")
		}
		id, err := linkReturnNumber(&p)
		if err != nil {
			return fail("class SQL integer literal")
		}
		plan.query = linkClassConfigAllSingleSQL
		plan.args = append(plan.args, id)
	case "typeid":
		if !p.take("=") || !p.take("(") || !p.take("select") || !p.take("top") || !p.take("1") || p.ident() != "typeid" || !p.take("from") || p.ident() != "systype" || !p.take("where") || p.ident() != "typepath" || !p.take("=") || p.pos >= len(tokens) || tokens[p.pos].kind != "string" {
			return fail("original site-wide TOP1 path subquery")
		}
		index, _ := strconv.Atoi(tokens[p.pos].text)
		p.pos++
		if !slices.Equal(literals[index], legacy.TextFromString("link/index.aspx")) || !p.take(")") {
			return fail("only original link/index.aspx literal")
		}
		plan.query, plan.all = linkClassConfigAllAllSQL, true
	default:
		return fail("single-class or site-wide type predicate")
	}
	if p.pos != len(tokens) {
		return fail("trailing expression/batch or added predicate")
	}
	return plan, nil
}

func guardWAPLinkClassConfigAllWrite(ctx context.Context, conn *sql.Conn, plan linkClassConfigAllWritePlan) error {
	var mode, zone, client, connection, results, catalog, roles string
	var auto, packet int64
	if err := conn.QueryRowContext(ctx, bbsUpdateSessionSQL).Scan(&mode, &zone, &auto, &client, &connection, &results, &catalog, &roles, &packet); err != nil {
		return err
	}
	strict := false
	for _, flag := range strings.Split(mode, ",") {
		strict = strict || flag == "STRICT_TRANS_TABLES" || flag == "STRICT_ALL_TABLES"
	}
	if !strict || auto != 1 || client != "utf8mb4" || connection != "utf8mb4" || results != "utf8mb4" || catalog == "" || roles != "NONE" || int64(len(plan.query))+int64(len(plan.value))+128 >= packet {
		return linkClassConfigAllWritePending("strict/autocommit/UTF8/catalog/role/packet profile")
	}
	if err := guardWAPWriteTableMetadata(ctx, conn, "class", linkReturnClassDDLProven, catalog); err != nil {
		if errors.Is(err, auth.ErrWAPUserVisitDALPending) {
			return linkClassConfigAllWritePending("complete class DDL/trigger visibility/absence")
		}
		return err
	}
	if plan.all {
		var table, ddl string
		if err := conn.QueryRowContext(ctx, "SHOW CREATE TABLE `systype`").Scan(&table, &ddl); err != nil {
			return err
		}
		if table != "systype" || !linkClassConfigAllSystypeDDLProven(ddl) {
			return linkClassConfigAllWritePending("complete original systype DDL")
		}
	}
	return nil
}

func (c *WAPBLLConnection) ExecuteWAPLinkClassConfigAllQuery(ctx context.Context, source legacy.Text) (int32, error) {
	if c == nil || c.CommandDB == nil {
		return 0, linkClassConfigAllWritePending("saved MainBLL command pool")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if len(source) == 0 {
		return 0, &WAPUserVisitEmptyCommand{}
	}
	if !c.userVisitWriteFoundRows {
		return 0, linkClassConfigAllWritePending("CLIENT_FOUND_ROWS proof")
	}
	plan, err := planWAPLinkClassConfigAllWrite(source)
	if err != nil {
		return 0, err
	}
	if err := guardWAPLinkClassConfigAllWrite(ctx, conn, plan); err != nil {
		return 0, err
	}
	result, err := conn.ExecContext(ctx, plan.query, plan.args...)
	if err != nil {
		var native *mysql.MySQLError
		if plan.all && errors.As(err, &native) && (native.Number == 1242 || native.Number == 3141) {
			return 0, linkClassConfigAllWritePending("unordered TOP1 multiple matches or unproved CI_AS path domain")
		}
		return 0, err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	if count < 0 || count > math.MaxInt32 {
		return 0, linkClassConfigAllWritePending("ExecuteQuery Int32 matched-row count")
	}
	return int32(count), nil
}

// This independent adapter does not expand the existing generic SQL guard.
func (b *WAPUserBLL) UpdateWAPLinkClassConfigAllSQL(ctx context.Context, source legacy.Text) (int64, error) {
	return b.updateBookManagementSQL(ctx, source, (*WAPBLLConnection).ExecuteWAPLinkClassConfigAllQuery, ErrWAPLinkClassConfigAllWritePending)
}
