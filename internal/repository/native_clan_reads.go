package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
)

// Pins are hashes of complete actively captured SHOW CREATE values, not hashes
// of invented DDL. Views are required because the original DAL reads them.
type NativeClanSchemaPins struct{ Objects map[string][32]byte }

var nativeClanRequiredObjects = []string{"wap_clan_setting", "wap_clan_list", "wap_clan_user", "wap_clan_request", "wap_clan_user_view", "wap_clan_request_view"}

type NativeClanRepository struct {
	Pool   NativeAdminDirectPool
	Schema NativeClanSchemaPins
}

type NativeClanLease struct {
	conn       *sql.Conn
	ctx        context.Context
	cancel     context.CancelFunc
	repository NativeClanRepository
	command    bool
}

func (r NativeClanRepository) Open(ctx context.Context, command bool) (*NativeClanLease, error) {
	var conn *sql.Conn
	var cancel context.CancelFunc
	var err error
	if command {
		conn, ctx, cancel, err = r.Pool.OpenCommand(ctx)
	} else {
		conn, ctx, cancel, err = r.Pool.OpenRead(ctx)
	}
	if err != nil {
		return nil, err
	}
	r.Schema.Objects = cloneNativeClanPins(r.Schema.Objects)
	l := &NativeClanLease{conn: conn, ctx: ctx, cancel: cancel, repository: r, command: command}
	if err = l.guard(); err != nil {
		return nil, errors.Join(err, l.Close())
	}
	return l, nil
}

func cloneNativeClanPins(pins map[string][32]byte) map[string][32]byte {
	copy := make(map[string][32]byte, len(pins))
	for name, pin := range pins {
		copy[name] = pin
	}
	return copy
}

// The allocator's next value is not schema. All other SHOW CREATE bytes remain
// in the digest, including complete view SELECT/security/definer declarations.
func NativeClanSchemaDigest(ddl string) [32]byte {
	lines := strings.Split(strings.ReplaceAll(ddl, "\r\n", "\n"), "\n")
	if len(lines) > 0 && strings.HasPrefix(lines[len(lines)-1], ") ENGINE=") {
		lines[len(lines)-1] = visitWriteDDLIdentityLine(lines[len(lines)-1])
	}
	return sha256.Sum256([]byte(strings.Join(lines, "\n")))
}

func (l *NativeClanLease) Close() error {
	if l == nil {
		return nil
	}
	defer l.cancel()
	return l.conn.Close()
}

func (l *NativeClanLease) guard() error {
	if l == nil || l.conn == nil || l.ctx == nil {
		return ErrNativeClan
	}
	if err := guardNativeAdminDirectBinding(l.ctx, l.conn, l.repository.Pool.Binding); err != nil {
		return err
	}
	for _, expected := range nativeClanRequiredObjects {
		pin, present := l.repository.Schema.Objects[expected]
		if !present || pin == ([32]byte{}) {
			return ErrNativeClan
		}
		rows, err := l.conn.QueryContext(l.ctx, "SHOW CREATE TABLE `"+expected+"`")
		if err != nil {
			return err
		}
		columns, err := rows.Columns()
		if err != nil || len(columns) < 2 || !rows.Next() {
			return errors.Join(ErrNativeClan, err, rows.Err(), rows.Close())
		}
		cells := make([]sql.NullString, len(columns))
		dest := make([]any, len(cells))
		for i := range cells {
			dest[i] = &cells[i]
		}
		err = rows.Scan(dest...)
		more := rows.Next()
		err = errors.Join(err, rows.Err(), rows.Close())
		if err != nil {
			return err
		}
		if more || cells[0].String != expected || !cells[1].Valid || NativeClanSchemaDigest(cells[1].String) != pin {
			return ErrNativeClan
		}
	}
	return l.ctx.Err()
}

func nativeClanProjection(columns []string) string {
	parts := make([]string, len(columns))
	for i, column := range columns {
		parts[i] = "CAST(`" + column + "` AS BINARY) AS `" + column + "`"
	}
	return strings.Join(parts, ",")
}

