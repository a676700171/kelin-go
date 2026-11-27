package repository

// Original monthly-interest commands: admitted before the first independent write.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func myBankCandidatePending(reason string) error {
	return fmt.Errorf("%w: %s", auth.ErrWAPMyBankPending, reason)
}

// This admission runs before the first original business command. Existing
// metadata guards prove trigger visibility, not INSERT/UPDATE privileges.
func (b *WAPUserBLL) CheckWAPMyBankCandidateProfile(ctx context.Context) error {
	if b == nil || b.dal == nil {
		return legacy.ErrCLRNullString
	}
	c := b.dal.connection
	if c == nil || c.CommandDB == nil || !c.userVisitWriteFoundRows {
		return myBankCandidatePending("saved monthly admission owner / CLIENT_FOUND_ROWS")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := guardWAPChargeBanklogWrite(ctx, conn); err != nil {
		return err
	}
	if err := checkMyBankCandidatePrivilege(ctx, conn, "wap_banklog", "INSERT"); err != nil {
		return err
	}
	if err := guardWAPVisitWrite(ctx, conn, "wap_message", wapBookReplyMessageDDLProven); err != nil {
		return err
	}
	if err := checkMyBankCandidatePrivilege(ctx, conn, "wap_message", "INSERT"); err != nil {
		return err
	}
	if err := guardWAPVisitInsertIdentity(ctx, conn); err != nil {
		return err
	}
	if err := guardUserVisitWrite(ctx, conn); err != nil {
		return err
	}
	return checkMyBankCandidatePrivilege(ctx, conn, "user", "UPDATE")
}

func myBankCandidateHasPrivilege(catalog, table, privilege string, grants []string) (bool, error) {
	direct, _, err := myBankCandidatePrivilegeScopes(catalog, table, privilege, grants)
	return direct, err
}

// An escaped database-wide scope needs partial_revokes=0 on the same held
// connection. Never interpret table scopes as patterns or glob other grants.
func myBankCandidatePrivilegeScopes(catalog, table, privilege string, grants []string) (direct, escaped bool, err error) {
	if catalog == "" || table != "user" && table != "wap_banklog" && table != "wap_message" || privilege != "INSERT" && privilege != "UPDATE" {
		return false, false, myBankCandidatePending("monthly privilege scope")
	}
	quotedCatalog := "`" + strings.ReplaceAll(catalog, "`", "``") + "`"
	directDatabaseScope := !strings.Contains(catalog, "\\")
	escapedCatalog := strings.NewReplacer("\\", "\\\\", "_", "\\_", "%", "\\%").Replace(catalog)
	escapedScope := "`" + strings.ReplaceAll(escapedCatalog, "`", "``") + "`.*"
	for _, grant := range grants {
		if strings.HasPrefix(grant, "REVOKE ") {
			return false, false, myBankCandidatePending("monthly partial revoke")
		}
		permissions, target, ok := strings.Cut(grant, " ON ")
		if !ok || !strings.HasPrefix(permissions, "GRANT ") {
			continue
		}
		scope, _, ok := strings.Cut(target, " TO ")
		if !ok {
			continue
		}
		allowed := false
		for _, value := range strings.Split(strings.TrimPrefix(permissions, "GRANT "), ",") {
			value = strings.TrimSpace(value)
			allowed = allowed || value == privilege || value == "ALL PRIVILEGES"
		}
		if scope == "*.*" || directDatabaseScope && scope == quotedCatalog+".*" || scope == quotedCatalog+".`"+table+"`" {
			direct = direct || allowed
		}
		if scope == escapedScope {
			escaped = escaped || allowed
		}
	}
	return direct, escaped, nil
}

func checkMyBankCandidatePrivilege(ctx context.Context, conn *sql.Conn, table, privilege string) error {
	var catalog string
	if err := conn.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&catalog); err != nil {
		return err
	}
	rows, err := conn.QueryContext(ctx, "SHOW GRANTS")
	if err != nil {
		return err
	}
	defer rows.Close()
	var grants []string
	for rows.Next() {
		var grant string
		if err := rows.Scan(&grant); err != nil {
			return err
		}
		grants = append(grants, grant)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	allowed, escaped, err := myBankCandidatePrivilegeScopes(catalog, table, privilege, grants)
	if err != nil {
		return err
	}
	if !allowed && escaped {
		var partialRevokes int
		if err := conn.QueryRowContext(ctx, "SELECT @@global.partial_revokes").Scan(&partialRevokes); err != nil {
			return err
		}
		allowed = partialRevokes == 0
	}
	if !allowed {
		return myBankCandidatePending("existing " + privilege + " on " + table)
	}
	return nil
}

func planWAPMyBankWriteCandidate(source legacy.Text) (userVisitWritePlan, error) {
	if isWAPChargeBanklogWrite(source) {
		plan, err := planWAPChargeBanklogWrite(source)
		if err != nil {
			return userVisitWritePlan{}, err
		}
		if len(plan.args) != 4 || plan.args[3] != "0" {
			return userVisitWritePlan{}, myBankCandidatePending("original monthly banklog zero money")
		}
		return plan, nil
	}
	tokens, literals, err := chargeBanklogSQLTokens(source)
	if err != nil {
		return userVisitWritePlan{}, err
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}
	var plan userVisitWritePlan
	if p.take("update") {
		plan, err = planWAPMyBankUserCandidate(&p)
	} else if p.take("insert") {
		plan, err = planWAPMyBankMessageCandidate(&p)
	} else {
		err = myBankCandidatePending("original monthly statement kind")
	}
	if err != nil {
		return userVisitWritePlan{}, err
	}
	if p.pos != len(tokens) {
		return userVisitWritePlan{}, myBankCandidatePending("monthly trailing expression/batch")
	}
	return plan, nil
}

func planWAPMyBankUserCandidate(p *userVisitWriteParser) (userVisitWritePlan, error) {
	if p.ident() != "user" || !p.take("set") || p.ident() != "mybankmoney" || !p.take("=") {
		return userVisitWritePlan{}, myBankCandidatePending("monthly balance assignment")
	}
	balance, err := chargeMoneyInteger(p)
	if err != nil || !p.take(",") || p.ident() != "mybanktime" || !p.take("=") || !p.take("getdate") || !p.take("(") || !p.take(")") || !p.take("-") {
		return userVisitWritePlan{}, myBankCandidatePending("monthly original GETDATE subtraction")
	}
	remainder, err := chargeMoneyInteger(p)
	if err != nil {
		return userVisitWritePlan{}, err
	}
	days, err := strconv.ParseInt(remainder, 10, 64)
	if err != nil || days < 0 || days >= 30 || !p.take("where") || p.ident() != "siteid" || !p.take("=") {
		return userVisitWritePlan{}, myBankCandidatePending("monthly remainder/site predicate")
	}
	site, err := chargeMoneyInteger(p)
	if err != nil || !p.take("and") || p.ident() != "userid" || !p.take("=") {
		return userVisitWritePlan{}, myBankCandidatePending("monthly user predicate")
	}
	user, err := chargeMoneyInteger(p)
	if err != nil {
		return userVisitWritePlan{}, err
	}
	// Auth already performed unchecked Int64 arithmetic. Store that literal;
	// round GETDATE to original DATETIME before subtracting the whole days.
	clock := visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)")
	query := "UPDATE `user` SET `myBankMoney`=CAST(? AS DECIMAL(38,0)),`myBankTime`=TIMESTAMPADD(DAY,-CAST(? AS SIGNED)," + clock + ") WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0))"
	return userVisitWritePlan{table: "user", query: query, args: []any{balance, remainder, site, user}}, nil
}

