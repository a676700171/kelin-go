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

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func nativeMessageArgumentCell(value any) sql.NullString {
	if value == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: fmt.Sprint(value), Valid: true}
}
func nativeMessageCellsEqual(got []sql.NullString, want []any) bool {
	if len(got) != len(want) {
		return false
	}
	for i, v := range want {
		expected := nativeMessageArgumentCell(v)
		if got[i].Valid != expected.Valid || got[i].String != expected.String {
			return false
		}
	}
	return true
}
func (r NativeMemberMessageRepository) InsertMessage(ctx context.Context, scope auth.NativeMemberMessageScope, model *auth.WAPMessageRecord, all bool) (out auth.NativeMemberMessageReceipt, err error) {
	out.Stage = "message-insert"
	if all {
		out.Stage = "message-insert-all"
	}
	if !nativeMessageScopeValid(scope) || model == nil || model.SiteID != scope.SiteID || all && model.UserID != scope.UserID || !all && !((model.IsNew == 1 && model.UserID == scope.UserID) || (model.IsNew == 2 && model.ToUserID == scope.UserID)) {
		return out, auth.ErrNativeMemberMessage
	}
	values, err := snapshotPrivateMessageInsert(model, all)
	if err != nil {
		return out, err
	}
	plan, err := planPrivateMessageInsert(values, all)
	if err != nil {
		return out, err
	}
	tables := []string{"wap_message"}
	if all {
		tables = append(tables, "user")
	}
	conn, ctx, close, err := r.open(ctx, true, tables...)
	if err != nil {
		return out, err
	}
	defer func() { err = errors.Join(err, close()) }()
	if err := guardWAPVisitInsertIdentity(ctx, conn); err != nil {
		return out, err
	}
	var packet int64
	if err := conn.QueryRowContext(ctx, "SELECT @@max_allowed_packet").Scan(&packet); err != nil {
		return out, err
	}
	if plan.packetBytes >= packet {
		return out, auth.ErrNativeMemberMessage
	}
	message, _ := r.table("wap_message")
	users, _ := r.table("user")
	query := strings.ReplaceAll(plan.query, "`wap_message`", message)
	query = strings.ReplaceAll(query, "`user`", users)
	var targetIDs []int64
	var earliest string
	clockQuery := "SELECT DATE_FORMAT(" + visitSmallClockSQL("CURRENT_TIMESTAMP(6)") + ",'%Y-%m-%d %H:%i:%s')"
	if all {
		// A no-marker native INSERT SELECT must prove its exact generated range.
		// Interleaved mode2 does not promise this; refuse before DML, not after
		// claiming bulk delivery. Parent may qualify a different exact proof.
		var increment, offset, mode int64
		if err := conn.QueryRowContext(ctx, "SELECT @@auto_increment_increment,@@auto_increment_offset,@@innodb_autoinc_lock_mode").Scan(&increment, &offset, &mode); err != nil {
			return out, err
		}
		if increment != 1 || offset != 1 || mode > 1 {
			return out, fmt.Errorf("%w: bulk identity range cannot be proven under current autoincrement profile", auth.ErrNativeMemberMessage)
		}
		rows, e := conn.QueryContext(ctx, "SELECT `userid` FROM "+users+" WHERE `siteid`=?", scope.SiteID)
		if e != nil {
			return out, e
		}
		for rows.Next() {
			var id sql.NullInt64
			if e := rows.Scan(&id); e != nil {
				_ = rows.Close()
				return out, e
			}
			if !id.Valid {
				return out, errors.Join(auth.ErrNativeMemberMessage, rows.Close())
			}
			targetIDs = append(targetIDs, id.Int64)
		}
		if e := rows.Err(); e != nil {
			_ = rows.Close()
			return out, e
		}
		if e := rows.Close(); e != nil {
			return out, e
		}
		if e := conn.QueryRowContext(ctx, clockQuery).Scan(&earliest); e != nil {
			return out, e
		}
	}
	out.Attempted = true
	result, err := conn.ExecContext(ctx, query, plan.args...)
	if err != nil {
		return out, err
	}
	out.Rows, err = result.RowsAffected()
	if err != nil {
		return out, err
	}
	wantRows := int64(1)
	if all {
		wantRows = int64(len(targetIDs))
	}
	if out.Rows != wantRows {
		return out, auth.ErrNativeMemberMessage
	}
	if out.Rows == 0 {
		out.Confirmed, out.ReadbackConfirmed = true, true
		return out, nil
	}
	out.Identity, err = result.LastInsertId()
	if err != nil || out.Identity <= 0 || out.Identity > math.MaxInt64-out.Rows {
		return out, errors.Join(auth.ErrNativeMemberMessage, err)
	}
	rows, err := nativeCommonRead(ctx, conn, "SELECT "+nativeMessageProjection("m")+" FROM "+message+" m WHERE m.`id`>=? AND m.`id`<? ORDER BY m.`id`", out.Identity, out.Identity+out.Rows)
	if err != nil || int64(len(rows)) != out.Rows {
		return out, errors.Join(auth.ErrNativeMemberMessage, err)
	}
	if !all {
		want := append([]any{out.Identity}, plan.args...)
		if !slices.Equal(rows[0].columns, privateMessageColumns) || !nativeMessageCellsEqual(rows[0].values, want) {
			return out, auth.ErrNativeMemberMessage
		}
	} else {
		var latest string
		if e := conn.QueryRowContext(ctx, clockQuery).Scan(&latest); e != nil {
			return out, e
		}
		counts := map[int64]int{}
		for _, id := range targetIDs {
			counts[id]++
		}
		for i, row := range rows {
			if !slices.Equal(row.columns, privateMessageColumns) || len(row.values) != 12 {
				return out, auth.ErrNativeMemberMessage
			}
			id, e := strconv.ParseInt(row.values[6].String, 10, 64)
			if e != nil || counts[id] == 0 {
				return out, auth.ErrNativeMemberMessage
			}
			counts[id]--
			want := []any{out.Identity + int64(i), plan.args[0], plan.args[1], plan.args[2], plan.args[3], plan.args[4], id, nil, int64(1), int64(1), row.values[10].String, nil}
			if !nativeMessageCellsEqual(row.values, want) || !row.values[10].Valid || row.values[10].String < earliest || row.values[10].String > latest {
				return out, auth.ErrNativeMemberMessage
			}
		}
	}
	out.Confirmed, out.ReadbackConfirmed = true, true
	return out, nil
}

