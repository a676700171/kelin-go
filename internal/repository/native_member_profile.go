package repository

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

var ErrNativeMemberProfileDependency = errors.New("native self profile dependency unavailable")
var ErrNativeMemberProfileDenied = errors.New("native self profile identity changed")
var ErrNativeMemberProfileConflict = errors.New("native self profile full-row comparison failed")
var ErrNativeMemberProfileUnconfirmed = errors.New("native self profile attempted write unconfirmed")
var ErrNativeMemberProfileInput = errors.New("native self profile input unavailable")
var ErrNativeMemberProfileNicknameExists = errors.New("native self profile nickname already exists")

type NativeMemberProfileInputError struct{ Field, Code string }

func (e *NativeMemberProfileInputError) Error() string {
	return "native self profile invalid field: " + e.Field
}
func (e *NativeMemberProfileInputError) Unwrap() error { return ErrNativeMemberProfileInput }

// Snapshots and mutations are sealed to this package. Callers cannot supply
// arbitrary column names, another user's row, or a decoded-ID authorization.
type NativeMemberProfileSnapshot struct {
	member  *auth.NativeMemberIdentity
	columns []string
	cells   []sql.NullString
}

type NativeMemberProfileMutation struct {
	kind              string
	names             []string
	values            []sql.NullString
	nicknameCandidate string
	nicknameLimit     int
	checkNickname     bool
}

type NativeMemberProfileReceipt struct {
	UserID, SiteID                                                      int64
	Kind, State                                                         string
	Attempted, Committed, ReadBackVerified, PasswordSessionsInvalidated bool
	Affected                                                            int64
}

type NativeMemberProfileStore interface {
	ReadNativeMemberProfile(context.Context, *auth.NativeMemberIdentity) (NativeMemberProfileSnapshot, error)
	WriteNativeMemberProfile(context.Context, NativeMemberProfileSnapshot, NativeMemberProfileMutation) (NativeMemberProfileReceipt, error)
}

type NativeMemberProfileRepository struct {
	pool    NativeAdminDirectPool
	schema  NativeAdminUserBulkLockSchema
	columns []string
}

func NewNativeMemberProfileRepository(pool NativeAdminDirectPool, schema NativeAdminUserBulkLockSchema) (*NativeMemberProfileRepository, error) {
	columns := nativeDefaultsSchemaColumns(schema.UserDDL)
	if pool.ReadDB == nil || pool.CommandDB == nil || pool.ReadDB == pool.CommandDB || pool.Timeout <= 0 ||
		!nativeAdminDirectBindingValid(pool.Binding) || !database.LegacyCommandUsesMatchedRows(pool.CommandDB) ||
		len(columns) < 2 || columns[0] != "userid" || columns[1] != "siteid" {
		return nil, ErrNativeMemberProfileDependency
	}
	seen := map[string]bool{}
	for _, column := range columns {
		key := strings.ToLower(column)
		if seen[key] || column == "" || strings.ContainsAny(column, "`\x00\r\n") {
			return nil, ErrNativeMemberProfileDependency
		}
		seen[key] = true
	}
	for _, name := range append([]string{"password", "SidTimeOut", "managerlvl", "LockUser", "nickname", "headimg"}, wapUserPersonalNames[:12]...) {
		if nativeMemberProfileColumn(columns, name) < 0 {
			return nil, ErrNativeMemberProfileDependency
		}
	}
	return &NativeMemberProfileRepository{pool: pool, schema: schema, columns: slices.Clone(columns)}, nil
}

func nativeMemberProfileColumn(columns []string, name string) int {
	return slices.IndexFunc(columns, func(column string) bool { return strings.EqualFold(column, name) })
}

func (s NativeMemberProfileSnapshot) Value(name string) (sql.NullString, error) {
	// No password, SID, role, balance or other unrelated cell can leave storage.
	if !slices.Contains(wapUserPersonalNames[:12], name) && name != "nickname" && name != "headimg" {
		return sql.NullString{}, ErrNativeMemberProfileDenied
	}
	i := nativeMemberProfileColumn(s.columns, name)
	if i < 0 || len(s.cells) != len(s.columns) {
		return sql.NullString{}, ErrNativeMemberProfileDependency
	}
	return s.cells[i], nil
}

