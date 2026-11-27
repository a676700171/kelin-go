package repository

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"kelin-go/internal/legacy"
)

// Witnesses must come from the same admitted database as the user snapshot.
// No request-supplied table, column, key, or auxiliary identity is accepted.
type NativeMemberProfileAuxiliarySchema struct{ CardDDL, FriendsDDL string }

type NativeMemberProfileAuxiliarySnapshot struct {
	owner  NativeMemberProfileSnapshot
	kind   string
	exists bool
	cells  []sql.NullString
}

type NativeMemberProfileAuxiliaryMutation struct {
	kind  string
	cells []sql.NullString
}

type NativeMemberProfileAuxiliaryStore interface {
	ReadNativeMemberProfileAuxiliary(context.Context, NativeMemberProfileSnapshot, string) (NativeMemberProfileAuxiliarySnapshot, error)
	WriteNativeMemberProfileAuxiliary(context.Context, NativeMemberProfileAuxiliarySnapshot, NativeMemberProfileAuxiliaryMutation) (NativeMemberProfileReceipt, error)
}

type NativeMemberProfileAuxiliaryRepository struct {
	owner  *NativeMemberProfileRepository
	schema NativeMemberProfileAuxiliarySchema
}

var nativeMemberProfileCardColumns = strings.Split("userid,ltd,realname,nameID,zhiye,tel,mobile,email,website,address,post,sale,bank,cardnum,addtime,HangBiaoShi,ishidden", ",")
var nativeMemberProfileFriendsColumns = strings.Split("userid,siteid,purpost,name,sex,age,CM,KG,city,birthday,nation,star,blood,education,profession,monthpay,religion,love,nature,looks,marriage,QQ,Email,speciality,condition,aphorism,loveClothes,loveStar,loveAnimal,loveFood,loveColor,loveMusic,other,bgimage,ding,HangBiaoShi", ",")

func nativeMemberProfileAuxiliaryLayout(kind string) (string, []string, error) {
	switch kind {
	case "card":
		return "wap_card", nativeMemberProfileCardColumns, nil
	case "friends":
		return "user_info", nativeMemberProfileFriendsColumns, nil
	default:
		return "", nil, ErrNativeMemberProfileDependency
	}
}

func NewNativeMemberProfileAuxiliaryRepository(owner *NativeMemberProfileRepository, schema NativeMemberProfileAuxiliarySchema) (*NativeMemberProfileAuxiliaryRepository, error) {
	if owner == nil || !nativeMemberProfileAuxiliaryDDLMatches("card", schema.CardDDL) || !nativeMemberProfileAuxiliaryDDLMatches("friends", schema.FriendsDDL) {
		return nil, ErrNativeMemberProfileDependency
	}
	return &NativeMemberProfileAuxiliaryRepository{owner: owner, schema: schema}, nil
}

func CaptureNativeMemberProfileAuxiliarySchema(ctx context.Context, owner *NativeMemberProfileRepository) (schema NativeMemberProfileAuxiliarySchema, err error) {
	if ctx == nil || owner == nil {
		return schema, ErrNativeMemberProfileDependency
	}
	conn, leased, cancel, err := owner.pool.OpenRead(ctx)
	defer cancel()
	if err != nil {
		return schema, err
	}
	defer func() {
		err = errors.Join(err, conn.Close(), leased.Err())
		if err != nil {
			schema = NativeMemberProfileAuxiliarySchema{}
		}
	}()
	if err := owner.guard(leased, conn, 8192); err != nil {
		return schema, err
	}
	for _, kind := range []string{"card", "friends"} {
		table, _, _ := nativeMemberProfileAuxiliaryLayout(kind)
		rows, err := conn.QueryContext(leased, "SHOW CREATE TABLE `"+table+"`")
		if err != nil {
			return schema, err
		}
		columns, err := rows.Columns()
		if err != nil || !slices.Equal(columns, []string{"Table", "Create Table"}) {
			return schema, errors.Join(err, rows.Close(), ErrNativeMemberProfileDependency)
		}
		if !rows.Next() {
			return schema, errors.Join(rows.Err(), rows.Close(), ErrNativeMemberProfileDependency)
		}
		var name, ddl string
		if err := rows.Scan(&name, &ddl); err != nil {
			return schema, errors.Join(err, rows.Close())
		}
		if rows.Next() || name != table {
			return schema, errors.Join(rows.Close(), ErrNativeMemberProfileDependency)
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return schema, err
		}
		if kind == "card" {
			schema.CardDDL = ddl
		} else {
			schema.FriendsDDL = ddl
		}
	}
	r, err := NewNativeMemberProfileAuxiliaryRepository(owner, schema)
	if err != nil {
		return schema, err
	}
	for _, kind := range []string{"card", "friends"} {
		if err := r.guard(leased, conn, kind, 8192); err != nil {
			return schema, err
		}
	}
	return schema, nil
}

