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
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

var ErrWAPFavoritesStoragePending = errors.New("original favorites storage adapter pending")

func favoritesStoragePending(stage string) error {
	return fmt.Errorf("%w: %s", ErrWAPFavoritesStoragePending, stage)
}

type WAPFavoritesParameterError struct {
	Parameter string
	Cause     error
}

func (e *WAPFavoritesParameterError) Error() string {
	return "original favorites parameter conversion failed at " + e.Parameter
}
func (e *WAPFavoritesParameterError) Unwrap() error { return e.Cause }

type WAPFavoritesSQLError struct{ Number int }

func (e *WAPFavoritesSQLError) Error() string {
	return fmt.Sprintf("original favorites SQL error %d", e.Number)
}

type wapFavoritesDAL struct {
	connection *WAPBLLConnection
	ctx        context.Context
	subject    bool
}

type WAPFavoriteDetailBLL struct{ dal *wapFavoritesDAL }
type WAPFavoriteSubjectBLL struct{ dal *wapFavoritesDAL }

func (r *WAPBLLRuntime) LastFavoriteDetailInstance() legacy.Text {
	if r != nil {
		if v := r.favoriteDetailLast.Load(); v != nil {
			return *v
		}
	}
	return legacy.Text{}
}

func (r *WAPBLLRuntime) LastFavoriteSubjectInstance() legacy.Text {
	if r != nil {
		if v := r.favoriteSubjectLast.Load(); v != nil {
			return *v
		}
	}
	return legacy.Text{}
}

func (r *WAPBLLRuntime) newFavoritesDAL(ctx context.Context, instance legacy.Text, subject bool) (*wapFavoritesDAL, error) {
	if r == nil {
		return nil, favoritesStoragePending("BLL runtime")
	}
	// The two original BLL static fields are independent and assigned before Resolve.
	if subject {
		r.favoriteSubjectLast.Store(&instance)
	} else {
		r.favoriteDetailLast.Store(&instance)
	}
	if r.Resolve == nil {
		return nil, favoritesStoragePending("DAL connection provider")
	}
	c, err := r.Resolve(instance)
	if err != nil {
		return nil, err
	}
	return &wapFavoritesDAL{connection: c, ctx: ctx, subject: subject}, nil
}

func (r *WAPBLLRuntime) NewFavoriteDetailBLL(ctx context.Context, instance legacy.Text) (*WAPFavoriteDetailBLL, error) {
	dal, err := r.newFavoritesDAL(ctx, instance, false)
	if err != nil {
		return nil, err
	}
	return &WAPFavoriteDetailBLL{dal: dal}, nil
}

func (r *WAPBLLRuntime) NewFavoriteSubjectBLL(ctx context.Context, instance legacy.Text) (*WAPFavoriteSubjectBLL, error) {
	dal, err := r.newFavoritesDAL(ctx, instance, true)
	if err != nil {
		return nil, err
	}
	return &WAPFavoriteSubjectBLL{dal: dal}, nil
}

func (d *wapFavoritesDAL) open() (*sql.Conn, context.Context, context.CancelFunc, error) {
	if d == nil {
		return nil, context.Background(), func() {}, legacy.ErrCLRNullString
	}
	if d.connection == nil || d.connection.CommandDB == nil {
		return nil, d.ctx, func() {}, favoritesStoragePending("saved DAL CommandDB")
	}
	conn, err := d.connection.CommandDB.Conn(d.ctx)
	if err != nil {
		return nil, d.ctx, func() {}, err
	}
	ctx, cancel := context.WithTimeout(d.ctx, 120*time.Second)
	return conn, ctx, cancel, nil
}

var favoriteDetailColumns = strings.Split("id,siteid,userid,favtypeid,title,url,adddate,HangBiaoShi", ",")
var favoriteSubjectColumns = strings.Split("id,siteid,userid,subjectname,subjectlognum,ordernum,HangBiaoShi", ",")

const favoriteDetailProjection = "`id`,`siteid`,`userid`,`favtypeid`,`title`,`url`,`adddate`,`HangBiaoShi`"
const favoriteSubjectProjection = "`id`,`siteid`,`userid`,`subjectname`,`subjectlognum`,`ordernum`,`HangBiaoShi`"

func favoritesTable(subject bool) (string, string, []string) {
	if subject {
		return "favsubject", favoriteSubjectProjection, favoriteSubjectColumns
	}
	return "favdetail", favoriteDetailProjection, favoriteDetailColumns
}

