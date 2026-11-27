package repository

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/legacy"
)

func planLinkViewWrite(source legacy.Text) (userVisitWritePlan, error) {
	tokens, literals, err := userVisitWriteTokens(source)
	if err != nil {
		return userVisitWritePlan{}, linkStoragePending("View UPDATE token domain")
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}
	if !p.take("update") {
		return userVisitWritePlan{}, linkStoragePending("View UPDATE shape")
	}
	table := p.ident()
	if table == "wap_link" {
		if !p.take("set") {
			return userVisitWritePlan{}, linkStoragePending("View SET")
		}
		field := p.ident()
		if (field != "book_click" && field != "smalltype") || !p.take("=") || p.ident() != field || !p.take("+") || !linkListTakeInteger(&p, "1") || !p.take("where") || p.ident() != "id" || !p.take("=") {
			return userVisitWritePlan{}, linkStoragePending("View id-only counter")
		}
		id, err := linkReturnNumber(&p)
		if err != nil || p.pos != len(tokens) {
			return userVisitWritePlan{}, linkStoragePending("View counter trailing expression")
		}
		return userVisitWritePlan{table: table, query: "UPDATE `wap_link` SET `" + field + "`=CAST(`" + field + "` AS DECIMAL(38,0))+1 WHERE `id`=CAST(? AS DECIMAL(38,0))", args: []any{id}}, nil
	}
	if table != "fcount" || !p.take("set") || p.ident() != "submoneyflag" || !p.take("=") {
		return userVisitWritePlan{}, linkStoragePending("View flag assignment")
	}
	flag, err := p.literalWithByteLimit(0)
	if err != nil || !p.take("where") || p.ident() != "fip" || !p.take("=") {
		return userVisitWritePlan{}, linkStoragePending("View flag non-N literal")
	}
	ip, err := p.literal()
	if err != nil {
		return userVisitWritePlan{}, err
	}
	key, err := userVisitIPKey(legacy.TextFromString(ip))
	if err != nil {
		return userVisitWritePlan{}, err
	}
	args := []any{flag}
	for _, field := range []string{"fuserid", "userid"} {
		if !p.take("and") || p.ident() != field || !p.take("=") {
			return userVisitWritePlan{}, linkStoragePending("View flag predicates")
		}
		n, err := linkReturnNumber(&p)
		if err != nil {
			return userVisitWritePlan{}, err
		}
		args = append(args, n)
	}
	if p.pos != len(tokens) {
		return userVisitWritePlan{}, linkStoragePending("View flag trailing expression")
	}
	// Only reuse the witnessed atomic fip SQL; the closed parser is not widened.
	template, err := planFcountPasswordFlagWrite(legacy.TextFromString("update [fcount] set SubMoneyFlag='' where fip='' and fuserid=0 and userid=0"))
	if err != nil {
		return userVisitWritePlan{}, err
	}
	return userVisitWritePlan{table: "fcount", query: template.query, args: append(args, key)}, nil
}

const linkViewWriteSessionSQL = "SELECT @@session.sql_mode,@@session.time_zone,@@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE(),@@session.max_allowed_packet"

func guardLinkViewWrite(ctx context.Context, conn *sql.Conn, plan userVisitWritePlan) error {
	var mode, zone, client, encoding, results, catalog, roles string
	var auto, packet int64
	if err := conn.QueryRowContext(ctx, linkViewWriteSessionSQL).Scan(&mode, &zone, &auto, &client, &encoding, &results, &catalog, &roles, &packet); err != nil {
		return err
	}
	strict := false
	for _, flag := range strings.Split(mode, ",") {
		strict = strict || flag == "STRICT_TRANS_TABLES" || flag == "STRICT_ALL_TABLES"
	}
	bytes := int64(4096)
	for _, value := range plan.args {
		if s, ok := value.(string); ok {
			bytes += int64(len(s))*2 + 32
		}
	}
	if !strict || zone != "+08:00" || auto != 1 || client != "utf8mb4" || encoding != "utf8mb4" || results != "utf8mb4" || roles != "NONE" || bytes >= packet {
		return linkStoragePending("View write session/packet")
	}
	proof := linkAddDDLProven
	if plan.table == "fcount" {
		proof = visitCommandDDLProven(plan)
	}
	return guardWAPWriteTableMetadata(ctx, conn, plan.table, proof, catalog)
}

// MainBll calls have separate leases/autocommit commits and never refresh the
// old flag between writes. A later error cannot undo an earlier statement.
func (c *WAPBLLConnection) ExecuteWAPLinkViewQuery(ctx context.Context, source legacy.Text) (int64, error) {
	if c == nil || c.CommandDB == nil {
		return 0, linkStoragePending("View saved command pool")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	plan, err := planLinkViewWrite(source)
	if err != nil {
		return 0, err
	}
	if !c.userVisitWriteFoundRows {
		return 0, linkStoragePending("View CLIENT_FOUND_ROWS")
	}
	if err := guardLinkViewWrite(ctx, conn, plan); err != nil {
		return 0, err
	}
	result, err := conn.ExecContext(ctx, plan.query, plan.args...)
	if err != nil {
		var native *mysql.MySQLError
		if errors.As(err, &native) && native.Number == 3141 && plan.table == "fcount" {
			return 0, linkStoragePending("View atomic fip comparison")
		}
		return 0, err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	if n < 0 || n > math.MaxInt32 {
		return 0, linkStoragePending("View ExecuteNonQuery Int32")
	}
	return n, nil
}

func (b *WAPUserBLL) UpdateSQLLinkView(ctx context.Context, source legacy.Text) (int64, error) {
	if b == nil {
		return 0, legacy.ErrCLRNullString
	}
	if b.dal == nil {
		return 0, legacy.ErrCLRNullString
	}
	return b.dal.connection.ExecuteWAPLinkViewQuery(ctx, source)
}