func (s NativeMemberProfileAuxiliarySnapshot) Exists() bool { return s.exists }

func (s NativeMemberProfileAuxiliarySnapshot) Value(name string) (sql.NullString, error) {
	_, columns, err := nativeMemberProfileAuxiliaryLayout(s.kind)
	if err != nil || len(s.cells) != len(columns) {
		return sql.NullString{}, ErrNativeMemberProfileDependency
	}
	i := slices.IndexFunc(columns, func(v string) bool { return strings.EqualFold(v, name) })
	if i < 0 || i == 0 || s.kind == "friends" && (i == 1 || i >= 33) || s.kind == "card" && (i == 14 || i == 15) {
		return sql.NullString{}, ErrNativeMemberProfileDenied
	}
	return s.cells[i], nil
}

func (r *NativeMemberProfileAuxiliaryRepository) guard(ctx context.Context, conn *sql.Conn, kind string, packet int64) error {
	if r == nil || r.owner == nil {
		return ErrNativeMemberProfileDependency
	}
	if err := r.owner.guard(ctx, conn, packet); err != nil {
		return err
	}
	table, _, err := nativeMemberProfileAuxiliaryLayout(kind)
	if err != nil {
		return err
	}
	expected := r.schema.CardDDL
	if kind == "friends" {
		expected = r.schema.FriendsDDL
	}
	rows, err := conn.QueryContext(ctx, "SHOW CREATE TABLE `"+table+"`")
	if err != nil {
		return err
	}
	actual, err := rows.Columns()
	if err != nil || !slices.Equal(actual, []string{"Table", "Create Table"}) {
		return errors.Join(ErrNativeMemberProfileDependency, err, rows.Close())
	}
	if !rows.Next() {
		return errors.Join(ErrNativeMemberProfileDependency, rows.Err(), rows.Close())
	}
	var name, ddl string
	if err := rows.Scan(&name, &ddl); err != nil {
		return errors.Join(err, rows.Close())
	}
	if rows.Next() || name != table || ddl != expected {
		return errors.Join(ErrNativeMemberProfileDependency, rows.Close())
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	var count int64
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE=?", table).Scan(&count); err != nil {
		return err
	}
	if count != 0 {
		return ErrNativeMemberProfileDependency
	}
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.REFERENTIAL_CONSTRAINTS WHERE (CONSTRAINT_SCHEMA=DATABASE() AND TABLE_NAME=?) OR (UNIQUE_CONSTRAINT_SCHEMA=DATABASE() AND REFERENCED_TABLE_NAME=?)", table, table).Scan(&count); err != nil {
		return err
	}
	if count != 0 {
		return ErrNativeMemberProfileDependency
	}
	return ctx.Err()
}