func (l *NativeClanLease) raw(table string, columns []string, where, order string, args []any, limit, offset int64) (out [][]sql.NullString, err error) {
	if l == nil || l.conn == nil || limit < 0 || offset < 0 {
		return nil, ErrNativeClan
	}
	query := "SELECT " + nativeClanProjection(columns) + " FROM `" + table + "` WHERE " + where
	if order != "" {
		query += " ORDER BY `" + table + "`." + order
	}
	if limit > 0 {
		query += " LIMIT ? OFFSET ?"
		args = append(slices.Clone(args), limit, offset)
	}
	return l.rawSQL(query, columns, args, limit)
}

func (l *NativeClanLease) rawSQL(query string, columns []string, args []any, limit int64) (out [][]sql.NullString, err error) {
	rows, err := l.conn.QueryContext(l.ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() {
		err = errors.Join(err, rows.Close())
		if err != nil {
			out = nil
		}
	}()
	actual, err := rows.Columns()
	if err != nil || !slices.Equal(actual, columns) {
		return nil, errors.Join(ErrNativeClan, err)
	}
	for rows.Next() {
		if limit > 0 && int64(len(out)) >= limit {
			return nil, ErrNativeClan
		}
		cells := make([]sql.NullString, len(columns))
		dest := make([]any, len(cells))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err = rows.Scan(dest...); err != nil {
			return nil, err
		}
		if err = nativeClanRawValid(cells); err != nil {
			return nil, err
		}
		out = append(out, cells)
	}
	return out, errors.Join(rows.Err(), l.ctx.Err())
}

func (l *NativeClanLease) Setting(site int64) (*NativeClanSetting, error) {
	rows, err := l.raw("wap_clan_setting", nativeClanSettingColumns, "`siteid`=?", "", []any{site}, 1, 0)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	var raw [12]sql.NullString
	copy(raw[:], rows[0])
	model, err := nativeClanSettingModel(raw)
	return &model, err
}

type NativeClanAdministrator struct {
	UserID                   int64
	Nickname, IDName, Remark string
}

func (l *NativeClanLease) Administrators(site int64, ids []int64) ([]NativeClanAdministrator, error) {
	if l == nil || l.conn == nil || len(ids) == 0 {
		return nil, ErrNativeClan
	}
	var table, ddl string
	if err := l.conn.QueryRowContext(l.ctx, "SHOW CREATE TABLE `user`").Scan(&table, &ddl); err != nil {
		return nil, err
	}
	if table != "user" || !registrationInsertDDLProven(table, strings.ReplaceAll(ddl, "\r\n", "\n")) {
		return nil, ErrNativeClan
	}
	args := []any{site}
	marks := make([]string, len(ids))
	for i, id := range ids {
		marks[i] = "?"
		args = append(args, id)
	}
	rows, err := l.raw("user", []string{"userid", "nickname", "idname", "remark"}, "`siteid`=? AND `userid` IN ("+strings.Join(marks, ",")+")", "", args, 0, 0)
	if err != nil {
		return nil, err
	}
	var out []NativeClanAdministrator
	for _, row := range rows {
		id, err := nativeClanNumber(row[0])
		if err != nil {
			return nil, err
		}
		out = append(out, NativeClanAdministrator{UserID: id, Nickname: row[1].String, IDName: row[2].String, Remark: row[3].String})
	}
	return out, nil
}

// GetModel(int) is unscoped in the latest DAL. Callers retain each original
// page's own cross-site test instead of silently modifying this read.
func (l *NativeClanLease) Clan(id int64) (*NativeClan, error) {
	rows, err := l.raw("wap_clan_list", nativeClanColumns, "`id`=?", "", []any{id}, 1, 0)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	var raw [17]sql.NullString
	copy(raw[:], rows[0])
	model, err := nativeClanModel(raw)
	return &model, err
}

// setClan's string-condition overload is scoped before permission/password.
func (l *NativeClanLease) ScopedClan(site, id int64) (*NativeClan, error) {
	rows, err := l.raw("wap_clan_list", nativeClanColumns, "`siteid`=? AND `id`=?", "", []any{site, id}, 1, 0)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	var raw [17]sql.NullString
	copy(raw[:], rows[0])
	model, err := nativeClanModel(raw)
	return &model, err
}

// Removal/transfer use the base DAL GetModel(string), unlike arena/profile.
func (l *NativeClanLease) BaseMember(site, user, clan int64) (*NativeClanMember, error) {
	rows, err := l.raw("wap_clan_user", nativeClanMemberColumns[:11], "`siteid`=? AND `userid`=? AND `clan_id`=?", "", []any{site, user, clan}, 1, 0)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	var raw [16]sql.NullString
	copy(raw[:], rows[0])
	model, err := nativeClanMemberModel(raw)
	return &model, err
}

func nativeClanPageOffset(page, size int64) (int64, error) {
	if page < 1 || size < 1 || page > math.MaxInt32 || size > math.MaxInt32 || page-1 > math.MaxInt64/size {
		return 0, ErrNativeClan
	}
	return (page - 1) * size, nil
}

func (l *NativeClanLease) Clans(site, page, size, total int64, order string) ([]NativeClan, error) {
	if !slices.Contains([]string{"id", "clan_memberCount", "clan_mark"}, order) {
		return nil, ErrNativeClan
	}
	rows, err := l.paged("wap_clan_list", nativeClanColumns, "`siteid`=?", []any{site}, order, page, size, total, true)
	if err != nil {
		return nil, err
	}
	var out []NativeClan
	for _, cells := range rows {
		var raw [17]sql.NullString
		copy(raw[:], cells)
		m, err := nativeClanModel(raw)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

func (l *NativeClanLease) Mine(site, user int64) ([]NativeClanMember, error) {
	return l.members("`siteid`=? AND `userid`=?", "`id` ASC", []any{site, user}, 0, 0)
}

func (l *NativeClanLease) Member(site, user, clan int64) (*NativeClanMember, error) {
	rows, err := l.members("`siteid`=? AND `userid`=? AND `clan_id`=?", "", []any{site, user, clan}, 1, 0)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

func (l *NativeClanLease) members(where, order string, args []any, size, offset int64) ([]NativeClanMember, error) {
	rows, err := l.raw("wap_clan_user_view", nativeClanMemberColumns, where, order, args, size, offset)
	if err != nil {
		return nil, err
	}
	var out []NativeClanMember
	for _, cells := range rows {
		var raw [16]sql.NullString
		copy(raw[:], cells)
		m, err := nativeClanMemberModel(raw)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

func (l *NativeClanLease) Members(site, clan, page, size, total int64, rank bool) ([]NativeClanMember, error) {
	order := "id"
	if rank {
		order = "mark"
	}
	rows, err := l.paged("wap_clan_user_view", nativeClanMemberColumns, "`siteid`=? AND `clan_id`=?", []any{site, clan}, order, page, size, total, true)
	if err != nil {
		return nil, err
	}
	var out []NativeClanMember
	for _, cells := range rows {
		var raw [16]sql.NullString
		copy(raw[:], cells)
		m, err := nativeClanMemberModel(raw)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

func (l *NativeClanLease) count(table, where string, args ...any) (int64, error) {
	var total int64
	if err := l.conn.QueryRowContext(l.ctx, "SELECT COUNT(*) FROM `"+table+"` WHERE "+where, args...).Scan(&total); err != nil {
		return 0, err
	}
	if total < 0 || total > math.MaxInt32 {
		return 0, ErrNativeClan
	}
	return total, l.ctx.Err()
}

func (l *NativeClanLease) CountClans(site int64) (int64, error) {
	return l.count("wap_clan_list", "`siteid`=?", site)
}
func (l *NativeClanLease) CountCreated(site, user int64) (int64, error) {
	return l.count("wap_clan_list", "`siteid`=? AND `createid`=?", site, user)
}
func (l *NativeClanLease) CountMemberships(site, user int64) (int64, error) {
	return l.count("wap_clan_user", "`siteid`=? AND `userid`=?", site, user)
}
func (l *NativeClanLease) CountMember(site, user, clan int64) (int64, error) {
	return l.count("wap_clan_user", "`siteid`=? AND `userid`=? AND `clan_id`=?", site, user, clan)
}
func (l *NativeClanLease) CountMembers(site, clan int64) (int64, error) {
	return l.count("wap_clan_user", "`siteid`=? AND `clan_id`=?", site, clan)
}
func (l *NativeClanLease) CountRequests(site, clan int64) (int64, error) {
	return l.count("wap_clan_request", "`siteid`=? AND `clan_id`=?", site, clan)
}

func (l *NativeClanLease) Requests(site, clan, page, size, total int64) ([]NativeClanRequest, error) {
	rows, err := l.paged("wap_clan_request_view", nativeClanRequestColumns, "`siteid`=? AND `clan_id`=?", []any{site, clan}, "id", page, size, total, false)
	if err != nil {
		return nil, err
	}
	var out []NativeClanRequest
	for _, cells := range rows {
		var raw [12]sql.NullString
		copy(raw[:], cells)
		m, err := nativeClanRequestModel(raw)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

// Reuse the already authored original UP_GetRecordByPageOrder window math,
// including page zero and caller-supplied TotalCount. LIMIT/OFFSET is not an
// equivalent replacement for the original nested TOP/reverse TOP operation.
func (l *NativeClanLease) paged(table string, columns []string, where string, args []any, order string, page, size, total int64, descending bool) ([][]sql.NullString, error) {
	t, err := bbsListIntParameter("@TotalCount", total)
	if err != nil {
		return nil, err
	}
	s, err := bbsListIntParameter("@PageSize", size)
	if err != nil {
		return nil, err
	}
	p, err := bbsListIntParameter("@PageIndex", page)
	if err != nil {
		return nil, err
	}
	first, last, err := bbsListPageWindow(t, s, p)
	if err != nil {
		return nil, err
	}
	forward, reverse := "`"+order+"` ASC", "`"+order+"` DESC"
	if descending {
		forward, reverse = reverse, forward
	}
	parts := make([]string, len(columns))
	for i, name := range columns {
		parts[i] = "`" + name + "`"
	}
	// Numeric ordering is evaluated before BINARY projection. Ordering by a
	// CAST alias would put member count 10 before 2 and corrupt both TOPs.
	query := "SELECT " + nativeClanProjection(columns) + " FROM (SELECT * FROM (SELECT " + strings.Join(parts, ",") + " FROM `" + table + "` WHERE " + where + " ORDER BY " + forward + " LIMIT ?) AS `_clan_first` ORDER BY " + reverse + " LIMIT ?) AS `_clan_last` ORDER BY `_clan_last`." + forward
	return l.rawSQL(query, columns, append(slices.Clone(args), first, last), int64(last))
}

// okall's initial GetListVo(string) has no ORDER BY. The final paginated
// request page remains id ASC; conflating these two calls changes outcomes.
func (l *NativeClanLease) AllRequests(site, clan int64) ([]NativeClanRequest, error) {
	rows, err := l.raw("wap_clan_request_view", nativeClanRequestColumns, "`siteid`=? AND `clan_id`=?", "", []any{site, clan}, 0, 0)
	if err != nil {
		return nil, err
	}
	var out []NativeClanRequest
	for _, cells := range rows {
		var raw [12]sql.NullString
		copy(raw[:], cells)
		m, err := nativeClanRequestModel(raw)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

func (l *NativeClanLease) String() string {
	return fmt.Sprintf("NativeClanLease(command=%t)", l != nil && l.command)
}