func nativeMemberProfileIdentity(s NativeMemberProfileSnapshot) error {
	if s.member == nil || len(s.cells) != len(s.columns) || len(s.cells) < 2 {
		return ErrNativeMemberProfileDenied
	}
	a := s.member.Record()
	if a.UserID <= 0 || a.SiteID <= 0 || a.LockUser == 1 || len(a.SIDTimeOut) == 0 || len(s.member.SID1()) == 0 {
		return ErrNativeMemberProfileDenied
	}
	for name, expected := range map[string]string{
		"userid": strconv.FormatInt(a.UserID, 10), "siteid": strconv.FormatInt(a.SiteID, 10),
		"password": a.Password.String(), "SidTimeOut": a.SIDTimeOut.String(),
		"managerlvl": a.ManagerLevel.String(), "LockUser": strconv.FormatInt(a.LockUser, 10),
	} {
		i := nativeMemberProfileColumn(s.columns, name)
		if i < 0 {
			return ErrNativeMemberProfileDenied
		}
		// The real SID reader maps DBNull string cells to empty text. Preserve
		// that authorization meaning while keeping the original NULL in CAS.
		if !s.cells[i].Valid && expected == "" && (name == "password" || name == "managerlvl") {
			continue
		}
		if s.cells[i] != (sql.NullString{String: expected, Valid: true}) {
			return ErrNativeMemberProfileDenied
		}
	}
	return nil
}

func (r *NativeMemberProfileRepository) guard(ctx context.Context, conn *sql.Conn, packet int64) error {
	if r == nil || conn == nil || ctx == nil {
		return ErrNativeMemberProfileDependency
	}
	if err := guardNativeAdminDirectBinding(ctx, conn, r.pool.Binding); err != nil {
		return err
	}
	if err := guardWAPUserPersonalWithDDL(ctx, conn, packet, func(ddl string) bool {
		return nativeAdminUserBulkDDLMatches(r.schema.UserDDL, ddl) && slices.Equal(nativeDefaultsSchemaColumns(ddl), r.columns)
	}); err != nil {
		return err
	}
	return guardNativeDefaultsForeignKeys(ctx, conn)
}

func (r *NativeMemberProfileRepository) ReadNativeMemberProfile(ctx context.Context, member *auth.NativeMemberIdentity) (out NativeMemberProfileSnapshot, err error) {
	if r == nil || ctx == nil || member == nil {
		return out, ErrNativeMemberProfileDependency
	}
	a := member.Record()
	if a.UserID <= 0 || a.SiteID <= 0 || a.LockUser == 1 || len(a.SIDTimeOut) == 0 {
		return out, ErrNativeMemberProfileDenied
	}
	conn, leased, cancel, err := r.pool.OpenRead(ctx)
	defer cancel()
	if err != nil {
		return out, err
	}
	defer func() {
		err = errors.Join(err, conn.Close(), leased.Err())
		if err != nil {
			out = NativeMemberProfileSnapshot{}
		}
	}()
	if err := r.guard(leased, conn, 8192); err != nil {
		return out, err
	}
	cells, err := nativeAdminDirectReadUserSnapshot(leased, conn, r.columns, a.SiteID, a.UserID)
	if err != nil {
		return out, err
	}
	out = NativeMemberProfileSnapshot{member: member, columns: slices.Clone(r.columns), cells: slices.Clone(cells)}
	if err := nativeMemberProfileIdentity(out); err != nil {
		return NativeMemberProfileSnapshot{}, err
	}
	if err := r.guard(leased, conn, 8192); err != nil {
		return NativeMemberProfileSnapshot{}, err
	}
	return out, nil
}