func (r NativeMemberMessageRepository) mutateMessage(ctx context.Context, stage, predicate string, args []any, column string, value int64) (out auth.NativeMemberMessageReceipt, err error) {
	out.Stage = stage
	conn, ctx, close, err := r.open(ctx, true, "wap_message")
	if err != nil {
		return out, err
	}
	defer func() { err = errors.Join(err, close()) }()
	table, _ := r.table("wap_message")
	selectSQL := "SELECT " + nativeMessageProjection("m") + " FROM " + table + " m WHERE " + predicate + " ORDER BY m.`id`"
	before, e := nativeCommonRead(ctx, conn, selectSQL, args...)
	if e != nil {
		return out, e
	}
	query := "DELETE m FROM " + table + " m WHERE " + predicate
	writeArgs := slices.Clone(args)
	if column != "" {
		if column != "isnew" && column != "issystem" {
			return out, auth.ErrNativeMemberMessage
		}
		query = "UPDATE " + table + " m SET m.`" + column + "`=? WHERE " + predicate
		writeArgs = append([]any{value}, writeArgs...)
	}
	out.Attempted = true
	result, e := conn.ExecContext(ctx, query, writeArgs...)
	if e != nil {
		return out, e
	}
	out.Rows, e = result.RowsAffected()
	if e != nil {
		return out, e
	}
	if out.Rows != int64(len(before)) {
		return out, auth.ErrNativeMemberMessage
	}
	// Reread by original identities, not the changed predicate (read-mark/save
	// can remove rows from their original filter). This proves all stable cells.
	for _, row := range before {
		if !slices.Equal(row.columns, privateMessageColumns) || len(row.values) != 12 {
			return out, auth.ErrNativeMemberMessage
		}
		id, e := strconv.ParseInt(row.values[0].String, 10, 64)
		if e != nil {
			return out, e
		}
		after, e := nativeCommonRead(ctx, conn, "SELECT "+nativeMessageProjection("m")+" FROM "+table+" m WHERE m.`id`=?", id)
		if e != nil {
			return out, e
		}
		if column == "" {
			if len(after) != 0 {
				return out, auth.ErrNativeMemberMessage
			}
			continue
		}
		if len(after) != 1 || !slices.Equal(after[0].columns, row.columns) {
			return out, auth.ErrNativeMemberMessage
		}
		want := slices.Clone(row.values)
		index := slices.Index(privateMessageColumns, column)
		want[index] = sql.NullString{String: strconv.FormatInt(value, 10), Valid: true}
		if !slices.Equal(want, after[0].values) {
			return out, auth.ErrNativeMemberMessage
		}
	}
	remaining, e := nativeCommonRead(ctx, conn, selectSQL, args...)
	if e != nil {
		return out, e
	}
	if column == "" && len(remaining) != 0 {
		return out, auth.ErrNativeMemberMessage
	}
	out.Confirmed, out.ReadbackConfirmed = true, true
	return out, nil
}
func (r NativeMemberMessageRepository) MarkMessageRead(ctx context.Context, scope auth.NativeMemberMessageScope, id int64) (auth.NativeMemberMessageReceipt, error) {
	if !nativeMessageScopeValid(scope) || id <= 0 {
		return auth.NativeMemberMessageReceipt{}, auth.ErrNativeMemberMessage
	}
	return r.mutateMessage(ctx, "message-read", "m.`siteid`=? AND m.`id`=? AND (m.`userid`=? OR m.`touserid`=?)", []any{scope.SiteID, id, scope.UserID, scope.UserID}, "isnew", 0)
}
func (r NativeMemberMessageRepository) SaveMessage(ctx context.Context, scope auth.NativeMemberMessageScope, id int64) (auth.NativeMemberMessageReceipt, error) {
	if !nativeMessageScopeValid(scope) || id < 0 {
		return auth.NativeMemberMessageReceipt{}, auth.ErrNativeMemberMessage
	}
	return r.mutateMessage(ctx, "message-save", "m.`siteid`=? AND m.`touserid`=? AND m.`id`=?", []any{scope.SiteID, scope.UserID, id}, "issystem", 2)
}
func nativeMessageDeletePredicate(in NativeMemberMessageDelete) (string, []any, bool, error) {
	if !nativeMessageScopeValid(in.Scope) || in.ID < 0 || in.PeerID < 0 {
		return "", nil, false, auth.ErrNativeMemberMessage
	}
	where := "m.`siteid`=? AND m.`touserid`=?"
	args := []any{in.Scope.SiteID, in.Scope.UserID}
	switch in.Operation {
	case "del":
		return where + " AND m.`id`=?", append(args, in.ID), true, nil
	case "delother":
		return "m.`siteid`=? AND m.`isnew`<2 AND m.`issystem`<>2 AND ((m.`touserid`=? AND m.`userid`=?) OR (m.`touserid`=? AND m.`userid`=?))", []any{in.Scope.SiteID, in.Scope.UserID, in.PeerID, in.PeerID, in.Scope.UserID}, true, nil
	case "delall":
		if in.Types == "2" {
			return where + " AND m.`isnew`=2 AND m.`issystem`<>2", args, true, nil
		}
		if in.System == nil {
			return "", nil, false, nil
		}
		where += " AND m.`isnew`<2"
		if *in.System == "" {
			return where, args, true, nil
		}
		if *in.System == "0" || *in.System == "1" || *in.System == "2" {
			return where + " AND m.`issystem`=?", append(args, *in.System), true, nil
		}
		return "", nil, false, nil
	default:
		return "", nil, false, auth.ErrNativeMemberMessage
	}
}
func (r NativeMemberMessageRepository) DeleteMessages(ctx context.Context, in NativeMemberMessageDelete) (auth.NativeMemberMessageReceipt, error) {
	where, args, write, err := nativeMessageDeletePredicate(in)
	if err != nil {
		return auth.NativeMemberMessageReceipt{}, err
	}
	if !write {
		return auth.NativeMemberMessageReceipt{Stage: "message-delete-original-noop", Confirmed: true, Noop: true}, nil
	}
	return r.mutateMessage(ctx, "message-delete-"+in.Operation, where, args, "", 0)
}
func (r NativeMemberMessageRepository) MessageElapsed(ctx context.Context, scope auth.NativeMemberMessageScope, ip string) (value int64, err error) {
	if !nativeMessageScopeValid(scope) {
		return 0, auth.ErrNativeMemberMessage
	}
	conn, ctx, close, err := r.open(ctx, false, "fcount")
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, close()) }()
	table, _ := r.table("fcount")
	key, e := userVisitIPKey(legacy.TextFromString(ip))
	if e != nil {
		return 0, e
	}
	rows, e := conn.QueryContext(ctx, "SELECT `fip`,DATE_FORMAT(`ftime`,'%Y-%m-%d %H:%i:%s'),TIMESTAMPDIFF(SECOND,`ftime`,DATE_FORMAT("+visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)")+",'%Y-%m-%d %H:%i:%s')) FROM "+table+" WHERE `fuserid`=? AND `userid`=?", scope.SiteID, scope.UserID)
	if e != nil {
		return 0, e
	}
	defer rows.Close()
	found := false
	for rows.Next() {
		var storedIP, date sql.NullString
		var cell sql.NullInt64
		if e := rows.Scan(&storedIP, &date, &cell); e != nil {
			return 0, e
		}
		if !storedIP.Valid {
			continue
		}
		storedKey, e := userVisitIPKey(legacy.TextFromString(storedIP.String))
		if e != nil {
			return 0, e
		}
		if key != storedKey {
			continue
		}
		if found {
			return 0, fmt.Errorf("%w: original unordered fcount TOP1 winner unproved", auth.ErrNativeMemberMessage)
		}
		if !cell.Valid || !date.Valid {
			return 0, auth.ErrNativeMemberMessage
		}
		if e := userVisitStoredDate(date.String); e != nil {
			return 0, e
		}
		if cell.Int64 < math.MinInt32 || cell.Int64 > math.MaxInt32 {
			return 0, auth.ErrNativeMemberMessage
		}
		value = cell.Int64
		found = true
	}
	return value, rows.Err()
}
func (r NativeMemberMessageRepository) MessageLocked(ctx context.Context, scope auth.NativeMemberMessageScope) (value int64, err error) {
	if !nativeMessageScopeValid(scope) {
		return 0, auth.ErrNativeMemberMessage
	}
	conn, ctx, close, err := r.open(ctx, false, "user_lock")
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, close()) }()
	table, _ := r.table("user_lock")
	rows, e := conn.QueryContext(ctx, "SELECT `lockdate`,DATEDIFF(DATE_ADD(`operdate`,INTERVAL `lockdate` DAY),CURRENT_DATE()) FROM "+table+" WHERE `siteid`=? AND `lockuserid`=? AND (`classid`=? OR `classid`=0) LIMIT 2", scope.SiteID, scope.UserID, scope.ClassID)
	if e != nil {
		return 0, e
	}
	defer rows.Close()
	count := 0
	value = -1
	for rows.Next() {
		count++
		if count > 1 {
			return 0, fmt.Errorf("%w: original unordered user_lock first row unproved", auth.ErrNativeMemberMessage)
		}
		var days, remaining sql.NullInt64
		if e := rows.Scan(&days, &remaining); e != nil {
			return 0, e
		}
		if !days.Valid {
			return 0, auth.ErrNativeMemberMessage
		}
		if days.Int64 == 0 {
			value = 0
			continue
		}
		if !remaining.Valid {
			return 0, auth.ErrNativeMemberMessage
		}
		value = remaining.Int64
		if remaining.Int64 == 0 {
			value = -1
		}
	}
	return value, rows.Err()
}
