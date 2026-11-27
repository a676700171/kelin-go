package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Candidate only: the HTTP payment binding remains pending until the complete
// membership user/order chain has its own native and MySQL acceptance.
func planWAPToGroupBuyWrite(source legacy.Text) (userVisitWritePlan, error) {
	if isWAPBookViewPurchaseOrderWrite(source) {
		return planWAPBookViewPurchaseOrderWrite(source)
	}
	clean := wapBookViewPurchaseOrderUncomment(source)
	comment := len(clean) != len(source)
	tokens, literals, err := userVisitWriteTokens(clean)
	if err != nil {
		return userVisitWritePlan{}, err
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}
	if !p.take("update") || p.ident() != "user" || !p.take("set") || p.ident() != "rmb" || !p.take("=") || p.ident() != "rmb" {
		return userVisitWritePlan{}, userVisitStoragePending("membership original RMB assignment")
	}
	// A negative raw price yields RMB--price and comments out every remaining
	// assignment and WHERE on that line. Preserve the resulting all-row no-op.
	if p.pos == len(tokens) && comment {
		return userVisitWritePlan{table: "user", query: "UPDATE `user` SET `RMB`=`RMB`"}, nil
	}
	if !p.take("-") {
		return userVisitWritePlan{}, userVisitStoragePending("membership subtraction")
	}
	amount, err := chargeMoneyInteger(&p)
	if err != nil {
		return userVisitWritePlan{}, err
	}
	if !p.take(",") || p.ident() != "sessiontimeout" || !p.take("=") {
		return userVisitWritePlan{}, userVisitStoragePending("membership identity assignment")
	}
	identity, err := chargeMoneyInteger(&p)
	if err != nil {
		return userVisitWritePlan{}, err
	}
	if !p.take(",") || p.ident() != "endtime" || !p.take("=") {
		return userVisitWritePlan{}, userVisitStoragePending("membership expiry assignment")
	}
	rawDate, err := p.literalWithByteLimit(8000)
	if err != nil {
		return userVisitWritePlan{}, err
	}
	date, err := legacy.ParseCLRVisitGeneralDateZhCN(legacy.TextFromString(rawDate))
	if err != nil {
		return userVisitWritePlan{}, userVisitStoragePending("membership canonical CLR general date SQL conversion")
	}
	civil := time.Unix(date.Ticks/10000000-62135596800, 0).UTC()
	if civil.Year() < 1753 {
		// Do not invent an eager SQL range error: evaluation can depend on the
		// matched rows and original session. Native assignment proof is due.
		return userVisitWritePlan{}, userVisitStoragePending("membership expiry outside original SQL DATETIME range")
	}
	if !p.take("where") || p.ident() != "siteid" || !p.take("=") {
		return userVisitWritePlan{}, userVisitStoragePending("membership original site predicate")
	}
	site, err := chargeMoneyInteger(&p)
	if err != nil {
		return userVisitWritePlan{}, err
	}
	if !p.take("and") || p.ident() != "userid" || !p.take("=") {
		return userVisitWritePlan{}, userVisitStoragePending("membership original user predicate")
	}
	user, err := chargeMoneyInteger(&p)
	if err != nil {
		return userVisitWritePlan{}, err
	}
	if p.pos != len(tokens) {
		return userVisitWritePlan{}, userVisitStoragePending("membership trailing expression/batch")
	}
	expression := "`RMB`-CAST(? AS DECIMAL(38,0))"
	assignment := "CASE WHEN " + expression + " BETWEEN " + wapBookViewPurchaseRMBMin + " AND " + wapBookViewPurchaseRMBMax + " THEN " + expression + " ELSE 1000000000000000 END"
	return userVisitWritePlan{table: "user", query: "UPDATE `user` SET `RMB`=" + assignment + ",`SessionTimeout`=CAST(? AS DECIMAL(38,0)),`endTime`=CAST(? AS DATETIME) WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0))",
		args: []any{amount, amount, identity, civil.Format("2006-01-02 15:04:05"), site, user}}, nil
}

