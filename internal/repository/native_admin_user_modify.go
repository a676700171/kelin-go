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
)

var ErrNativeAdminUserModify = errors.New("native admin user modify dependency unavailable")
var ErrNativeAdminUserModifyDenied = errors.New("native admin user modify authorization changed")
var ErrNativeAdminUserModifyConflict = errors.New("native admin user modify snapshot changed")
var ErrNativeAdminUserModifyUnconfirmed = errors.New("native admin user modify write unconfirmed; do not retry")

type NativeAdminUserModifyAdmission struct {
	ScopeSiteID, ActorSiteID, ActorID, OwnerID, TargetID, TargetSiteID int64
	ActorRole, ActorPassword, OwnerPassword                            string
}

func (a NativeAdminUserModifyAdmission) valid() bool {
	return a.ScopeSiteID > 0 && a.ActorSiteID > 0 && a.ActorID > 0 && a.OwnerID == a.ScopeSiteID && a.TargetID > 0 && a.TargetSiteID > 0 &&
		(a.ActorRole == "00" || a.ActorRole == "01") && (a.ActorRole == "00" || a.ActorSiteID == a.ScopeSiteID && a.TargetSiteID == a.ScopeSiteID)
}

// The page producer binds this to its held Session/proof and original
// CheckUserRight result. The reservation remains valid across endogenous edits.
type NativeAdminUserModifyAuthorize func(context.Context, AdminManagedUser, string) (NativeAdminUserModifyAdmission, error)

type NativeAdminUserModifySnapshot struct {
	owner *NativeAdminUserModifyRepository
	user  []sql.NullString
	card  []sql.NullString
}

func (s NativeAdminUserModifySnapshot) User() (AdminManagedUser, error) {
	if s.owner == nil || len(s.user) != len(s.owner.columns) || len(s.user) < 2 {
		return AdminManagedUser{}, ErrNativeAdminUserModify
	}
	id, err := strconv.ParseInt(s.user[0].String, 10, 64)
	if err != nil || id <= 0 || !s.user[0].Valid {
		return AdminManagedUser{}, ErrNativeAdminUserModifyConflict
	}
	site, err := strconv.ParseInt(s.user[1].String, 10, 64)
	if err != nil || site <= 0 || !s.user[1].Valid {
		return AdminManagedUser{}, ErrNativeAdminUserModifyConflict
	}
	user := AdminManagedUser{UserID: id, SiteID: site, Values: map[string]string{}}
	for _, name := range append(slices.Clone(adminUserProfileColumns), "RegTime", "LastLoginTime", "LastLoginIP") {
		i := nativeMemberProfileColumn(s.owner.columns, name)
		if i < 0 {
			return AdminManagedUser{}, ErrNativeAdminUserModify
		}
		if s.user[i].Valid {
			user.Values[name] = s.user[i].String
		}
	}
	i, e := nativeMemberProfileColumn(s.owner.columns, "SessionTimeout"), nativeMemberProfileColumn(s.owner.columns, "endTime")
	if i < 0 || e < 0 {
		return AdminManagedUser{}, ErrNativeAdminUserModify
	}
	expiry, err := nativeAdminUserAccessExpirySnapshot(id, site, s.user[i], s.user[e])
	if err != nil {
		return AdminManagedUser{}, err
	}
	user.AccessExpiry = &expiry
	if expiry.RawEndTime.Valid {
		user.Values["endTime"] = expiry.RawEndTime.String[:19]
	}
	return user, nil
}

func (s NativeAdminUserModifySnapshot) Card() map[string]string {
	card := map[string]string{}
	for i, column := range nativeMemberProfileCardColumns {
		if len(s.card) == len(nativeMemberProfileCardColumns) && s.card[i].Valid {
			card[column] = s.card[i].String
		}
	}
	return card
}

type NativeAdminUserModifyRepository struct {
	pool      NativeAdminDirectPool
	userGuard *NativeMemberProfileRepository
	cardDDL   string
	columns   []string
}

func (r *NativeAdminUserModifyRepository) UsesNativeAdminDirectPool(pool NativeAdminDirectPool) bool {
	return r != nil && r.pool == pool
}