func nativeMemberProfileAuxiliaryRead(ctx context.Context, conn *sql.Conn, owner NativeMemberProfileSnapshot, kind string) (out NativeMemberProfileAuxiliarySnapshot, err error) {
	table, columns, err := nativeMemberProfileAuxiliaryLayout(kind)
	if err != nil {
		return out, err
	}
	a := owner.member.Record()
	query := "SELECT " + nativeAdminDirectAccountProjection(columns) + " FROM `" + table + "` WHERE `userid`=?"
	args := []any{a.UserID}
	if kind == "friends" {
		query += " AND `siteid`=?"
		args = append(args, a.SiteID)
	}
	rows, err := conn.QueryContext(ctx, query+" LIMIT 2", args...)
	if err != nil {
		return out, err
	}
	defer func() {
		err = errors.Join(err, rows.Close(), ctx.Err())
		if err != nil {
			out = NativeMemberProfileAuxiliarySnapshot{}
		}
	}()
	actual, err := rows.Columns()
	if err != nil || !slices.Equal(actual, columns) {
		return out, errors.Join(err, ErrNativeMemberProfileDependency)
	}
	out = NativeMemberProfileAuxiliarySnapshot{owner: owner, kind: kind, cells: make([]sql.NullString, len(columns))}
	for rows.Next() {
		if out.exists {
			return out, ErrNativeMemberProfileConflict
		}
		out.exists = true
		dest := make([]any, len(columns))
		for i := range dest {
			dest[i] = &out.cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return out, err
		}
		if out.cells[0] != (sql.NullString{String: strconv.FormatInt(a.UserID, 10), Valid: true}) || kind == "friends" && out.cells[1] != (sql.NullString{String: strconv.FormatInt(a.SiteID, 10), Valid: true}) {
			return out, ErrNativeMemberProfileDenied
		}
		for _, cell := range out.cells {
			if cell.Valid && !utf8.ValidString(cell.String) {
				return out, ErrNativeMemberProfileDependency
			}
		}
	}
	return out, rows.Err()
}

func (r *NativeMemberProfileAuxiliaryRepository) ReadNativeMemberProfileAuxiliary(ctx context.Context, owner NativeMemberProfileSnapshot, kind string) (out NativeMemberProfileAuxiliarySnapshot, err error) {
	if r == nil || r.owner == nil || ctx == nil || !slices.Equal(owner.columns, r.owner.columns) {
		return out, ErrNativeMemberProfileDependency
	}
	if err := nativeMemberProfileIdentity(owner); err != nil {
		return out, err
	}
	conn, leased, cancel, err := r.owner.pool.OpenRead(ctx)
	defer cancel()
	if err != nil {
		return out, err
	}
	defer func() {
		err = errors.Join(err, conn.Close(), leased.Err())
		if err != nil {
			out = NativeMemberProfileAuxiliarySnapshot{}
		}
	}()
	if err := r.guard(leased, conn, kind, 8192); err != nil {
		return out, err
	}
	a := owner.member.Record()
	current, err := nativeAdminDirectReadUserSnapshot(leased, conn, r.owner.columns, a.SiteID, a.UserID)
	if err != nil || !slices.Equal(current, owner.cells) {
		return out, errors.Join(err, ErrNativeMemberProfileConflict)
	}
	out, err = nativeMemberProfileAuxiliaryRead(leased, conn, owner, kind)
	if err != nil {
		return out, err
	}
	current, err = nativeAdminDirectReadUserSnapshot(leased, conn, r.owner.columns, a.SiteID, a.UserID)
	if err != nil || !slices.Equal(current, owner.cells) {
		return out, errors.Join(err, ErrNativeMemberProfileConflict)
	}
	return out, r.guard(leased, conn, kind, 8192)
}

func nativeMemberProfileAuxiliaryInput(inputs map[string]legacy.Text, name string) (sql.NullString, error) {
	v, ok := inputs[name]
	if !ok || v == nil || !replyAddWellFormed(v) {
		return sql.NullString{}, &NativeMemberProfileInputError{Field: name, Code: "required"}
	}
	return sql.NullString{String: v.String(), Valid: true}, nil
}