// Latest DAL has thirteen parameters: SmallInt sex/age, BigInt userid, and
// NVarChar text without explicit Size. Do not inherit the old hard text limits.
func PlanNativeMemberProfileDetails(values map[string]legacy.Text, cityLimit int) (NativeMemberProfileMutation, error) {
	if cityLimit < 0 {
		return NativeMemberProfileMutation{}, &NativeMemberProfileInputError{Field: "city", Code: "invalid"}
	}
	var m auth.WAPUserModel
	access := auth.WAPUserModelAccessors()
	for _, name := range []string{"sex", "age"} {
		value, ok := values[name]
		if !ok || value == nil {
			return NativeMemberProfileMutation{}, &NativeMemberProfileInputError{Field: name, Code: "required"}
		}
		n, err := legacy.ParseCLRInt64ZhCN(value)
		if err != nil {
			return NativeMemberProfileMutation{}, &NativeMemberProfileInputError{Field: name, Code: "integer"}
		}
		if n < math.MinInt16 || n > math.MaxInt16 {
			return NativeMemberProfileMutation{}, &NativeMemberProfileInputError{Field: name, Code: "invalid"}
		}
		if err := access.SetNumber(&m, name, n); err != nil {
			return NativeMemberProfileMutation{}, err
		}
	}
	for _, name := range []string{"mobile", "email", "remark", "shenggao", "tizhong", "xingzuo", "fenfuo", "zhiye", "city"} {
		value, ok := values[name]
		if !ok || value == nil {
			return NativeMemberProfileMutation{}, &NativeMemberProfileInputError{Field: name, Code: "required"}
		}
		if name == "remark" && len(value) > 200 {
			value = slices.Clone(value[:200])
		}
		if name == "city" && len(value) > cityLimit {
			value = slices.Clone(value[:cityLimit])
		}
		if err := access.SetText(&m, name, value); err != nil {
			return NativeMemberProfileMutation{}, err
		}
	}
	hobbies, h := values["aihao"]
	qq, q := values["qq"]
	if !h || !q || hobbies == nil || qq == nil {
		return NativeMemberProfileMutation{}, ErrNativeMemberProfileInput
	}
	aihao := append(slices.Clone(hobbies), '_')
	aihao = append(aihao, qq...)
	if err := access.SetText(&m, "aihao", aihao); err != nil {
		return NativeMemberProfileMutation{}, err
	}
	slots, err := snapshotWAPUserPersonal(&m)
	if err != nil {
		return NativeMemberProfileMutation{}, err
	}
	mutation := NativeMemberProfileMutation{kind: "details", names: slices.Clone(wapUserPersonalNames[:12])}
	for index, value := range slots[:12] {
		cell := sql.NullString{}
		switch v := value.(type) {
		case int64:
			cell = sql.NullString{String: strconv.FormatInt(v, 10), Valid: true}
		case legacy.Text:
			if v != nil {
				if !replyAddWellFormed(v) {
					return NativeMemberProfileMutation{}, &NativeMemberProfileInputError{Field: mutation.names[index], Code: "invalid"}
				}
				cell = sql.NullString{String: v.String(), Valid: true}
			}
		case nil:
		default:
			return NativeMemberProfileMutation{}, ErrNativeMemberProfileDependency
		}
		mutation.values = append(mutation.values, cell)
	}
	return mutation, nil
}

func PlanNativeMemberProfilePassword(snapshot NativeMemberProfileSnapshot, old, password, repeat legacy.Text) (NativeMemberProfileMutation, string, error) {
	if err := nativeMemberProfileIdentity(snapshot); err != nil {
		return NativeMemberProfileMutation{}, "", err
	}
	if old == nil || password == nil || repeat == nil {
		return NativeMemberProfileMutation{}, "", ErrNativeMemberProfileInput
	}
	if len(password.Trim()) == 0 {
		return NativeMemberProfileMutation{}, "NULL", nil
	}
	if !slices.Equal(password.Trim(), repeat.Trim()) {
		return NativeMemberProfileMutation{}, "TWOERR", nil
	}
	stored := snapshot.member.Record().Password
	matched := slices.Equal(stored, old)
	if !matched {
		left, err := legacy.CLRLowerZhCN(stored)
		if err != nil {
			return NativeMemberProfileMutation{}, "", err
		}
		digest, err := legacy.MD5Text(old)
		if err != nil {
			return NativeMemberProfileMutation{}, "", err
		}
		right, err := legacy.CLRLowerZhCN(digest)
		if err != nil {
			return NativeMemberProfileMutation{}, "", err
		}
		matched = slices.Equal(left, right)
	}
	if !matched {
		return NativeMemberProfileMutation{}, "OLDERR", nil
	}
	digest, err := legacy.MD5Text(password)
	if err != nil {
		return NativeMemberProfileMutation{}, "", err
	}
	return NativeMemberProfileMutation{kind: "password", names: []string{"password", "SidTimeOut"}, values: []sql.NullString{{String: digest.String(), Valid: true}, {}}}, "", nil
}