func planWAPMyBankMessageCandidate(p *userVisitWriteParser) (userVisitWritePlan, error) {
	if !p.take("into") || p.ident() != "wap_message" || !p.take("(") {
		return userVisitWritePlan{}, myBankCandidatePending("monthly system message table")
	}
	columns := []string{"siteid", "userid", "nickname", "title", "content", "touserid", "issystem"}
	for i, column := range columns {
		if i > 0 && !p.take(",") || p.ident() != column {
			return userVisitWritePlan{}, myBankCandidatePending("monthly message column order")
		}
	}
	if !p.take(")") || !p.take("values") || !p.take("(") {
		return userVisitWritePlan{}, myBankCandidatePending("monthly message VALUES shape")
	}
	var args []any
	values := make([]string, len(columns))
	for i, column := range columns {
		if i > 0 && !p.take(",") {
			return userVisitWritePlan{}, myBankCandidatePending("monthly message value order")
		}
		if column == "nickname" || column == "title" || column == "content" {
			var text string
			var err error
			if column == "nickname" {
				text, err = chargeBanklogLiteral(p, column, 50)
			} else {
				text, err = p.literalWithByteLimit(8000)
			}
			if err != nil {
				return userVisitWritePlan{}, err
			}
			values[i] = "?"
			args = append(args, text)
			continue
		}
		number, err := chargeMoneyInteger(p)
		if err != nil || column == "issystem" && number != "1" {
			return userVisitWritePlan{}, myBankCandidatePending("monthly system message numeric domain")
		}
		values[i] = "CAST(? AS DECIMAL(38,0))"
		args = append(args, number)
	}
	if !p.take(")") || args[0] != args[1] {
		return userVisitWritePlan{}, myBankCandidatePending("monthly message site sender/final parenthesis")
	}
	query := "INSERT INTO `wap_message` (`" + strings.Join(columns, "`,`") + "`,`addtime`) VALUES(" + strings.Join(values, ",") + "," + visitSmallClockSQL("CURRENT_TIMESTAMP(6)") + ")"
	return userVisitWritePlan{table: "wap_message", insert: true, query: query, args: args}, nil
}