func PlanNativeMemberProfileCard(s NativeMemberProfileAuxiliarySnapshot, inputs map[string]legacy.Text, now time.Time) (NativeMemberProfileAuxiliaryMutation, error) {
	if s.kind != "card" || len(s.cells) != 17 || now.IsZero() {
		return NativeMemberProfileAuxiliaryMutation{}, ErrNativeMemberProfileInput
	}
	if err := nativeMemberProfileIdentity(s.owner); err != nil {
		return NativeMemberProfileAuxiliaryMutation{}, err
	}
	cells := slices.Clone(s.cells)
	cells[0] = sql.NullString{String: strconv.FormatInt(s.owner.member.Record().UserID, 10), Valid: true}
	for i, name := range nativeMemberProfileCardColumns[1:14] {
		v, err := nativeMemberProfileAuxiliaryInput(inputs, strings.ToLower(name))
		if err != nil {
			return NativeMemberProfileAuxiliaryMutation{}, err
		}
		cells[i+1] = v
	}
	v, err := nativeMemberProfileAuxiliaryInput(inputs, "ishidden")
	if err != nil {
		return NativeMemberProfileAuxiliaryMutation{}, err
	}
	numeric := NativeMemberProfileIsNumeric(legacy.TextFromString(v.String))
	if !numeric {
		v.String = "0"
	}
	n, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(v.String))
	if err != nil {
		return NativeMemberProfileAuxiliaryMutation{}, ErrNativeMemberProfileInput
	}
	cells[16] = sql.NullString{String: strconv.FormatInt(n, 10), Valid: true}
	// Current admitted datetime(3) rounds the original server-local DateTime.Now.
	cells[14] = sql.NullString{String: now.In(time.FixedZone("UTC+08", 8*60*60)).Round(time.Millisecond).Format("2006-01-02 15:04:05.000"), Valid: true}
	// DAL does not write HangBiaoShi: raw retained on UPDATE, NULL default on ADD.
	if !s.exists {
		cells[15] = sql.NullString{}
	}
	return NativeMemberProfileAuxiliaryMutation{kind: "card", cells: cells}, nil
}

func PlanNativeMemberProfileFriends(s NativeMemberProfileAuxiliarySnapshot, inputs map[string]legacy.Text) (NativeMemberProfileAuxiliaryMutation, error) {
	if s.kind != "friends" || len(s.cells) != 36 {
		return NativeMemberProfileAuxiliaryMutation{}, ErrNativeMemberProfileInput
	}
	if err := nativeMemberProfileIdentity(s.owner); err != nil {
		return NativeMemberProfileAuxiliaryMutation{}, err
	}
	cells := slices.Clone(s.cells)
	a := s.owner.member.Record()
	cells[0], cells[1] = sql.NullString{String: strconv.FormatInt(a.UserID, 10), Valid: true}, sql.NullString{String: strconv.FormatInt(a.SiteID, 10), Valid: true}
	for i, name := range nativeMemberProfileFriendsColumns[2:33] {
		if name == "birthday" {
			continue
		}
		v, err := nativeMemberProfileAuxiliaryInput(inputs, strings.ToLower(name))
		if err != nil {
			return NativeMemberProfileAuxiliaryMutation{}, err
		}
		cells[i+2] = v
	}
	parts := []string{}
	for _, name := range []string{"y", "m", "d"} {
		v, err := nativeMemberProfileAuxiliaryInput(inputs, name)
		if err != nil {
			return NativeMemberProfileAuxiliaryMutation{}, err
		}
		parts = append(parts, v.String)
	}
	cells[9] = sql.NullString{String: strings.Join(parts, "-"), Valid: true}
	// Latest model/DAL writes all 36 parameters. DBNull is normalized by GetModel;
	// a new model has null bgimage and zero-valued long ding/HangBiaoShi.
	if s.exists {
		cells[33].Valid = true
	} else {
		cells[33] = sql.NullString{}
	}
	for _, i := range []int{34, 35} {
		n := int64(0)
		if s.exists && cells[i].Valid && cells[i].String != "" {
			var err error
			n, err = legacy.ParseCLRInt64ZhCN(legacy.TextFromString(cells[i].String))
			if err != nil {
				return NativeMemberProfileAuxiliaryMutation{}, err
			}
		}
		if i == 35 && (n < math.MinInt32 || n > math.MaxInt32) {
			return NativeMemberProfileAuxiliaryMutation{}, ErrNativeMemberProfileInput
		}
		cells[i] = sql.NullString{String: strconv.FormatInt(n, 10), Valid: true}
	}
	return NativeMemberProfileAuxiliaryMutation{kind: "friends", cells: cells}, nil
}