func PlanNativeMemberProfileSignature(value legacy.Text, limit int) (NativeMemberProfileMutation, error) {
	if limit < 0 || value == nil {
		return NativeMemberProfileMutation{}, ErrNativeMemberProfileInput
	}
	if len(value) > limit {
		value = slices.Clone(value[:limit])
	}
	if !replyAddWellFormed(value) {
		return NativeMemberProfileMutation{}, ErrNativeMemberProfileInput
	}
	return NativeMemberProfileMutation{kind: "signature", names: []string{"remark"}, values: []sql.NullString{{String: value.String(), Valid: true}}}, nil
}

// Latest order is first Substring15, NULL, site-local uniqueness (including
// self), THEN Version48 left. The command leaf completes the final step only
// after the original uniqueness query, and repeats absence inside the CAS DML.
func PlanNativeMemberProfileNickname(value legacy.Text, limit int, allowRepeat bool) (NativeMemberProfileMutation, string, string, error) {
	if value == nil {
		return NativeMemberProfileMutation{}, "", "", ErrNativeMemberProfileInput
	}
	if len(value) > 15 {
		value = slices.Clone(value[:15])
	}
	if len(value.Trim()) == 0 {
		return NativeMemberProfileMutation{}, value.String(), "NULL", nil
	}
	if !replyAddWellFormed(value) {
		return NativeMemberProfileMutation{}, "", "", ErrNativeMemberProfileInput
	}
	candidate := value.String()
	return NativeMemberProfileMutation{kind: "nickname", names: []string{"nickname"}, values: []sql.NullString{{String: candidate, Valid: true}}, nicknameCandidate: candidate, nicknameLimit: limit, checkNickname: !allowRepeat}, candidate, "", nil
}

func nativeMemberProfileFinalizeNickname(m NativeMemberProfileMutation) (NativeMemberProfileMutation, error) {
	if m.kind != "nickname" {
		return m, nil
	}
	if m.nicknameLimit < 0 {
		return NativeMemberProfileMutation{}, ErrNativeMemberProfileInput
	}
	value := legacy.TextFromString(m.nicknameCandidate)
	if len(value) > m.nicknameLimit {
		value = slices.Clone(value[:m.nicknameLimit])
	}
	if !replyAddWellFormed(value) {
		return NativeMemberProfileMutation{}, ErrNativeMemberProfileInput
	}
	m.values = []sql.NullString{{String: value.String(), Valid: true}}
	return m, nil
}

func PlanNativeMemberProfileAvatar(sysimg, custom legacy.Text) (NativeMemberProfileMutation, error) {
	if sysimg == nil || custom == nil {
		return NativeMemberProfileMutation{}, ErrNativeMemberProfileInput
	}
	value := slices.Clone(custom)
	if len(value) == 0 {
		value = append(slices.Clone(sysimg), legacy.TextFromString(".gif")...)
	}
	if !replyAddWellFormed(value) {
		return NativeMemberProfileMutation{}, ErrNativeMemberProfileInput
	}
	return NativeMemberProfileMutation{kind: "avatar", names: []string{"headimg"}, values: []sql.NullString{{String: value.String(), Valid: true}}}, nil
}