// Only numeric predicates can be returned as a MySQL WHERE string. Title LIKE
// is compiled separately and evaluated before Count/TOP, never by MySQL LIKE.
func favoritesWhere(source legacy.Text, subject bool) (string, []any, error) {
	if source == nil {
		return "", nil, favoritesStoragePending("null procedure WHERE")
	}
	tokens, literals, err := userVisitWriteTokensWithSymbols(source, "=+-")
	if err != nil {
		return "", nil, favoritesStoragePending("WHERE token domain")
	}
	if len(tokens) == 0 {
		if strings.Trim(source.String(), " ") == "" {
			return "", nil, nil
		}
		return "", nil, favoritesStoragePending("nonempty procedure WHERE whitespace")
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}
	var terms []string
	var args []any
	for {
		name := p.ident()
		if name == "title" && !subject {
			return "", nil, favoritesStoragePending("title LIKE Chinese_PRC_CI_AS")
		}
		if !slices.Contains([]string{"siteid", "userid", "id"}, name) && (subject || name != "favtypeid") {
			return "", nil, favoritesStoragePending("WHERE numeric column")
		}
		if !p.take("=") {
			return "", nil, favoritesStoragePending("WHERE equality")
		}
		sign := ""
		if p.take("-") {
			sign = "-"
		} else {
			p.take("+")
		}
		if p.pos >= len(tokens) || tokens[p.pos].kind != "integer" {
			return "", nil, favoritesStoragePending("WHERE integer literal")
		}
		number := tokens[p.pos].text
		p.pos++
		for _, c := range number {
			if c < '0' || c > '9' {
				return "", nil, favoritesStoragePending("WHERE integer literal")
			}
		}
		number = strings.TrimLeft(number, "0")
		if number == "" {
			number = "0"
		}
		if len(number) > 38 {
			return "", nil, favoritesStoragePending("WHERE SQL decimal precision")
		}
		terms = append(terms, "`"+name+"`=CAST(? AS DECIMAL(38,0))")
		args = append(args, sign+number)
		if !p.take("and") {
			break
		}
	}
	if p.pos != len(tokens) {
		return "", nil, favoritesStoragePending("complete WHERE")
	}
	return " WHERE " + strings.Join(terms, " AND "), args, nil
}

func (d *wapFavoritesDAL) count(where legacy.Text) (int32, error) {
	if d == nil || where == nil {
		return 0, legacy.ErrCLRNullString
	}
	// Count builds Unicode CommandText, unlike the list procedure's VarChar WHERE.
	if len(where.Trim()) == 0 {
		where = legacy.Text{}
	}
	conn, ctx, cancel, err := d.open()
	defer cancel()
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	plan, err := compileFavoritesPredicate(where, d.subject)
	if err != nil {
		return 0, err
	}
	if len(plan.patterns) != 0 {
		like, err := favoritesPatternMatcher()
		if err != nil {
			return 0, err
		}
		return countFavoritesTitles(ctx, conn, plan, like)
	}
	table, _, _ := favoritesTable(d.subject)
	var count sql.NullString
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM `"+table+"`"+plan.clause, plan.args...).Scan(&count); err != nil {
		return 0, err
	}
	n, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(count.String))
	if err != nil {
		return 0, err
	}
	if n < 0 || n > math.MaxInt32 {
		return 0, &WAPFavoritesSQLError{Number: 8115}
	}
	return int32(n), nil
}

func (b *WAPFavoriteDetailBLL) GetListCount(where legacy.Text) (int32, error) {
	if b == nil {
		return 0, legacy.ErrCLRNullString
	}
	return b.dal.count(where)
}

func (b *WAPFavoriteSubjectBLL) GetListCount(where legacy.Text) (int32, error) {
	if b == nil {
		return 0, legacy.ErrCLRNullString
	}
	return b.dal.count(where)
}

func favoritesVarChar(value legacy.Text, limit int) (legacy.Text, error) {
	if value == nil {
		return nil, favoritesStoragePending("null procedure string")
	}
	wire, err := legacy.EncodeSQLVarCharCP936(value)
	if err != nil || len(wire) > limit {
		return nil, favoritesStoragePending("procedure varchar byte truncation")
	}
	return legacy.SQLVarCharCP936(value)
}

func favoritesListSQL(q auth.WAPFavoritesListQuery, subject bool) (string, []any, error) {
	plan, err := planFavoritesList(q, subject)
	if err != nil {
		return "", nil, err
	}
	if len(plan.predicate.patterns) != 0 {
		return "", nil, favoritesStoragePending("title LIKE requires pre-TOP candidate evaluation")
	}
	return plan.query, plan.args, nil
}

type favoritesListPlan struct {
	query       string
	args        []any
	predicate   favoritesPredicate
	first, last int32
}

