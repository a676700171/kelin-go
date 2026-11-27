package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrWAPDomainStoragePending = errors.New("original DomainName storage compatibility is pending")

func domainStoragePending(stage string) error {
	return fmt.Errorf("%w: %s", ErrWAPDomainStoragePending, stage)
}

type WAPDomainBLL struct {
	ctx        context.Context
	connection *WAPBLLConnection
}

func (r *WAPBLLRuntime) NewDomainBLL(ctx context.Context, instance legacy.Text) (*WAPDomainBLL, error) {
	if r == nil {
		return nil, domainStoragePending("BLL runtime")
	}
	r.domainLast.Store(&instance)
	if r.Resolve == nil {
		return nil, domainStoragePending("saved DAL connection provider")
	}
	c, err := r.Resolve(instance)
	if err != nil {
		return nil, err
	}
	return &WAPDomainBLL{ctx: ctx, connection: c}, nil
}

func (r *WAPBLLRuntime) LastDomainInstance() legacy.Text {
	if r == nil {
		return legacy.Text{}
	}
	if v := r.domainLast.Load(); v != nil {
		return *v
	}
	return legacy.Text{}
}

var domainColumns = strings.Split(auth.WAPAdminDomainColumns, ",")
var domainProjection = "`" + strings.Join(domainColumns, "`,`") + "`"
var domainModelIDQuery = "SELECT " + domainProjection + " FROM `domainname` WHERE `ID`=? LIMIT 1"
var domainModelSiteQuery = "SELECT " + domainProjection + " FROM `domainname` WHERE `ID`<>1 AND `siteid`=? LIMIT 1"

const domainCountAllQuery = "SELECT COUNT(`ID`) FROM `domainname`"
const domainCountSiteQuery = domainCountAllQuery + " WHERE `ID`<>1 AND `siteid`=?"
const domainConflictCandidatesQuery = "SELECT `id`,`domain` FROM `domainname` WHERE `siteid`<>?"

func domainOpen(ctx context.Context, c *WAPBLLConnection) (*sql.Conn, context.Context, context.CancelFunc, error) {
	if c == nil || c.CommandDB == nil {
		return nil, ctx, func() {}, domainStoragePending("saved CommandDB")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return nil, ctx, func() {}, err
	}
	command, cancel := context.WithTimeout(ctx, 120*time.Second)
	return conn, command, cancel, nil
}

func domainSitePredicate(where legacy.Text) (int64, error) {
	tokens, literals, err := userVisitWriteTokensWithSymbols(where, "=<>+-")
	if err != nil || len(literals) != 0 {
		return 0, domainStoragePending("site predicate token domain")
	}
	p := visitSQLParser{tokens: tokens}
	if p.ident() != "id" || !p.take("<") || !p.take(">") || !domainTakeOne(&p) || !p.take("and") || p.ident() != "siteid" || !p.take("=") {
		return 0, domainStoragePending("original id<>1/siteid predicate")
	}
	id, err := p.integer()
	if err != nil || p.pos != len(tokens) {
		return 0, domainStoragePending("SQL site integer literal domain")
	}
	return id, nil
}

func domainTakeOne(p *visitSQLParser) bool {
	if p.pos >= len(p.tokens) || p.tokens[p.pos].kind != "integer" || p.tokens[p.pos].text != "1" {
		return false
	}
	p.pos++
	return true
}