func nativeMemberProfileAuxiliarySQL(s NativeMemberProfileAuxiliarySnapshot, m NativeMemberProfileAuxiliaryMutation) (string, []any, int64, error) {
	if err := nativeMemberProfileIdentity(s.owner); err != nil {
		return "", nil, 0, err
	}
	table, columns, err := nativeMemberProfileAuxiliaryLayout(s.kind)
	if err != nil || s.kind != m.kind || len(s.cells) != len(columns) || len(m.cells) != len(columns) {
		return "", nil, 0, ErrNativeMemberProfileDependency
	}
	a := s.owner.member.Record()
	if m.cells[0] != (sql.NullString{String: strconv.FormatInt(a.UserID, 10), Valid: true}) || s.kind == "friends" && m.cells[1] != (sql.NullString{String: strconv.FormatInt(a.SiteID, 10), Valid: true}) {
		return "", nil, 0, ErrNativeMemberProfileDenied
	}
	if s.kind == "card" && m.cells[15] != s.cells[15] {
		return "", nil, 0, ErrNativeMemberProfileDependency
	}
	args := []any{}
	packet := int64(8192)
	add := func(cell sql.NullString) error {
		if !utf8.ValidString(cell.String) || int64(len(cell.String)) > (math.MaxInt64-packet-64)/2 {
			return ErrNativeMemberProfileInput
		}
		packet += 2*int64(len(cell.String)) + 64
		if cell.Valid {
			args = append(args, cell.String)
		} else {
			args = append(args, nil)
		}
		return nil
	}
	ownerPredicate := "u.`userid`=? AND u.`siteid`=? AND u.`LockUser`<>1"
	set := []string{}
	names := []string{}
	slots := []string{}
	for i, name := range columns {
		if s.kind == "card" && i == 15 {
			continue
		}
		if s.exists && (i == 0 || s.kind == "friends" && i == 1) {
			continue
		}
		names = append(names, "`"+name+"`")
		slots = append(slots, "?")
		set = append(set, "t.`"+name+"`=?")
		if err := add(m.cells[i]); err != nil {
			return "", nil, 0, err
		}
	}
	args = append(args, a.UserID, a.SiteID)
	for i, name := range s.owner.columns {
		ownerPredicate += " AND BINARY u.`" + name + "` <=> BINARY ?"
		if err := add(s.owner.cells[i]); err != nil {
			return "", nil, 0, err
		}
	}
	join := "t.`userid`=u.`userid`"
	if s.kind == "friends" {
		join += " AND t.`siteid`=u.`siteid`"
	}
	query := ""
	if s.exists {
		query = "UPDATE `" + table + "` AS t JOIN `user` AS u ON " + join + " SET " + strings.Join(set, ",") + " WHERE " + ownerPredicate
		for i, name := range columns {
			query += " AND BINARY t.`" + name + "` <=> BINARY ?"
			if err := add(s.cells[i]); err != nil {
				return "", nil, 0, err
			}
		}
	} else {
		query = "INSERT INTO `" + table + "` (" + strings.Join(names, ",") + ") SELECT " + strings.Join(slots, ",") + " FROM `user` AS u WHERE " + ownerPredicate + " AND NOT EXISTS (SELECT 1 FROM `" + table + "` AS t WHERE " + join + ")"
	}
	if int64(len(query)) > math.MaxInt64-packet {
		return "", nil, 0, ErrNativeMemberProfileInput
	}
	return query, args, packet + int64(len(query)), nil
}

