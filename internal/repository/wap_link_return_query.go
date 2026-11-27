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
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func linkReturnStoragePending(stage string) error {
	return fmt.Errorf("%w: gourl storage %s", auth.ErrWAPLinkPending, stage)
}

// These are SQL literals, not another CLR Parse. Accept signed/zero-padded
// Int64 literals only; expressions and wider SQL numeric types stay pending.
func linkReturnNumber(p *userVisitWriteParser) (string, error) {
	sign := ""
	if p.take("+") {
		sign = "+"
	} else if p.take("-") {
		sign = "-"
	}
	if p.pos >= len(p.tokens) || p.tokens[p.pos].kind != "integer" {
		return "", linkReturnStoragePending("integer literal")
	}
	value := sign + p.tokens[p.pos].text
	p.pos++
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return "", linkReturnStoragePending("integer literal range/expression")
	}
	return strconv.FormatInt(n, 10), nil
}

func planLinkReturnWrite(source legacy.Text) (userVisitWritePlan, error) {
	tokens, literals, err := userVisitWriteTokens(source)
	if err != nil {
		return userVisitWritePlan{}, linkReturnStoragePending("UPDATE token domain")
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}
	if !p.take("update") {
		return userVisitWritePlan{}, linkReturnStoragePending("UPDATE shape")
	}
	switch p.ident() {
	case "wap_link":
		if !p.take("set") || p.ident() != "book_re" || !p.take("=") || p.ident() != "book_re" || !p.take("+") || !p.take("1") || !p.take(",") || p.ident() != "last_time" || !p.take("=") || !p.take("getdate") || !p.take("(") || !p.take(")") || !p.take("where") || p.ident() != "id" || !p.take("=") {
			return userVisitWritePlan{}, linkReturnStoragePending("id-only counter/clock assignment")
		}
		id, err := linkReturnNumber(&p)
		if err != nil || p.pos != len(tokens) {
			return userVisitWritePlan{}, linkReturnStoragePending("counter predicate expression")
		}
		return userVisitWritePlan{table: "wap_link", query: "UPDATE `wap_link` SET `book_re`=CAST(`book_re` AS DECIMAL(38,0))+1,`last_time`=" + visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)") + " WHERE `id`=CAST(? AS DECIMAL(38,0))", args: []any{id}}, nil
	case "fcount":
		if !p.take("set") || p.ident() != "submoneyflag" || !p.take("=") {
			return userVisitWritePlan{}, linkReturnStoragePending("flag assignment")
		}
		flag, err := p.literalWithByteLimit(0)
		if err != nil || !p.take("where") || p.ident() != "fip" || !p.take("=") {
			return userVisitWritePlan{}, linkReturnStoragePending("flag non-N literal/predicate")
		}
		ip, err := p.literal()
		if err != nil {
			return userVisitWritePlan{}, linkReturnStoragePending("fip non-N literal")
		}
		key, err := userVisitIPKey(legacy.TextFromString(ip))
		if err != nil {
			return userVisitWritePlan{}, linkReturnStoragePending("fip comparison domain")
		}
		args := []any{flag}
		for _, name := range []string{"fuserid", "userid"} {
			if !p.take("and") || p.ident() != name || !p.take("=") {
				return userVisitWritePlan{}, linkReturnStoragePending("flag numeric predicates")
			}
			n, err := linkReturnNumber(&p)
			if err != nil {
				return userVisitWritePlan{}, err
			}
			args = append(args, n)
		}
		if p.pos != len(tokens) || args[2] != "0" {
			return userVisitWritePlan{}, linkReturnStoragePending("flag user-zero/trailing expression")
		}
		// Reuse the existing atomic comparison SQL, without widening that old
		// parser. Only this gourl parser admits its raw numeric literal domain.
		canonical := "update [fcount] set SubMoneyFlag='' where fip='' and fuserid=0 and userid=0"
		template, err := planFcountPasswordFlagWrite(legacy.TextFromString(canonical))
		if err != nil {
			return userVisitWritePlan{}, err
		}
		return userVisitWritePlan{table: "fcount", query: template.query, args: append(args, key)}, nil
	}
	return userVisitWritePlan{}, linkReturnStoragePending("UPDATE table")
}

const linkReturnSessionSQL = "SELECT @@session.sql_mode,@@session.time_zone,@@session.autocommit,CURRENT_TIMESTAMP(6),@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE(),@@session.max_allowed_packet"

func guardLinkReturnWrite(ctx context.Context, conn *sql.Conn, plan userVisitWritePlan) error {
	var mode, zone, clock, client, encoding, results, catalog, roles string
	var auto, packet int64
	if err := conn.QueryRowContext(ctx, linkReturnSessionSQL).Scan(&mode, &zone, &auto, &clock, &client, &encoding, &results, &catalog, &roles, &packet); err != nil {
		return err
	}
	strict := false
	for _, item := range strings.Split(mode, ",") {
		strict = strict || item == "STRICT_TRANS_TABLES" || item == "STRICT_ALL_TABLES"
	}
	var bytes int64 = 4096
	for _, value := range plan.args {
		if text, ok := value.(string); ok {
			bytes += int64(len(text))*2 + 32
		}
	}
	if !strict || zone != "+08:00" || auto != 1 || client != "utf8mb4" || encoding != "utf8mb4" || results != "utf8mb4" || roles != "NONE" || bytes >= packet || clock < "1753-01-01" || clock >= "9999-12-31 23:59:59.998500" {
		return linkReturnStoragePending("strict/autocommit/Shanghai/DATETIME/packet profile")
	}
	proof := linkAddDDLProven
	if plan.table == "fcount" {
		proof = visitCommandDDLProven(plan)
	}
	return guardWAPWriteTableMetadata(ctx, conn, plan.table, proof, catalog)
}