func nativeMemberProfileMutationSQL(snapshot NativeMemberProfileSnapshot, mutation NativeMemberProfileMutation) (string, []any, int64, []sql.NullString, error) {
	if err := nativeMemberProfileIdentity(snapshot); err != nil {
		return "", nil, 0, nil, err
	}
	var allowed []string
	switch mutation.kind {
	case "details":
		allowed = wapUserPersonalNames[:12]
	case "signature":
		allowed = []string{"remark"}
	case "nickname":
		allowed = []string{"nickname"}
	case "avatar":
		allowed = []string{"headimg"}
	case "password":
		allowed = []string{"password", "SidTimeOut"}
	default:
		return "", nil, 0, nil, ErrNativeMemberProfileDependency
	}
	if !slices.Equal(allowed, mutation.names) || len(mutation.values) != len(allowed) {
		return "", nil, 0, nil, ErrNativeMemberProfileDependency
	}
	if mutation.kind == "nickname" {
		candidate := legacy.TextFromString(mutation.nicknameCandidate)
		final, err := nativeMemberProfileFinalizeNickname(mutation)
		if mutation.nicknameCandidate == "" || len(candidate) > 15 || len(candidate.Trim()) == 0 || err != nil || !slices.Equal(final.values, mutation.values) {
			return "", nil, 0, nil, ErrNativeMemberProfileDependency
		}
	}
	assignments, args, expected := []string{}, []any{}, slices.Clone(snapshot.cells)
	packet := int64(8192)
	add := func(cell sql.NullString) error {
		if int64(len(cell.String)) > (math.MaxInt64-packet-64)/2 {
			return ErrNativeMemberProfileInput
		}
		packet += int64(len(cell.String))*2 + 64
		if cell.Valid {
			args = append(args, cell.String)
		} else {
			args = append(args, nil)
		}
		return nil
	}
	a := snapshot.member.Record()
	alias, join := "", ""
	if mutation.kind == "nickname" && mutation.checkNickname {
		alias = "t."
		join = " AS t LEFT JOIN `user` AS n ON n.`siteid`=? AND n.`nickname`=?"
		args = append(args, a.SiteID)
		if err := add(sql.NullString{String: mutation.nicknameCandidate, Valid: true}); err != nil {
			return "", nil, 0, nil, err
		}
	}
	for i, name := range mutation.names {
		index := nativeMemberProfileColumn(snapshot.columns, name)
		if index < 0 {
			return "", nil, 0, nil, ErrNativeMemberProfileDependency
		}
		assignments = append(assignments, alias+"`"+snapshot.columns[index]+"`=?")
		expected[index] = mutation.values[i]
		if err := add(mutation.values[i]); err != nil {
			return "", nil, 0, nil, err
		}
	}
	args = append(args, a.UserID, a.SiteID)
	query := "UPDATE `user`" + join + " SET " + strings.Join(assignments, ",") + " WHERE " + alias + "`userid`=? AND " + alias + "`siteid`=? AND " + alias + "`LockUser`<>1"
	if join != "" {
		query += " AND n.`userid` IS NULL"
	}
	for i, column := range snapshot.columns {
		query += " AND BINARY " + alias + "`" + column + "` <=> BINARY ?"
		if err := add(snapshot.cells[i]); err != nil {
			return "", nil, 0, nil, err
		}
	}
	if packet > math.MaxInt64-int64(len(query)) {
		return "", nil, 0, nil, ErrNativeMemberProfileInput
	}
	return query, args, packet + int64(len(query)), expected, nil
}

func (r *NativeMemberProfileRepository) WriteNativeMemberProfile(ctx context.Context, snapshot NativeMemberProfileSnapshot, mutation NativeMemberProfileMutation) (receipt NativeMemberProfileReceipt, err error) {
	receipt.Kind, receipt.State = mutation.kind, "failed"
	if r == nil || ctx == nil || !slices.Equal(snapshot.columns, r.columns) {
		return receipt, ErrNativeMemberProfileDependency
	}
	if err := nativeMemberProfileIdentity(snapshot); err != nil {
		return receipt, err
	}
	a := snapshot.member.Record()
	receipt.UserID, receipt.SiteID = a.UserID, a.SiteID
	conn, leased, cancel, err := r.pool.OpenCommand(ctx)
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
	return r.writeOnLease(leased, conn, snapshot, mutation)
}