func (r *NativeMemberProfileAuxiliaryRepository) WriteNativeMemberProfileAuxiliary(ctx context.Context, s NativeMemberProfileAuxiliarySnapshot, m NativeMemberProfileAuxiliaryMutation) (receipt NativeMemberProfileReceipt, err error) {
	receipt.Kind, receipt.State = m.kind, "failed"
	if r == nil || r.owner == nil || ctx == nil || !slices.Equal(s.owner.columns, r.owner.columns) {
		return receipt, ErrNativeMemberProfileDependency
	}
	if err := nativeMemberProfileIdentity(s.owner); err != nil {
		return receipt, err
	}
	a := s.owner.member.Record()
	receipt.UserID, receipt.SiteID = a.UserID, a.SiteID
	conn, leased, cancel, err := r.owner.pool.OpenCommand(ctx)
	defer cancel()
	if err != nil {
		return receipt, err
	}
	defer func() {
		err = errors.Join(err, conn.Close(), leased.Err())
		if err != nil && receipt.Attempted && !receipt.ReadBackVerified && receipt.State != "not_matched" {
			receipt.State = "unconfirmed"
			err = errors.Join(ErrNativeMemberProfileUnconfirmed, err)
		}
	}()
	return r.writeAuxiliaryOnLease(leased, conn, s, m)
}

func (r *NativeMemberProfileAuxiliaryRepository) writeAuxiliaryOnLease(leased context.Context, conn *sql.Conn, s NativeMemberProfileAuxiliarySnapshot, m NativeMemberProfileAuxiliaryMutation) (receipt NativeMemberProfileReceipt, err error) {
	receipt.Kind, receipt.State = m.kind, "failed"
	if r == nil || r.owner == nil || leased == nil || conn == nil || !slices.Equal(s.owner.columns, r.owner.columns) {
		return receipt, ErrNativeMemberProfileDependency
	}
	if err := nativeMemberProfileIdentity(s.owner); err != nil {
		return receipt, err
	}
	a := s.owner.member.Record()
	receipt.UserID, receipt.SiteID = a.UserID, a.SiteID
	defer func() {
		if err != nil && receipt.Attempted && !receipt.ReadBackVerified && receipt.State != "not_matched" {
			receipt.State = "unconfirmed"
			err = errors.Join(ErrNativeMemberProfileUnconfirmed, err)
		}
	}()
	query, args, packet, err := nativeMemberProfileAuxiliarySQL(s, m)
	if err != nil {
		return receipt, err
	}
	if err := r.guard(leased, conn, s.kind, packet); err != nil {
		return receipt, err
	}
	current, err := nativeAdminDirectReadUserSnapshot(leased, conn, r.owner.columns, a.SiteID, a.UserID)
	if err != nil || !slices.Equal(current, s.owner.cells) {
		return receipt, errors.Join(err, ErrNativeMemberProfileConflict)
	}
	before, err := nativeMemberProfileAuxiliaryRead(leased, conn, s.owner, s.kind)
	if err != nil || before.exists != s.exists || !slices.Equal(before.cells, s.cells) {
		return receipt, errors.Join(err, ErrNativeMemberProfileConflict)
	}
	if err := leased.Err(); err != nil {
		return receipt, err
	}
	receipt.Attempted = true
	result, err := conn.ExecContext(leased, query, args...)
	if err != nil {
		return receipt, err
	}
	receipt.Affected, err = result.RowsAffected()
	if err != nil {
		return receipt, err
	}
	if receipt.Affected != 1 {
		if receipt.Affected == 0 {
			receipt.State = "not_matched"
		}
		return receipt, ErrNativeMemberProfileConflict
	}
	receipt.Committed, receipt.State = true, "committed"
	after, err := nativeMemberProfileAuxiliaryRead(leased, conn, s.owner, s.kind)
	if err != nil || !after.exists || !slices.Equal(after.cells, m.cells) {
		return receipt, errors.Join(err, ErrNativeMemberProfileConflict)
	}
	current, err = nativeAdminDirectReadUserSnapshot(leased, conn, r.owner.columns, a.SiteID, a.UserID)
	if err != nil || !slices.Equal(current, s.owner.cells) {
		return receipt, errors.Join(err, ErrNativeMemberProfileConflict)
	}
	if err := r.guard(leased, conn, s.kind, 8192); err != nil {
		return receipt, err
	}
	receipt.ReadBackVerified, receipt.State = true, "verified"
	return receipt, nil
}

var _ NativeMemberProfileAuxiliaryStore = (*NativeMemberProfileAuxiliaryRepository)(nil)