func planFavoritesList(q auth.WAPFavoritesListQuery, subject bool) (favoritesListPlan, error) {
	var plan favoritesListPlan
	// Open occurs at the caller before any SqlClient parameter conversion.
	var numbers [3]int32
	for i, value := range []int64{q.TotalCount, q.PageSize, q.PageIndex} {
		if value < math.MinInt32 || value > math.MaxInt32 {
			return plan, &WAPFavoritesParameterError{Parameter: []string{"@TotalCount", "@PageSize", "@PageIndex"}[i], Cause: legacy.ErrCLROverflow}
		}
		numbers[i] = int32(value)
	}
	fields, err := favoritesVarChar(q.Fields, 255)
	if err != nil {
		return plan, err
	}
	order, err := favoritesVarChar(q.OrderField, 255)
	if err != nil {
		return plan, err
	}
	where, err := favoritesProcedureWhere(q.Where)
	if err != nil {
		return plan, err
	}
	field := "id"
	if subject {
		field = "ordernum"
	}
	if fields.String() != "*" || order.String() != field {
		return plan, favoritesStoragePending("procedure projection/order")
	}
	first, last, err := bbsListPageWindow(numbers[0], numbers[1], numbers[2])
	if err != nil {
		var original *WAPBBSListSQLError
		if errors.As(err, &original) {
			return plan, &WAPFavoritesSQLError{Number: int(original.Number)}
		}
		return plan, err
	}
	predicate, err := compileFavoritesPredicate(where, subject)
	if err != nil {
		if !subject {
			if captured := favoritesTruncatedLiteral(q, where); captured != nil {
				return plan, captured
			}
		}
		return plan, err
	}
	forward, reverse := "`"+field+"` ASC,`HangBiaoShi` ASC", "`"+field+"` DESC,`HangBiaoShi` DESC"
	if q.OrderType != 0 {
		forward, reverse = "`"+field+"` DESC,`HangBiaoShi` ASC", "`"+field+"` ASC,`HangBiaoShi` DESC"
	}
	table, projection, _ := favoritesTable(subject)
	plan.predicate, plan.first, plan.last = predicate, first, last
	if len(predicate.patterns) != 0 {
		plan.query = "SELECT " + projection + " FROM `" + table + "`" + predicate.clause + " ORDER BY " + forward
		if first == 0 || last == 0 {
			plan.query += " LIMIT 0"
		}
		plan.args = predicate.args
		return plan, nil
	}
	plan.query = "SELECT * FROM (SELECT * FROM (SELECT " + projection + " FROM `" + table + "`" + predicate.clause + " ORDER BY " + forward + " LIMIT ?) AS `_favorites_first` ORDER BY " + reverse + " LIMIT ?) AS `_favorites_last` ORDER BY " + forward
	plan.args = append(predicate.args, first, last)
	return plan, nil
}