func (c *WAPBLLConnection) ExecuteWAPMyBankCandidateQuery(ctx context.Context, source legacy.Text) (int32, error) {
	if c == nil || c.CommandDB == nil {
		return 0, myBankCandidatePending("saved monthly MainBLL command pool")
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
		return 0, myBankCandidatePending("monthly CLIENT_FOUND_ROWS proof")
	}
	plan, err := planWAPMyBankWriteCandidate(source)
	if err != nil {
		return 0, err
	}
	switch plan.table {
	case "user":
		// Reuse the full mapped user/grant guard conservatively. Its current
		// 1900..2079 clock domain is narrower than DATETIME, never broader.
		err = guardUserVisitWrite(ctx, conn)
	case "wap_banklog":
		err = guardWAPChargeBanklogWrite(ctx, conn)
	case "wap_message":
		err = guardWAPVisitWrite(ctx, conn, "wap_message", wapBookReplyMessageDDLProven)
	default:
		err = myBankCandidatePending("monthly table profile")
	}
	if err != nil {
		return 0, err
	}
	privilege := "UPDATE"
	if plan.insert {
		privilege = "INSERT"
	}
	if err := checkMyBankCandidatePrivilege(ctx, conn, plan.table, privilege); err != nil {
		return 0, err
	}
	if plan.insert {
		if err := guardWAPVisitInsertIdentity(ctx, conn); err != nil {
			return 0, err
		}
	}
	result, err := conn.ExecContext(ctx, plan.query, plan.args...)
	if err != nil {
		var native *mysql.MySQLError
		if plan.insert && errors.As(err, &native) && (native.Number == 1264 || native.Number == 1406 || native.Number == 1048 || native.Number == 1062) {
			return 0, myBankCandidatePending("monthly failed INSERT identity allocation")
		}
		return 0, err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	if count < 0 || count > 2147483647 {
		return 0, myBankCandidatePending("monthly ExecuteQuery Int32 row count")
	}
	return int32(count), nil
}

// Each original command preserves the same frame.BLL's saved DAL, opens its
// own lease, and completes independently. There is no encompassing transaction.
func (b *WAPUserBLL) UpdateWAPMyBankSQLCandidate(ctx context.Context, source legacy.Text) (int64, error) {
	if b == nil {
		return 0, legacy.ErrCLRNullString
	}
	return auth.UpdateSQLWAPUserBLL(&auth.WAPUserVisitBLLReference{DAL: b.dal}, source, auth.WAPUserVisitBLLSteps{UpdateSQL: func(saved any, source legacy.Text) (int64, error) {
		dal, ok := saved.(*wapUserDAL)
		if !ok {
			return 0, myBankCandidatePending("saved monthly MainBLL DAL receiver")
		}
		if dal == nil {
			return 0, legacy.ErrCLRNullString
		}
		return auth.UpdateSQLWAPUserDAL(source, auth.WAPUserVisitDALSteps{
			Connection: func() (any, error) { return dal.connection, nil },
			ExecuteQuery: func(owner any, source legacy.Text) (int32, error) {
				connection, ok := owner.(*WAPBLLConnection)
				if !ok {
					return 0, myBankCandidatePending("saved monthly MainBLL DAL connection")
				}
				return connection.ExecuteWAPMyBankCandidateQuery(ctx, source)
			},
		})
	}})
}