func (b *WAPDomainBLL) queryModel(_ any, command int32, source legacy.Text, parameters []*auth.WAPDomainParameter) (*auth.WAPCountDataset, error) {
	conn, ctx, cancel, err := domainOpen(b.ctx, b.connection)
	defer cancel()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	var query string
	var id int64
	if command != 1 {
		return nil, domainStoragePending("CommandType.Text")
	}
	switch {
	case slices.Equal(source, legacy.TextFromString(auth.WAPDomainModelIDSQL)):
		if len(parameters) != 1 || parameters[0] == nil || parameters[0].Type != 0 || parameters[0].Name.String() != "@HangBiaoShi" {
			return nil, domainStoragePending("typed ID parameter")
		}
		var ok bool
		id, ok = parameters[0].Value.(int64)
		if !ok {
			return nil, domainStoragePending("BigInt parameter value")
		}
		query = domainModelIDQuery
	case strings.HasPrefix(source.String(), auth.WAPDomainModelWhereSQL) && len(parameters) == 0:
		id, err = domainSitePredicate(source[len(legacy.TextFromString(auth.WAPDomainModelWhereSQL)):])
		if err != nil {
			return nil, err
		}
		query = domainModelSiteQuery
	default:
		return nil, domainStoragePending("original GetModel command")
	}
	rows, err := conn.QueryContext(ctx, query, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !slices.Equal(names, domainColumns) {
		return nil, domainStoragePending("full22-column DomainName projection")
	}
	var result []*auth.WAPCountRow
	for rows.Next() {
		values := make([]sql.NullString, len(names))
		dest := make([]any, len(values))
		for i := range dest {
			dest[i] = &values[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		cells := make(map[string]any, len(names))
		for i, name := range names {
			cells[name] = &auth.WAPCountDBNull{}
			if values[i].Valid {
				if !utf8.ValidString(values[i].String) {
					return nil, domainStoragePending("UTF16 storage mapping")
				}
				cells[name] = &auth.WAPCountString{Value: legacy.TextFromString(values[i].String)}
			}
		}
		result = append(result, &auth.WAPCountRow{Cells: cells})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return auth.NewWAPCountDataset(result), nil
}

func (b *WAPDomainBLL) queryCount(_ any, command int32, source legacy.Text) (any, error) {
	conn, ctx, cancel, err := domainOpen(b.ctx, b.connection)
	defer cancel()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if command != 1 {
		return nil, domainStoragePending("count CommandType.Text")
	}
	var query string
	var args []any
	if slices.Equal(source, legacy.TextFromString(auth.WAPDomainCountSQL)) {
		query = domainCountAllQuery
	} else {
		prefix := legacy.TextFromString(auth.WAPDomainCountSQL + " where ")
		if len(source) < len(prefix) || !slices.Equal(source[:len(prefix)], prefix) {
			return nil, domainStoragePending("count SQL shape")
		}
		id, err := domainSitePredicate(source[len(prefix):])
		if err != nil {
			return nil, err
		}
		query, args = domainCountSiteQuery, []any{id}
	}
	var value sql.NullString
	if err := conn.QueryRowContext(ctx, query, args...).Scan(&value); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	if !value.Valid {
		return &auth.WAPCountDBNull{}, nil
	}
	n, err := legacy.ParseInt64(value.String)
	if err != nil || n < 0 || n > math.MaxInt32 {
		// SQL Server COUNT itself overflows before the caller's int.Parse.
		return nil, domainStoragePending("native SQL COUNT Int32 result/overflow domain")
	}
	return &auth.WAPCounterInt32{Value: int32(n)}, nil
}

func (b *WAPDomainBLL) steps() auth.WAPDomainDatasetSteps {
	return auth.WAPDomainDatasetSteps{Connection: func() (any, error) { return b.connection, nil }, ExecuteDataset: b.queryModel, ExecuteScalar: b.queryCount}
}

func (b *WAPDomainBLL) GetModelID(id int64) (*auth.WAPAdminDomainModel, error) {
	if b == nil {
		return nil, legacy.ErrCLRNullString
	}
	return auth.WAPDomainGetModelID(id, b.steps())
}

func (b *WAPDomainBLL) GetModelWhere(where legacy.Text) (*auth.WAPAdminDomainModel, error) {
	if b == nil {
		return nil, legacy.ErrCLRNullString
	}
	return auth.WAPDomainGetModelWhere(where, b.steps())
}

func (b *WAPDomainBLL) GetListCount(where legacy.Text) (int32, error) {
	if b == nil {
		return 0, legacy.ErrCLRNullString
	}
	return auth.WAPDomainGetListCount(where, b.steps())
}

type domainConflictPlan struct {
	site int64
	key  string
}

func planDomainConflict(source legacy.Text) (domainConflictPlan, error) {
	var plan domainConflictPlan
	tokens, literals, err := userVisitWriteTokensWithSymbols(source, "=<>+-")
	if err != nil {
		return plan, domainStoragePending("conflict token/literal syntax")
	}
	p := visitSQLParser{tokens: tokens}
	if !p.take("select") || !p.take("top") || !domainTakeOne(&p) || p.ident() != "id" || !p.take("from") || p.ident() != "domainname" || !p.take("where") || p.ident() != "domain" || !p.take("=") || len(literals) != 1 || p.pos >= len(tokens) || tokens[p.pos].kind != "string" {
		return plan, domainStoragePending("original conflict SELECT")
	}
	p.pos++
	if !p.take("and") || p.ident() != "siteid" || !p.take("<") || !p.take(">") {
		return plan, domainStoragePending("conflict site exclusion")
	}
	plan.site, err = p.integer()
	if err != nil || p.pos != len(tokens) {
		return plan, domainStoragePending("conflict site SQL integer")
	}
	literal, err := legacy.SQLVarCharCP936(literals[0])
	if err != nil {
		return plan, domainStoragePending("non-N domain literal CP936")
	}
	plan.key, err = wapVuserComparisonKey(literal.String())
	if err != nil {
		return plan, domainStoragePending("domain comparison outside witnessed CI_AS alphabet")
	}
	return plan, nil
}

func (c *WAPBLLConnection) QueryWAPDomainConflict(ctx context.Context, command int32, source legacy.Text) (*auth.WAPCountDataset, error) {
	conn, ctx, cancel, err := domainOpen(ctx, c)
	defer cancel()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if command != 1 {
		return nil, domainStoragePending("conflict CommandType.Text")
	}
	plan, err := planDomainConflict(source)
	if err != nil {
		return nil, err
	}
	// The boolean observes existence, not the unordered TOP1 winning ID.
	// MySQL's binary domain collation must not decide source CI_AS equality.
	rows, err := conn.QueryContext(ctx, domainConflictCandidatesQuery, plan.site)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !slices.Equal(names, []string{"id", "domain"}) {
		return nil, domainStoragePending("conflict candidate projection")
	}
	type candidate struct{ id, domain sql.NullString }
	var values []candidate
	for rows.Next() {
		var v candidate
		if err := rows.Scan(&v.id, &v.domain); err != nil {
			return nil, err
		}
		values = append(values, v)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	var unresolved error
	for _, v := range values {
		if !v.domain.Valid {
			continue
		}
		key, err := wapVuserComparisonKey(v.domain.String)
		if err != nil {
			unresolved = domainStoragePending("stored domain outside witnessed CI_AS alphabet")
			continue
		}
		if key == plan.key {
			var id any = &auth.WAPCountDBNull{}
			if v.id.Valid {
				id = &auth.WAPCountString{Value: legacy.TextFromString(v.id.String)}
			}
			return auth.NewWAPCountDataset([]*auth.WAPCountRow{{Cells: map[string]any{"id": id}}}), nil
		}
	}
	if unresolved != nil {
		return nil, unresolved
	}
	return auth.NewWAPCountDataset(nil), nil
}
