package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrWAPUserPersonalWritePending = errors.New("original personal user UPDATE storage is pending")

func personalWritePending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPUserPersonalWritePending, name)
}

type wapUserPersonalPlan struct {
	query       string
	args        []any
	packetBytes int64
}

var wapUserPersonalNames = strings.Split("sex,age,shenggao,tizhong,xingzuo,aihao,fenfuo,zhiye,city,mobile,email,remark,userid", ",")

// Preserve the DAL's thirteen parameter assignments before Connection.Open.
func snapshotWAPUserPersonal(m *auth.WAPUserModel) ([]any, error) {
	if m == nil {
		return nil, legacy.ErrCLRNullString
	}
	return []any{m.Sex, m.Age, m.ShengGao, m.TiZhong, m.XingZuo, m.AiHao, m.FenFuo, m.ZhiYe, m.City, m.Mobile, m.Email, m.Remark, m.UserID}, nil
}

func planWAPUserPersonal(values []any) (wapUserPersonalPlan, error) {
	if len(values) != 13 {
		return wapUserPersonalPlan{}, personalWritePending("original thirteen parameter slots")
	}
	p := wapUserPersonalPlan{packetBytes: 4096, args: make([]any, 13)}
	limits := []int{0, 0, 20, 20, 20, 100, 10, 30, 50, 15, 50, 50, 0}
	for i, v := range values {
		if i == 0 || i == 1 || i == 12 {
			n, ok := v.(int64)
			if !ok {
				return wapUserPersonalPlan{}, personalWritePending("SmallInt/BigInt parameter type")
			}
			if i != 12 && (n < math.MinInt16 || n > math.MaxInt16) {
				return wapUserPersonalPlan{}, personalWritePending("SmallInt provider overflow")
			}
			p.args[i] = n
			continue
		}
		text, ok := v.(legacy.Text)
		if !ok {
			return wapUserPersonalPlan{}, personalWritePending("NVARCHAR parameter type")
		}
		if text == nil {
			continue
		}
		if !replyAddWellFormed(text) || len(text) > limits[i] {
			return wapUserPersonalPlan{}, personalWritePending("original NVARCHAR column length/surrogate native error domain")
		}
		p.args[i] = text.String()
		p.packetBytes += int64(len(text.String()))*2 + 32
	}
	assignments := make([]string, 12)
	for i, name := range wapUserPersonalNames[:12] {
		assignments[i] = "`" + name + "`=?"
	}
	// Original UpdateUser_WAP deliberately has no siteid predicate.
	p.query = "UPDATE `user` SET " + strings.Join(assignments, ",") + " WHERE `userid`=?"
	return p, nil
}

// An independent raw-SQL leaf: do not broaden Visit's accepted SQL grammar.
func planWAPUserPassword(source legacy.Text) (wapUserPersonalPlan, error) {
	tokens, literals, err := userVisitWriteTokens(source)
	if err != nil {
		return wapUserPersonalPlan{}, personalWritePending("password command token domain")
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}
	if !p.take("update") || p.ident() != "user" || !p.take("set") || p.ident() != "password" || !p.take("=") || p.pos >= len(tokens) || tokens[p.pos].kind != "string" {
		return wapUserPersonalPlan{}, personalWritePending("original password command shape")
	}
	if len(literals) != 1 || len(literals[0]) != 16 {
		return wapUserPersonalPlan{}, personalWritePending("original md5 sixteen-character literal")
	}
	for _, c := range literals[0] {
		if !(c >= '0' && c <= '9' || c >= 'A' && c <= 'F') {
			return wapUserPersonalPlan{}, personalWritePending("original md5 uppercase ASCII literal")
		}
	}
	p.pos++
	if !p.take(",") || p.ident() != "sidtimeout" || !p.take("=") || !p.take("null") || !p.take("where") || p.ident() != "siteid" || !p.take("=") {
		return wapUserPersonalPlan{}, personalWritePending("original password null/session predicate")
	}
	site, err := p.number()
	if err != nil {
		return wapUserPersonalPlan{}, personalWritePending("raw siteid numeric literal")
	}
	if !p.take("and") || p.ident() != "userid" || !p.take("=") {
		return wapUserPersonalPlan{}, personalWritePending("original password user predicate")
	}
	user, err := p.number()
	if err != nil || p.pos != len(tokens) {
		return wapUserPersonalPlan{}, personalWritePending("raw userid numeric literal or trailing command")
	}
	return wapUserPersonalPlan{query: "UPDATE `user` SET `password`=?,`sidtimeout`=NULL WHERE `siteid`=" + site + " AND `userid`=" + user, args: []any{literals[0].String()}, packetBytes: 4096}, nil
}