func (r *NativeMemberProfileRepository) writeOnLease(leased context.Context, conn *sql.Conn, snapshot NativeMemberProfileSnapshot, mutation NativeMemberProfileMutation) (receipt NativeMemberProfileReceipt, err error) {
	receipt.Kind, receipt.State = mutation.kind, "failed"
	if r == nil || leased == nil || conn == nil || !slices.Equal(snapshot.columns, r.columns) {
		return receipt, ErrNativeMemberProfileDependency
	}
	if err := nativeMemberProfileIdentity(snapshot); err != nil {
		return receipt, err
	}
	a := snapshot.member.Record()
	receipt.UserID, receipt.SiteID = a.UserID, a.SiteID
	defer func() {
		if err != nil && receipt.Attempted && !receipt.ReadBackVerified && receipt.State != "not_matched" {
			receipt.State = "unconfirmed"
			err = errors.Join(ErrNativeMemberProfileUnconfirmed, err)
		}
	}()
	if err := r.guard(leased, conn, 8192); err != nil {
		return receipt, err
	}
	current, err := nativeAdminDirectReadUserSnapshot(leased, conn, r.columns, a.SiteID, a.UserID)
	if err != nil {
		return receipt, err
	}
	if !slices.Equal(current, snapshot.cells) {
		return receipt, ErrNativeMemberProfileConflict
	}
	if err := nativeMemberProfileIdentity(NativeMemberProfileSnapshot{member: snapshot.member, columns: r.columns, cells: current}); err != nil {
		return receipt, err
	}
	if mutation.kind == "nickname" && mutation.checkNickname {
		rows, err := conn.QueryContext(leased, "SELECT `userid` FROM `user` WHERE `siteid`=? AND `nickname`=? LIMIT 1", a.SiteID, mutation.nicknameCandidate)
		if err != nil {
			return receipt, err
		}
		columns, err := rows.Columns()
		if err != nil || !slices.Equal(columns, []string{"userid"}) {
			return receipt, errors.Join(err, rows.Close(), ErrNativeMemberProfileDependency)
		}
		exists := rows.Next()
		if exists {
			var id sql.NullInt64
			if err := rows.Scan(&id); err != nil || !id.Valid || id.Int64 <= 0 {
				return receipt, errors.Join(err, rows.Close(), ErrNativeMemberProfileDependency)
			}
			if rows.Next() {
				return receipt, errors.Join(rows.Close(), ErrNativeMemberProfileDependency)
			}
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return receipt, err
		}
		if exists {
			receipt.State = "nickname_exists"
			return receipt, ErrNativeMemberProfileNicknameExists
		}
	}
	mutation, err = nativeMemberProfileFinalizeNickname(mutation)
	if err != nil {
		return receipt, err
	}
	query, args, packet, expected, err := nativeMemberProfileMutationSQL(snapshot, mutation)
	if err != nil {
		return receipt, err
	}
	if err := r.guard(leased, conn, packet); err != nil {
		return receipt, err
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
	// Autocommit is proven on this lease. Keep this evidence sticky even if
	// later readback, schema, or lease-close fails; never auto-retry a write.
	receipt.Committed, receipt.State = true, "committed"
	after, err := nativeAdminDirectReadUserSnapshot(leased, conn, r.columns, a.SiteID, a.UserID)
	if err != nil || !slices.Equal(after, expected) {
		return receipt, errors.Join(ErrNativeMemberProfileConflict, err)
	}
	receipt.ReadBackVerified, receipt.State = true, "verified"
	receipt.PasswordSessionsInvalidated = mutation.kind == "password" && !after[nativeMemberProfileColumn(r.columns, "SidTimeOut")].Valid
	if err := r.guard(leased, conn, 8192); err != nil {
		return receipt, err
	}
	return receipt, nil
}

var _ NativeMemberProfileStore = (*NativeMemberProfileRepository)(nil)