func NewNativeAdminUserModifyRepository(pool NativeAdminDirectPool, userSchema NativeAdminUserBulkLockSchema, cardDDL string) (*NativeAdminUserModifyRepository, error) {
	guard, err := NewNativeMemberProfileRepository(pool, userSchema)
	if err != nil {
		return nil, err
	}
	if !nativeMemberProfileAuxiliaryDDLMatches("card", cardDDL) {
		return nil, ErrNativeAdminUserModify
	}
	for _, name := range append(slices.Clone(adminUserProfileColumns), "RegTime", "LastLoginTime", "LastLoginIP") {
		if nativeMemberProfileColumn(guard.columns, name) < 0 {
			return nil, ErrNativeAdminUserModify
		}
	}
	return &NativeAdminUserModifyRepository{pool: pool, userGuard: guard, cardDDL: cardDDL, columns: slices.Clone(guard.columns)}, nil
}

func CaptureNativeAdminUserModifyCardDDL(ctx context.Context, pool NativeAdminDirectPool) (ddl string, err error) {
	conn, leased, cancel, err := pool.OpenRead(ctx)
	defer cancel()
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, conn.Close()) }()
	var name string
	if err = conn.QueryRowContext(leased, "SHOW CREATE TABLE `wap_card`").Scan(&name, &ddl); err != nil {
		return "", err
	}
	if name != "wap_card" || !nativeMemberProfileAuxiliaryDDLMatches("card", ddl) {
		return "", ErrNativeAdminUserModify
	}
	return ddl, nil
}

func (r *NativeAdminUserModifyRepository) guard(ctx context.Context, conn *sql.Conn, packet int64) error {
	if r == nil || r.userGuard == nil {
		return ErrNativeAdminUserModify
	}
	aux := &NativeMemberProfileAuxiliaryRepository{owner: r.userGuard, schema: NativeMemberProfileAuxiliarySchema{CardDDL: r.cardDDL}}
	return aux.guard(ctx, conn, "card", packet)
}