// This UPDATE assigns a literal DATETIME and never reads a database clock.
// Reuse full user metadata validation without Visit's SMALLDATETIME clock gate.
func guardWAPToGroupBuyUserWrite(ctx context.Context, conn *sql.Conn) error {
	var mode, zone, clock, client, connection, results, catalog, roles string
	var auto int
	if err := conn.QueryRowContext(ctx, "SELECT @@session.sql_mode,@@session.time_zone,@@session.autocommit,CURRENT_TIMESTAMP(6),@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE()").Scan(&mode, &zone, &auto, &clock, &client, &connection, &results, &catalog, &roles); err != nil {
		return err
	}
	strict := false
	for _, value := range strings.Split(mode, ",") {
		strict = strict || value == "STRICT_ALL_TABLES" || value == "STRICT_TRANS_TABLES"
	}
	if !strict || zone != "+08:00" || auto != 1 || client != "utf8mb4" || connection != "utf8mb4" || results != "utf8mb4" || roles != "NONE" {
		return userVisitStoragePending("membership strict/autocommit/Shanghai/charset session")
	}
	if err := guardWAPWriteTableMetadata(ctx, conn, "user", userVisitWriteDDLProven, catalog); err != nil {
		return err
	}
	return guardWAPBookViewPurchaseRMBWrite(ctx, conn)
}

func (c *WAPBLLConnection) executeWAPToGroupBuyCandidate(ctx context.Context, source legacy.Text) (int32, error) {
	if c == nil || c.CommandDB == nil {
		return 0, userVisitStoragePending("membership saved MainBll command pool")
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
		return 0, userVisitStoragePending("membership CLIENT_FOUND_ROWS proof")
	}
	plan, err := planWAPToGroupBuyWrite(source)
	if err != nil {
		return 0, err
	}
	if plan.insert {
		err = guardWAPBookViewPurchaseOrderWrite(ctx, conn)
		if err == nil {
			err = guardWAPVisitInsertIdentity(ctx, conn)
		}
	} else {
		err = guardWAPToGroupBuyUserWrite(ctx, conn)
	}
	if err != nil {
		return 0, err
	}
	result, err := conn.ExecContext(ctx, plan.query, plan.args...)
	if err != nil {
		var native *mysql.MySQLError
		if errors.As(err, &native) {
			if !plan.insert && native.Number == 1264 && wapBookViewPurchaseRMBOverflowMessage(native.Message) {
				return 0, &WAPBookViewPurchaseRMBOverflow{Cause: err}
			}
			if plan.insert {
				return 0, wapBookViewPurchaseInsertIdentityFailure(plan.table, err)
			}
		}
		return 0, err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	if count < 0 || count > 2147483647 {
		return 0, userVisitStoragePending("membership ExecuteQuery Int32 result")
	}
	return int32(count), nil
}

// UpdateSQLToGroupBuyCandidate executes one original statement on its saved DAL.
// It is intentionally not bound to HTTP while storage acceptance is incomplete.
func (b *WAPUserBLL) UpdateSQLToGroupBuyCandidate(ctx context.Context, source legacy.Text) (int64, error) {
	if b == nil {
		return 0, legacy.ErrCLRNullString
	}
	return auth.UpdateSQLWAPUserBLL(&auth.WAPUserVisitBLLReference{DAL: b.dal}, source, auth.WAPUserVisitBLLSteps{UpdateSQL: func(saved any, source legacy.Text) (int64, error) {
		dal, ok := saved.(*wapUserDAL)
		if !ok {
			return 0, userVisitStoragePending("membership saved DAL receiver")
		}
		if dal == nil {
			return 0, legacy.ErrCLRNullString
		}
		return auth.UpdateSQLWAPUserDAL(source, auth.WAPUserVisitDALSteps{
			Connection: func() (any, error) { return dal.connection, nil },
			ExecuteQuery: func(owner any, sql legacy.Text) (int32, error) {
				connection, ok := owner.(*WAPBLLConnection)
				if !ok {
					return 0, userVisitStoragePending("membership saved connection")
				}
				return connection.executeWAPToGroupBuyCandidate(ctx, sql)
			},
		})
	}})
}