func (b *WAPUserBLL) executePersonal(ctx context.Context, raw bool, build func() (wapUserPersonalPlan, error)) error {
	return b.executePersonalWithGuard(ctx, raw, build, guardWAPUserPersonal)
}

func (b *WAPUserBLL) executePersonalWithGuard(ctx context.Context, raw bool, build func() (wapUserPersonalPlan, error), guard func(context.Context, *sql.Conn, int64) error) error {
	if b == nil || b.dal == nil {
		return legacy.ErrCLRNullString
	}
	c := b.dal.connection
	if c == nil || c.CommandDB == nil {
		return personalWritePending("saved user DAL CommandDB")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	timeout := 120 * time.Second
	if raw {
		timeout = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	p, err := build()
	if err != nil {
		return err
	}
	if raw && !c.userVisitWriteFoundRows {
		return personalWritePending("ExecuteQuery matched-row connector profile")
	}
	// No clock is evaluated by either personal UPDATE; reuse only the profile
	// and full-table/trigger witness, not Visit's timestamp checks.
	if err := guard(ctx, conn, p.packetBytes); err != nil {
		return err
	}
	result, err := conn.ExecContext(ctx, p.query, p.args...)
	if err != nil || !raw {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil || n < math.MinInt32 || n > math.MaxInt32 {
		return personalWritePending("ExecuteQuery Int32 matched-row result")
	}
	return nil
}

func guardWAPUserPersonal(ctx context.Context, conn *sql.Conn, packetBytes int64) error {
	return guardWAPUserPersonalWithDDL(ctx, conn, packetBytes, userVisitWriteDDLProven)
}

func guardWAPUserPersonalWithDDL(ctx context.Context, conn *sql.Conn, packetBytes int64, ddlProven func(string) bool) error {
	var mode, zone, client, connection, results, catalog, roles string
	var auto, packet int64
	if err := conn.QueryRowContext(ctx, bbsUpdateSessionSQL).Scan(&mode, &zone, &auto, &client, &connection, &results, &catalog, &roles, &packet); err != nil {
		return err
	}
	strict := false
	for _, flag := range strings.Split(mode, ",") {
		strict = strict || flag == "STRICT_TRANS_TABLES" || flag == "STRICT_ALL_TABLES"
	}
	if !strict || zone != "+08:00" || auto != 1 || client != "utf8mb4" || connection != "utf8mb4" || results != "utf8mb4" || roles != "NONE" || packetBytes >= packet {
		return personalWritePending("strict/autocommit/UTF8/packet profile")
	}
	if err := guardWAPWriteTableMetadata(ctx, conn, "user", ddlProven, catalog); err != nil {
		if errors.Is(err, auth.ErrWAPUserVisitDALPending) {
			return fmt.Errorf("%w: %w", ErrWAPUserPersonalWritePending, err)
		}
		return err
	}
	return nil
}

func (b *WAPUserBLL) UpdateUserWAP(ctx context.Context, m *auth.WAPUserModel) error {
	values, err := snapshotWAPUserPersonal(m)
	if err != nil {
		return err
	}
	return b.executePersonal(ctx, false, func() (wapUserPersonalPlan, error) { return planWAPUserPersonal(values) })
}

func (b *WAPUserBLL) UpdateSQLPersonalPassword(ctx context.Context, source legacy.Text) error {
	return b.executePersonal(ctx, true, func() (wapUserPersonalPlan, error) { return planWAPUserPassword(source) })
}