// Each call has its own lease/autocommit command. A later call's failure must
// not roll back the preceding counter UPDATE, even when the affected count is 0.
func (c *WAPBLLConnection) ExecuteWAPLinkReturnQuery(ctx context.Context, source legacy.Text) (int64, error) {
	if c == nil || c.CommandDB == nil {
		return 0, linkReturnStoragePending("saved command pool")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	plan, err := planLinkReturnWrite(source)
	if err != nil {
		return 0, err
	}
	if !c.userVisitWriteFoundRows {
		return 0, linkReturnStoragePending("CLIENT_FOUND_ROWS")
	}
	if err := guardLinkReturnWrite(ctx, conn, plan); err != nil {
		return 0, err
	}
	result, err := conn.ExecContext(ctx, plan.query, plan.args...)
	if err != nil {
		var native *mysql.MySQLError
		if errors.As(err, &native) && native.Number == 3141 && plan.table == "fcount" {
			return 0, linkReturnStoragePending("atomic stored fip comparison")
		}
		return 0, err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	if n < 0 || n > math.MaxInt32 {
		return 0, linkReturnStoragePending("ExecuteNonQuery Int32 result")
	}
	return n, nil
}

const linkReturnClassSQL = "SELECT `classid`,`smallimg` FROM `class` WHERE `classid`=(SELECT `book_classid` FROM `wap_link` WHERE `id`=CAST(? AS DECIMAL(38,0)) LIMIT 1)"

func planLinkReturnClass(command int32, source legacy.Text) (string, error) {
	if command != 1 {
		return "", linkReturnStoragePending("CommandType.Text")
	}
	const prefix = "select classid,smallimg from [class] where classid =(select top 1 book_classid from wap_link where id="
	if !slices.Equal(source, legacy.TextFromString(source.String())) || !strings.HasPrefix(source.String(), prefix) || !strings.HasSuffix(source.String(), ")") {
		return "", linkReturnStoragePending("class SELECT shape")
	}
	raw := strings.TrimSuffix(strings.TrimPrefix(source.String(), prefix), ")")
	tokens, literals, err := userVisitWriteTokens(legacy.TextFromString(raw))
	if err != nil || len(literals) != 0 {
		return "", linkReturnStoragePending("class SELECT literal")
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}}
	n, err := linkReturnNumber(&p)
	if err != nil || p.pos != len(tokens) {
		return "", linkReturnStoragePending("class SELECT integer/expression")
	}
	return n, nil
}

func (c *WAPBLLConnection) QueryWAPLinkReturnClass(ctx context.Context, command int32, source legacy.Text) (*auth.WAPCounterDataset, error) {
	if c == nil || c.CommandDB == nil {
		return nil, linkReturnStoragePending("saved SELECT pool")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	id, err := planLinkReturnClass(command, source)
	if err != nil {
		return nil, err
	}
	// TOP 1 has no sort. The witnessed unique link id and class PK make its
	// result deterministic; do not invent a winner for a duplicate-id schema.
	for _, table := range []string{"wap_link", "class"} {
		var name, ddl string
		if err := conn.QueryRowContext(ctx, "SHOW CREATE TABLE `"+table+"`").Scan(&name, &ddl); err != nil {
			return nil, err
		}
		proven := table == "wap_link" && linkAddDDLProven(ddl) || table == "class" && linkReturnClassDDLProven(ddl)
		if name != table || !proven {
			return nil, linkReturnStoragePending("unique link/class mapped DDL")
		}
	}
	rows, err := conn.QueryContext(ctx, linkReturnClassSQL, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !slices.Equal(names, []string{"classid", "smallimg"}) {
		return nil, linkReturnStoragePending("class projection")
	}
	types, err := rows.ColumnTypes()
	if err != nil {
		return nil, err
	}
	if len(types) != 2 || types[0].DatabaseTypeName() != "BIGINT" || types[1].DatabaseTypeName() != "TEXT" {
		return nil, linkReturnStoragePending("class BIGINT/NTEXT types")
	}
	for i, typ := range types {
		nullable, known := typ.Nullable()
		if !known || nullable != (i == 1) {
			return nil, linkReturnStoragePending("class PK/nullable NTEXT metadata")
		}
	}
	var result []*auth.WAPCounterRow
	for rows.Next() {
		var id sql.NullInt64
		var text sql.NullString
		if err := rows.Scan(&id, &text); err != nil {
			return nil, err
		}
		if len(result) != 0 || !id.Valid || text.Valid && !utf8.ValidString(text.String) {
			return nil, linkReturnStoragePending("unique nonnull class/UTF16 text")
		}
		var cell any = &auth.WAPCountDBNull{}
		if text.Valid {
			cell = &auth.WAPCountString{Value: legacy.TextFromString(text.String)}
		}
		result = append(result, &auth.WAPCounterRow{Cells: map[string]any{"classid": &auth.WAPCountInt64{Value: id.Int64}, "smallimg": cell}})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return auth.NewWAPCounterDataset(result), nil
}