func nativeAdminUserModifyReadRow(ctx context.Context, conn *sql.Conn, table string, columns []string, id int64) (cells []sql.NullString, err error) {
	if (table != "user" && table != "wap_card") || id <= 0 {
		return nil, ErrNativeAdminUserModify
	}
	query := "SELECT " + nativeAdminDirectAccountProjection(columns) + " FROM `" + table + "` WHERE `userid`=? LIMIT 2"
	rows, err := conn.QueryContext(ctx, query, id)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	actual, err := rows.Columns()
	if err != nil || !slices.Equal(actual, columns) {
		return nil, errors.Join(ErrNativeAdminUserModify, err)
	}
	for rows.Next() {
		if cells != nil {
			return nil, ErrNativeAdminUserModifyConflict
		}
		cells = make([]sql.NullString, len(columns))
		dest := make([]any, len(cells))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		if !cells[0].Valid || cells[0].String != strconv.FormatInt(id, 10) {
			return nil, ErrNativeAdminUserModifyConflict
		}
		for _, cell := range cells {
			if cell.Valid && !utf8.ValidString(cell.String) {
				return nil, ErrNativeAdminUserModify
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return cells, ctx.Err()
}

func (r *NativeAdminUserModifyRepository) Read(ctx context.Context, id, scopeSite int64, super bool) (out NativeAdminUserModifySnapshot, err error) {
	if r == nil || id <= 0 || scopeSite <= 0 {
		return out, ErrNativeAdminUserModify
	}
	conn, leased, cancel, err := r.pool.OpenRead(ctx)
	defer cancel()
	if err != nil {
		return out, err
	}
	defer func() { err = errors.Join(err, conn.Close()) }()
	if err := r.guard(leased, conn, 8192); err != nil {
		return out, err
	}
	user, err := nativeAdminUserModifyReadRow(leased, conn, "user", r.columns, id)
	if err != nil {
		return out, err
	}
	if user == nil {
		return out, sql.ErrNoRows
	}
	if !super && user[1] != (sql.NullString{String: strconv.FormatInt(scopeSite, 10), Valid: true}) {
		return out, ErrNativeAdminUserModifyDenied
	}
	card, err := nativeAdminUserModifyReadRow(leased, conn, "wap_card", nativeMemberProfileCardColumns, id)
	if err != nil {
		return out, err
	}
	out = NativeAdminUserModifySnapshot{owner: r, user: slices.Clone(user), card: slices.Clone(card)}
	_, err = out.User()
	return out, err
}

type NativeAdminUserModifyReceipt struct {
	ExpiryAttempted, ExpiryConfirmed, ProfileAttempted, ProfileConfirmed, CardAttempted, CardConfirmed bool
	Complete, Unconfirmed                                                                              bool
	FailureStage                                                                                       string
	Snapshot                                                                                           NativeAdminUserModifySnapshot
}

func nativeAdminUserModifyAppendSnapshot(query string, args []any, alias string, columns []string, cells []sql.NullString) (string, []any, error) {
	if len(columns) != len(cells) {
		return "", nil, ErrNativeAdminUserModify
	}
	for i, column := range columns {
		query += " AND BINARY " + alias + ".`" + column + "` <=> BINARY ?"
		if cells[i].Valid {
			args = append(args, cells[i].String)
		} else {
			args = append(args, nil)
		}
	}
	return query, args, nil
}

func nativeAdminUserModifyPacket(query string, args []any) (int64, error) {
	packet := int64(8192 + len(query))
	for _, value := range args {
		if value == nil {
			continue
		}
		text := fmt.Sprint(value)
		if int64(len(text)) > (math.MaxInt64-packet-64)/2 {
			return 0, ErrNativeAdminUserModify
		}
		packet += int64(len(text))*2 + 64
	}
	return packet, nil
}

func nativeAdminUserModifyUserSQL(columns []string, target, actor, owner []sql.NullString, a NativeAdminUserModifyAdmission, changes map[string]any, expiry bool) (string, []any, error) {
	if !a.valid() || len(changes) == 0 {
		return "", nil, ErrNativeAdminUserModifyDenied
	}
	sets := []string{}
	args := []any{a.ActorID, a.OwnerID}
	for _, column := range append(slices.Clone(adminUserWritableColumns), "endTime") {
		if value, ok := changes[column]; ok {
			if (column == "endTime") != expiry || nativeMemberProfileColumn(columns, column) < 0 {
				return "", nil, ErrNativeAdminUserModify
			}
			sets = append(sets, "t.`"+column+"`=?")
			args = append(args, value)
		}
	}
	if len(sets) != len(changes) {
		return "", nil, ErrNativeAdminUserModify
	}
	query := "UPDATE `user` AS t JOIN `user` AS a ON a.`userid`=? JOIN `user` AS o ON o.`userid`=? SET " + strings.Join(sets, ",") + " WHERE t.`userid`=? AND t.`siteid`=?"
	args = append(args, a.TargetID, a.TargetSiteID)
	var err error
	for _, row := range []struct {
		alias string
		cells []sql.NullString
	}{{"t", target}, {"a", actor}, {"o", owner}} {
		query, args, err = nativeAdminUserModifyAppendSnapshot(query, args, row.alias, columns, row.cells)
		if err != nil {
			return "", nil, err
		}
	}
	return query, args, nil
}

func nativeAdminUserModifyExpected(columns []string, before []sql.NullString, changes map[string]any) ([]sql.NullString, error) {
	expected := slices.Clone(before)
	for name, value := range changes {
		i := nativeMemberProfileColumn(columns, name)
		if i < 0 {
			return nil, ErrNativeAdminUserModify
		}
		text := fmt.Sprint(value)
		if date, ok := value.(time.Time); ok {
			text = date.In(time.FixedZone("business", 8*60*60)).Round(time.Millisecond).Format("2006-01-02 15:04:05.000")
		}
		expected[i] = sql.NullString{String: text, Valid: value != nil}
	}
	return expected, nil
}

func nativeAdminUserModifyAuthority(columns []string, actor, owner []sql.NullString, a NativeAdminUserModifyAdmission) error {
	if !a.valid() {
		return ErrNativeAdminUserModifyDenied
	}
	if err := nativeAdminUserBulkAuthorityCells(columns, actor, a.ActorSiteID, a.ActorID, a.ActorRole); err != nil {
		return err
	}
	if err := nativeAdminUserBulkAuthorityCells(columns, owner, a.ScopeSiteID, a.OwnerID, ""); err != nil {
		return err
	}
	i := nativeMemberProfileColumn(columns, "password")
	if i < 0 || actor[i].String != a.ActorPassword || owner[i].String != a.OwnerPassword {
		return ErrNativeAdminUserModifyDenied
	}
	return nil
}

// Save keeps the original expiry -> profile -> card partial-write order. It
// never retries, wraps the sequence in a transaction, or rewrites money/RMB.
func (r *NativeAdminUserModifyRepository) Save(ctx context.Context, before NativeAdminUserModifySnapshot, changes map[string]any, card map[string]string, expiry *time.Time, now time.Time, authorize NativeAdminUserModifyAuthorize) (receipt NativeAdminUserModifyReceipt, err error) {
	receipt.Snapshot = before
	if r == nil || before.owner != r || authorize == nil || ctx == nil || len(changes) == 0 {
		return receipt, ErrNativeAdminUserModify
	}
	user, err := before.User()
	if err != nil {
		return receipt, err
	}
	proposed := user.Values["managerlvl"]
	if value, ok := changes["managerlvl"]; ok {
		proposed, ok = value.(string)
		if !ok {
			return receipt, ErrNativeAdminUserModify
		}
	}
	a, err := authorize(ctx, user, proposed)
	if err != nil || !a.valid() || a.TargetID != user.UserID || a.TargetSiteID != user.SiteID {
		return receipt, errors.Join(ErrNativeAdminUserModifyDenied, err)
	}
	conn, leased, cancel, err := r.pool.OpenCommand(ctx)
	defer cancel()
	if err != nil {
		return receipt, err
	}
	defer func() {
		if closeErr := conn.Close(); closeErr != nil {
			err = errors.Join(err, closeErr)
			receipt.Complete = false
			if receipt.ExpiryAttempted || receipt.ProfileAttempted || receipt.CardAttempted {
				receipt.Unconfirmed = true
				err = errors.Join(ErrNativeAdminUserModifyUnconfirmed, err)
			}
		}
	}()
	return r.saveOnLease(leased, conn, before, changes, card, expiry, now, authorize, user, proposed, a)
}

func (r *NativeAdminUserModifyRepository) saveOnLease(leased context.Context, conn *sql.Conn, before NativeAdminUserModifySnapshot, changes map[string]any, card map[string]string, expiry *time.Time, now time.Time, authorize NativeAdminUserModifyAuthorize, user AdminManagedUser, proposed string, a NativeAdminUserModifyAdmission) (receipt NativeAdminUserModifyReceipt, err error) {
	receipt.Snapshot = before
	if r == nil || before.owner != r || conn == nil || leased == nil || authorize == nil || !a.valid() {
		return receipt, ErrNativeAdminUserModify
	}
	if err := r.guard(leased, conn, 8192); err != nil {
		return receipt, err
	}
	actor, err := nativeAdminDirectReadUserSnapshot(leased, conn, r.columns, a.ActorSiteID, a.ActorID)
	if err != nil {
		return receipt, err
	}
	owner, err := nativeAdminDirectReadUserSnapshot(leased, conn, r.columns, a.ScopeSiteID, a.OwnerID)
	if err != nil {
		return receipt, err
	}
	if err := nativeAdminUserModifyAuthority(r.columns, actor, owner, a); err != nil {
		return receipt, err
	}
	target := slices.Clone(before.user)
	writeUser := func(stage string, mutation map[string]any, dateOnly bool) error {
		receipt.FailureStage = stage
		current, err := nativeAdminUserModifyReadRow(leased, conn, "user", r.columns, a.TargetID)
		if err != nil || !slices.Equal(current, target) {
			return errors.Join(ErrNativeAdminUserModifyConflict, err)
		}
		query, args, err := nativeAdminUserModifyUserSQL(r.columns, target, actor, owner, a, mutation, dateOnly)
		if err != nil {
			return err
		}
		packet, err := nativeAdminUserModifyPacket(query, args)
		if err != nil {
			return err
		}
		if check, err := authorize(leased, user, proposed); err != nil || check != a {
			return errors.Join(ErrNativeAdminUserModifyDenied, err)
		}
		if err := r.guard(leased, conn, packet); err != nil {
			return err
		}
		if dateOnly {
			receipt.ExpiryAttempted = true
		} else {
			receipt.ProfileAttempted = true
		}
		written, err := conn.ExecContext(leased, query, args...)
		if err != nil || written == nil {
			receipt.Unconfirmed = true
			return errors.Join(ErrNativeAdminUserModifyUnconfirmed, err)
		}
		matched, err := written.RowsAffected()
		if err != nil || matched < 0 || matched > 1 {
			receipt.Unconfirmed = true
			return errors.Join(ErrNativeAdminUserModifyUnconfirmed, err)
		}
		if matched != 1 {
			return ErrNativeAdminUserModifyConflict
		}
		expected, err := nativeAdminUserModifyExpected(r.columns, target, mutation)
		if err != nil {
			receipt.Unconfirmed = true
			return err
		}
		fresh, err := nativeAdminUserModifyReadRow(leased, conn, "user", r.columns, a.TargetID)
		if err != nil || !slices.Equal(fresh, expected) {
			receipt.Unconfirmed = true
			return errors.Join(ErrNativeAdminUserModifyUnconfirmed, err)
		}
		target = fresh
		if a.TargetID == a.ActorID {
			actor = slices.Clone(fresh)
		}
		if a.TargetID == a.OwnerID {
			owner = slices.Clone(fresh)
		}
		if dateOnly {
			receipt.ExpiryConfirmed = true
		} else {
			receipt.ProfileConfirmed = true
		}
		receipt.Snapshot = NativeAdminUserModifySnapshot{owner: r, user: slices.Clone(target), card: slices.Clone(before.card)}
		return nil
	}
	if expiry != nil && user.UserID != user.SiteID {
		if dateErr := writeUser("expiry", map[string]any{"endTime": *expiry}, true); dateErr != nil {
			// The original date catch proceeds to the profile/card. Continue only
			// if the current full target can be read and authorization is unchanged.
			fresh, readErr := nativeAdminUserModifyReadRow(leased, conn, "user", r.columns, a.TargetID)
			if readErr != nil || fresh == nil {
				return receipt, errors.Join(dateErr, readErr)
			}
			expected, expectedErr := nativeAdminUserModifyExpected(r.columns, target, map[string]any{"endTime": *expiry})
			if expectedErr != nil || !slices.Equal(fresh, target) && !slices.Equal(fresh, expected) {
				return receipt, errors.Join(dateErr, expectedErr, ErrNativeAdminUserModifyConflict)
			}
			target = fresh
			if a.TargetID == a.ActorID {
				actor = slices.Clone(fresh)
			}
			if a.TargetID == a.OwnerID {
				owner = slices.Clone(fresh)
			}
		}
	}
	if err := writeUser("profile", changes, false); err != nil {
		return receipt, err
	}
	if card != nil {
		receipt.FailureStage = "card"
		if err := r.saveCard(leased, conn, before, target, actor, owner, a, card, now, authorize, user, proposed, &receipt); err != nil {
			return receipt, err
		}
	}
	receipt.Complete = receipt.ProfileConfirmed && (card == nil || receipt.CardConfirmed) && !receipt.Unconfirmed
	if receipt.Complete {
		receipt.FailureStage = ""
	}
	return receipt, nil
}

func (r *NativeAdminUserModifyRepository) saveCard(ctx context.Context, conn *sql.Conn, before NativeAdminUserModifySnapshot, target, actor, owner []sql.NullString, a NativeAdminUserModifyAdmission, card map[string]string, now time.Time, authorize NativeAdminUserModifyAuthorize, user AdminManagedUser, proposed string, receipt *NativeAdminUserModifyReceipt) error {
	current, err := nativeAdminUserModifyReadRow(ctx, conn, "wap_card", nativeMemberProfileCardColumns, a.TargetID)
	if err != nil || !slices.Equal(current, before.card) {
		return errors.Join(ErrNativeAdminUserModifyConflict, err)
	}
	columns := append(slices.Clone(adminUserCardColumns), "addtime")
	values := make([]any, 0, len(columns))
	for _, column := range adminUserCardColumns {
		values = append(values, card[column])
	}
	values = append(values, now.In(time.FixedZone("business", 8*60*60)).Round(time.Millisecond).Format("2006-01-02 15:04:05.000"))
	query := ""
	args := []any{}
	if current == nil {
		query = "INSERT INTO `wap_card` (`userid`,`" + strings.Join(columns, "`,`") + "`) SELECT t.`userid`" + strings.Repeat(",?", len(values)) + " FROM `user` AS t JOIN `user` AS a ON a.`userid`=? JOIN `user` AS o ON o.`userid`=? WHERE t.`userid`=? AND t.`siteid`=?"
		args = append(args, values...)
		args = append(args, a.ActorID, a.OwnerID, a.TargetID, a.TargetSiteID)
	} else {
		sets := []string{}
		for _, column := range columns {
			sets = append(sets, "c.`"+column+"`=?")
		}
		query = "UPDATE `wap_card` AS c JOIN `user` AS t ON t.`userid`=c.`userid` JOIN `user` AS a ON a.`userid`=? JOIN `user` AS o ON o.`userid`=? SET " + strings.Join(sets, ",") + " WHERE c.`userid`=? AND t.`siteid`=?"
		args = append(args, a.ActorID, a.OwnerID)
		args = append(args, values...)
		args = append(args, a.TargetID, a.TargetSiteID)
		query, args, err = nativeAdminUserModifyAppendSnapshot(query, args, "c", nativeMemberProfileCardColumns, current)
		if err != nil {
			return err
		}
	}
	for _, row := range []struct {
		alias string
		cells []sql.NullString
	}{{"t", target}, {"a", actor}, {"o", owner}} {
		query, args, err = nativeAdminUserModifyAppendSnapshot(query, args, row.alias, r.columns, row.cells)
		if err != nil {
			return err
		}
	}
	packet, err := nativeAdminUserModifyPacket(query, args)
	if err != nil {
		return err
	}
	if check, err := authorize(ctx, user, proposed); err != nil || check != a {
		return errors.Join(ErrNativeAdminUserModifyDenied, err)
	}
	if err := r.guard(ctx, conn, packet); err != nil {
		return err
	}
	receipt.CardAttempted = true
	result, err := conn.ExecContext(ctx, query, args...)
	if err != nil || result == nil {
		receipt.Unconfirmed = true
		return errors.Join(ErrNativeAdminUserModifyUnconfirmed, err)
	}
	matched, err := result.RowsAffected()
	if err != nil || matched < 0 || matched > 1 {
		receipt.Unconfirmed = true
		return errors.Join(ErrNativeAdminUserModifyUnconfirmed, err)
	}
	if matched != 1 {
		return ErrNativeAdminUserModifyConflict
	}
	fresh, err := nativeAdminUserModifyReadRow(ctx, conn, "wap_card", nativeMemberProfileCardColumns, a.TargetID)
	if err != nil || fresh == nil {
		receipt.Unconfirmed = true
		return errors.Join(ErrNativeAdminUserModifyUnconfirmed, err)
	}
	expected := slices.Clone(current)
	if expected == nil {
		expected = make([]sql.NullString, len(nativeMemberProfileCardColumns))
		expected[0] = sql.NullString{String: strconv.FormatInt(a.TargetID, 10), Valid: true}
		expected[len(expected)-1] = sql.NullString{String: "0", Valid: true}
	}
	mutation := map[string]any{}
	for i, column := range columns {
		mutation[column] = values[i]
	}
	expected, err = nativeAdminUserModifyExpected(nativeMemberProfileCardColumns, expected, mutation)
	if err != nil || !slices.Equal(fresh, expected) {
		receipt.Unconfirmed = true
		return errors.Join(ErrNativeAdminUserModifyUnconfirmed, err)
	}
	receipt.CardConfirmed = true
	receipt.Snapshot = NativeAdminUserModifySnapshot{owner: r, user: slices.Clone(target), card: slices.Clone(fresh)}
	return nil
}