// DataAdapter.Fill finishes (and closes its reader) before any DAL conversion.
func favoritesRows(ctx context.Context, conn *sql.Conn, subject bool, query string, args ...any) ([][]sql.NullString, error) {
	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	_, _, expected := favoritesTable(subject)
	if !slices.Equal(names, expected) {
		return nil, favoritesStoragePending("DAL projection")
	}
	var result [][]sql.NullString
	for rows.Next() {
		cells := make([]sql.NullString, len(names))
		dest := make([]any, len(cells))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		result = append(result, cells)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return result, nil
}

func favoritesCellText(cell sql.NullString) (legacy.Text, error) {
	if !cell.Valid {
		return legacy.Text{}, nil
	}
	if !utf8.ValidString(cell.String) {
		return nil, favoritesStoragePending("UTF16 result mapping")
	}
	return legacy.TextFromString(cell.String), nil
}

func favoritesCellNumber(cell sql.NullString, model bool) (int64, error) {
	value, err := favoritesCellText(cell)
	if err != nil {
		return 0, err
	}
	if model && len(value) == 0 {
		return 0, nil
	}
	return legacy.ParseCLRInt64ZhCN(value)
}

func mapFavoriteDetail(cells []sql.NullString, model bool) (*auth.WAPFavoriteDetail, error) {
	if len(cells) != 8 {
		return nil, favoritesStoragePending("detail row width")
	}
	m := &auth.WAPFavoriteDetail{}
	for i, target := range []*int64{&m.ID, &m.SiteID, &m.UserID, &m.FavoriteTypeID} {
		n, err := favoritesCellNumber(cells[i], model)
		if err != nil {
			return nil, err
		}
		*target = n
	}
	var err error
	if m.Title, err = favoritesCellText(cells[4]); err != nil {
		return nil, err
	}
	if m.URL, err = favoritesCellText(cells[5]); err != nil {
		return nil, err
	}
	date, err := favoritesCellText(cells[6])
	if err != nil {
		return nil, err
	}
	if !model || len(date) != 0 {
		if len(date) == 0 {
			return nil, legacy.ErrCLRFormat
		}
		m.AddDate, err = counterSmallDate(date.String())
		if err != nil {
			return nil, favoritesStoragePending("original SMALLDATETIME result")
		}
	}
	if model {
		if m.HangBiaoShi, err = favoritesCellNumber(cells[7], true); err != nil {
			return nil, err
		}
	}
	return m, nil
}

func mapFavoriteSubject(cells []sql.NullString, model bool) (*auth.WAPFavoriteSubject, error) {
	if len(cells) != 7 {
		return nil, favoritesStoragePending("subject row width")
	}
	m := &auth.WAPFavoriteSubject{}
	for i, target := range []*int64{&m.ID, &m.SiteID, &m.UserID, nil, &m.SubjectLogNum, &m.OrderNum, &m.HangBiaoShi} {
		if i == 6 && !model {
			break
		}
		if target == nil {
			var err error
			if m.SubjectName, err = favoritesCellText(cells[i]); err != nil {
				return nil, err
			}
			continue
		}
		n, err := favoritesCellNumber(cells[i], model)
		if err != nil {
			return nil, err
		}
		*target = n
	}
	return m, nil
}

func (d *wapFavoritesDAL) modelRows(id int64) ([][]sql.NullString, error) {
	conn, ctx, cancel, err := d.open()
	defer cancel()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	table, projection, _ := favoritesTable(d.subject)
	return favoritesRows(ctx, conn, d.subject, "SELECT "+projection+" FROM `"+table+"` WHERE `id`=? LIMIT 1", id)
}

func (b *WAPFavoriteDetailBLL) GetModel(id int64) (*auth.WAPFavoriteDetail, error) {
	if b == nil {
		return nil, legacy.ErrCLRNullString
	}
	rows, err := b.dal.modelRows(id)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return mapFavoriteDetail(rows[0], true)
}

func (b *WAPFavoriteSubjectBLL) GetModel(id int64) (*auth.WAPFavoriteSubject, error) {
	if b == nil {
		return nil, legacy.ErrCLRNullString
	}
	rows, err := b.dal.modelRows(id)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return mapFavoriteSubject(rows[0], true)
}

func (d *wapFavoritesDAL) listRows(q auth.WAPFavoritesListQuery) ([][]sql.NullString, error) {
	conn, ctx, cancel, err := d.open()
	defer cancel()
	if err != nil {
		if _, fill := err.(*auth.WAPFavoritesListSQLFillError); fill {
			return nil, fmt.Errorf("%w: Fill diagnostic received during Open: %w", ErrWAPFavoritesStoragePending, err)
		}
		return nil, err
	}
	defer conn.Close()
	plan, err := planFavoritesList(q, d.subject)
	if err != nil {
		if captured, ok := err.(*auth.WAPFavoritesListSQLFillError); ok {
			id, identityErr := database.LegacyClientConnectionID(conn)
			if identityErr != nil {
				return nil, fmt.Errorf("%w: SQL diagnostic connection identity: %w", ErrWAPFavoritesStoragePending, identityErr)
			}
			captured.ClientConnectionID = id
		}
		return nil, err
	}
	var like favoritesLike
	if len(plan.predicate.patterns) != 0 {
		like, err = favoritesPatternMatcher()
		if err != nil {
			return nil, err
		}
	}
	rows, err := favoritesRows(ctx, conn, d.subject, plan.query, plan.args...)
	if err != nil || len(plan.predicate.patterns) == 0 {
		return rows, err
	}
	return filterFavoritesPage(ctx, rows, plan.predicate, plan.first, plan.last, like)
}

func (b *WAPFavoriteDetailBLL) GetListVo(q auth.WAPFavoritesListQuery) ([]*auth.WAPFavoriteDetail, error) {
	if b == nil {
		return nil, legacy.ErrCLRNullString
	}
	rows, err := b.dal.listRows(q)
	if err != nil {
		return nil, err
	}
	var list []*auth.WAPFavoriteDetail
	for _, row := range rows {
		m, err := mapFavoriteDetail(row, false)
		if err != nil {
			return nil, err
		}
		list = append(list, m)
	}
	return list, nil
}

func (b *WAPFavoriteSubjectBLL) GetListVo(q auth.WAPFavoritesListQuery) ([]*auth.WAPFavoriteSubject, error) {
	if b == nil {
		return nil, legacy.ErrCLRNullString
	}
	rows, err := b.dal.listRows(q)
	if err != nil {
		return nil, err
	}
	var list []*auth.WAPFavoriteSubject
	for _, row := range rows {
		m, err := mapFavoriteSubject(row, false)
		if err != nil {
			return nil, err
		}
		list = append(list, m)
	}
	return list, nil
}
