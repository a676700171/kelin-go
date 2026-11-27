package repository

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// The parent captures these two complete current DDL witnesses read-only.
// Empty witnesses do not disable favorite reads; they cannot enable friend-add.
type NativeMemberRelationsSchema struct{ ActionDDL, LockDDL string }
type NativeMemberRelationsRepository struct {
	Pool   NativeAdminDirectPool
	Schema NativeMemberRelationsSchema
}
type NativeMemberRelationReceipt struct {
	Operation                              string
	RecordID                               int64
	Attempted, Committed, ReadBackVerified bool
}

func nativeRelationsDDL(table, ddl string, schema NativeMemberRelationsSchema) bool {
	ddl = strings.ReplaceAll(ddl, "\r\n", "\n")
	switch table {
	case "wap_friends", "wap_message", "user":
		return registrationInsertDDLProven(table, ddl)
	case "favdetail":
		return favoritesWriteDDLProven(ddl, false)
	case "favsubject":
		return favoritesWriteDDLProven(ddl, true)
	case "wap_banklog":
		return nativeBankLogDDLProven(ddl)
	case "wap_action":
		return nativeRelationsActionDDLMatches(schema.ActionDDL) && nativeRelationsActionDDLMatches(ddl)
	case "user_lock":
		return nativeRelationsExactDDLMatches(nativeRelationsLockDDL, strings.ReplaceAll(schema.LockDDL, "\r\n", "\n")) && nativeRelationsExactDDLMatches(nativeRelationsLockDDL, ddl)
	}
	return false
}

// Local, exact grant scope; no change to the shared registration/bank guards.
func nativeRelationsPrivilege(ctx context.Context, conn *sql.Conn, catalog, table, required string) error {
	rows, err := conn.QueryContext(ctx, "SHOW GRANTS")
	if err != nil {
		return err
	}
	defer rows.Close()
	quote := "`" + strings.ReplaceAll(catalog, "`", "``") + "`"
	escaped := strings.NewReplacer("\\", "\\\\", "_", "\\_", "%", "\\%").Replace(catalog)
	escaped = "`" + strings.ReplaceAll(escaped, "`", "``") + "`.*"
	var direct, pattern uint8
	for rows.Next() {
		var grant string
		if err := rows.Scan(&grant); err != nil {
			return err
		}
		if strings.HasPrefix(grant, "REVOKE ") {
			return auth.ErrNativeMemberRelations
		}
		permissions, target, ok := strings.Cut(grant, " ON ")
		if !ok || !strings.HasPrefix(permissions, "GRANT ") {
			continue
		}
		scope, _, ok := strings.Cut(target, " TO ")
		if !ok {
			continue
		}
		var mask uint8
		for _, privilege := range strings.Split(strings.TrimPrefix(permissions, "GRANT "), ",") {
			switch strings.TrimSpace(privilege) {
			case required:
				mask |= 1
			case "TRIGGER":
				mask |= 2
			case "ALL PRIVILEGES":
				mask = 3
			}
		}
		if scope == "*.*" || !strings.Contains(catalog, "\\") && scope == quote+".*" || scope == quote+".`"+table+"`" {
			direct |= mask
		}
		if scope == escaped {
			pattern |= mask
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if direct != 3 && direct|pattern == 3 {
		var partial int
		if err := conn.QueryRowContext(ctx, "SELECT @@global.partial_revokes").Scan(&partial); err != nil {
			return err
		}
		if partial == 0 {
			direct |= pattern
		}
	}
	if direct != 3 {
		return auth.ErrNativeMemberRelations
	}
	return nil
}

func (r NativeMemberRelationsRepository) guard(ctx context.Context, conn *sql.Conn, table, operation string) error {
	var name, ddl string
	if err := conn.QueryRowContext(ctx, "SHOW CREATE TABLE `"+table+"`").Scan(&name, &ddl); err != nil {
		return err
	}
	if name != table || !nativeRelationsDDL(table, ddl, r.Schema) {
		return auth.ErrNativeMemberRelations
	}
	if operation == "" {
		return nil
	}
	if !slices.Contains([]string{"INSERT", "UPDATE", "DELETE"}, operation) {
		return auth.ErrNativeMemberRelations
	}
	var packet, increment, offset int64
	if err := conn.QueryRowContext(ctx, "SELECT @@session.max_allowed_packet,@@session.auto_increment_increment,@@session.auto_increment_offset").Scan(&packet, &increment, &offset); err != nil {
		return err
	}
	if packet <= 4096 || increment != 1 || offset != 1 {
		return auth.ErrNativeMemberRelations
	}
	if err := nativeRelationsPrivilege(ctx, conn, r.Pool.Binding.Schema, table, operation); err != nil {
		return err
	}
	var triggers int
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE=?", table).Scan(&triggers); err != nil {
		return err
	}
	if triggers != 0 {
		return auth.ErrNativeMemberRelations
	}
	var foreign int64
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.REFERENTIAL_CONSTRAINTS WHERE (CONSTRAINT_SCHEMA=DATABASE() AND TABLE_NAME=?) OR (UNIQUE_CONSTRAINT_SCHEMA=DATABASE() AND REFERENCED_TABLE_NAME=?)", table, table).Scan(&foreign); err != nil {
		return err
	}
	if foreign != 0 {
		return auth.ErrNativeMemberRelations
	}
	return nil
}

func (r NativeMemberRelationsRepository) run(ctx context.Context, owner *auth.NativeMemberRelationOwner, table, operation string, call func(context.Context, *sql.Conn, int64, int64) error) (err error) {
	site, user, err := owner.IDs()
	if err != nil || call == nil {
		return auth.ErrNativeMemberRelations
	}
	var conn *sql.Conn
	var cancel context.CancelFunc
	if operation == "" {
		conn, ctx, cancel, err = r.Pool.OpenRead(ctx)
	} else {
		conn, ctx, cancel, err = r.Pool.OpenCommand(ctx)
	}
	defer cancel()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, conn.Close()) }()
	if err := r.guard(ctx, conn, table, operation); err != nil {
		return err
	}
	return call(ctx, conn, site, user)
}

func relationFriendRows(ctx context.Context, conn *sql.Conn, query string, args ...any) ([]*auth.WAPReferenceFriendListItem, error) {
	rows, err := readReferenceUserInfoRows(ctx, conn, query, args...)
	if err != nil {
		return nil, err
	}
	var result []*auth.WAPReferenceFriendListItem
	for _, row := range rows {
		model, err := mapReferenceUserInfoFriend(row)
		if err != nil {
			return nil, err
		}
		result = append(result, referenceFriendModel(model))
	}
	return result, nil
}

// Exact source view: the join is intentionally only on userid, not siteid.
const nativeRelationsIncoming = "(SELECT a.`id`,a.`siteid`,a.`userid`,a.`HangBiaoShi`,a.`rank`,a.`addtime`,a.`friendtype`,b.`userid` AS `frienduserid`,b.`username` AS `friendusername`,b.`nickname` AS `friendnickname` FROM `wap_friends` a INNER JOIN `user` b ON a.`frienduserid`=b.`userid` WHERE a.`friendtype`=2) AS `_native_friends_view`"

func (r NativeMemberRelationsRepository) FriendCount(ctx context.Context, owner *auth.NativeMemberRelationOwner, where legacy.Text, incoming bool) (total int64, err error) {
	err = r.run(ctx, owner, "wap_friends", "", func(ctx context.Context, conn *sql.Conn, site, user int64) error {
		clause, args, err := referenceFriendListWhere(where, incoming)
		if err != nil {
			return err
		}
		if len(args) < 2 || args[0] != site || args[1] != user {
			return auth.ErrNativeMemberRelations
		}
		table := "`wap_friends`"
		if incoming {
			if err := r.guard(ctx, conn, "user", ""); err != nil {
				return err
			}
			table = nativeRelationsIncoming
		}
		if err := conn.QueryRowContext(ctx, "SELECT COUNT(`id`) FROM "+table+" WHERE "+clause, args...).Scan(&total); err != nil {
			return err
		}
		if total < 0 || total > 2147483647 {
			return legacy.ErrCLROverflow
		}
		return nil
	})
	return total, err
}

func (r NativeMemberRelationsRepository) FriendList(ctx context.Context, owner *auth.NativeMemberRelationOwner, q auth.WAPReferenceUserInfoListQuery, incoming bool) (out []*auth.WAPReferenceFriendListItem, err error) {
	err = r.run(ctx, owner, "wap_friends", "", func(ctx context.Context, conn *sql.Conn, site, user int64) error {
		_, args, err := referenceFriendListWhere(q.Where, incoming)
		if err != nil || len(args) < 2 || args[0] != site || args[1] != user {
			return errors.Join(auth.ErrNativeMemberRelations, err)
		}
		query, args, err := referenceFriendListSQL(q, incoming)
		if err != nil {
			return err
		}
		if incoming {
			if err := r.guard(ctx, conn, "user", ""); err != nil {
				return err
			}
			query = strings.Replace(query, "`wap_friends_view`", nativeRelationsIncoming, 1)
		}
		rows, err := readReferenceUserInfoRows(ctx, conn, query, args...)
		if err != nil {
			return err
		}
		for _, row := range rows {
			item, err := mapReferenceFriendListItem(row)
			if err != nil {
				return err
			}
			out = append(out, item)
		}
		return nil
	})
	return out, err
}

func (r NativeMemberRelationsRepository) Friend(ctx context.Context, owner *auth.NativeMemberRelationOwner, id, target int64) (out *auth.WAPReferenceFriendListItem, err error) {
	err = r.run(ctx, owner, "wap_friends", "", func(ctx context.Context, conn *sql.Conn, site, user int64) error {
		query, args := referenceFriendGetSQL, []any{id}
		if id == 0 {
			query = strings.TrimSuffix(referenceFriendGetSQL, "WHERE `id`=? LIMIT 1") + "WHERE `siteid`=? AND `userid`=? AND `friendtype`=0 AND `frienduserid`=? LIMIT 1"
			args = []any{site, user, target}
		}
		rows, err := relationFriendRows(ctx, conn, query, args...)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		if !owner.Owns(rows[0].SiteID, rows[0].UserID) {
			return auth.ErrNativeMemberRelations
		}
		out = rows[0]
		return nil
	})
	return out, err
}

func (r NativeMemberRelationsRepository) FavoriteCount(ctx context.Context, owner *auth.NativeMemberRelationOwner, where legacy.Text) (out int32, err error) {
	err = r.run(ctx, owner, "favdetail", "", func(ctx context.Context, conn *sql.Conn, site, user int64) error {
		predicate, err := compileFavoritesPredicate(where, false)
		if err != nil {
			return err
		}
		// Callers cannot substitute a raw owner predicate; require its exact prefix.
		prefix := " siteid = " + strconv.FormatInt(site, 10) + " and userid=" + strconv.FormatInt(user, 10)
		if !strings.HasPrefix(where.String(), prefix) || len(where.String()) > len(prefix) && !strings.HasPrefix(where.String()[len(prefix):], " and ") {
			return auth.ErrNativeMemberRelations
		}
		if len(predicate.patterns) != 0 {
			like, err := favoritesPatternMatcher()
			if err != nil {
				return err
			}
			out, err = countFavoritesTitles(ctx, conn, predicate, like)
			return err
		}
		return conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM `favdetail`"+predicate.clause, predicate.args...).Scan(&out)
	})
	return out, err
}

func (r NativeMemberRelationsRepository) Favorites(ctx context.Context, owner *auth.NativeMemberRelationOwner, q auth.WAPFavoritesListQuery) (out []*auth.WAPFavoriteDetail, err error) {
	err = r.run(ctx, owner, "favdetail", "", func(ctx context.Context, conn *sql.Conn, site, user int64) error {
		prefix := " siteid = " + strconv.FormatInt(site, 10) + " and userid=" + strconv.FormatInt(user, 10)
		if !strings.HasPrefix(q.Where.String(), prefix) || len(q.Where.String()) > len(prefix) && !strings.HasPrefix(q.Where.String()[len(prefix):], " and ") {
			return auth.ErrNativeMemberRelations
		}
		plan, err := planFavoritesList(q, false)
		if err != nil {
			return err
		}
		rows, err := favoritesRows(ctx, conn, false, plan.query, plan.args...)
		if err != nil {
			return err
		}
		if len(plan.predicate.patterns) != 0 {
			like, err := favoritesPatternMatcher()
			if err != nil {
				return err
			}
			rows, err = filterFavoritesPage(ctx, rows, plan.predicate, plan.first, plan.last, like)
			if err != nil {
				return err
			}
		}
		for _, row := range rows {
			model, err := mapFavoriteDetail(row, false)
			if err != nil {
				return err
			}
			out = append(out, model)
		}
		return nil
	})
	return out, err
}

func (r NativeMemberRelationsRepository) Categories(ctx context.Context, owner *auth.NativeMemberRelationOwner) (out []*auth.WAPFavoriteSubject, err error) {
	err = r.run(ctx, owner, "favsubject", "", func(ctx context.Context, conn *sql.Conn, site, user int64) error {
		q := auth.WAPFavoritesListQuery{PageSize: 100, PageIndex: 1, TotalCount: 100, OrderType: 0, Where: legacy.TextFromString(" siteid = " + strconv.FormatInt(site, 10) + " and userid=" + strconv.FormatInt(user, 10)), Fields: legacy.TextFromString("*"), OrderField: legacy.TextFromString("ordernum")}
		plan, err := planFavoritesList(q, true)
		if err != nil {
			return err
		}
		rows, err := favoritesRows(ctx, conn, true, plan.query, plan.args...)
		if err != nil {
			return err
		}
		for _, row := range rows {
			model, err := mapFavoriteSubject(row, false)
			if err != nil {
				return err
			}
			out = append(out, model)
		}
		return nil
	})
	return out, err
}

func (r NativeMemberRelationsRepository) Category(ctx context.Context, owner *auth.NativeMemberRelationOwner, id int64) (out *auth.WAPFavoriteSubject, err error) {
	if id == 0 {
		return nil, nil
	}
	err = r.run(ctx, owner, "favsubject", "", func(ctx context.Context, conn *sql.Conn, site, user int64) error {
		rows, err := favoritesRows(ctx, conn, true, "SELECT "+favoriteSubjectProjection+" FROM `favsubject` WHERE `id`=? LIMIT 1", id)
		if err != nil || len(rows) == 0 {
			return err
		}
		out, err = mapFavoriteSubject(rows[0], true)
		if err == nil && !owner.Owns(out.SiteID, out.UserID) {
			out = nil
			return auth.ErrNativeMemberRelations
		}
		return err
	})
	return out, err
}

func (r NativeMemberRelationsRepository) Favorite(ctx context.Context, owner *auth.NativeMemberRelationOwner, id int64) (out *auth.WAPFavoriteDetail, err error) {
	err = r.run(ctx, owner, "favdetail", "", func(ctx context.Context, conn *sql.Conn, site, user int64) error {
		rows, err := favoritesRows(ctx, conn, false, "SELECT "+favoriteDetailProjection+" FROM `favdetail` WHERE `id`=? LIMIT 1", id)
		if err != nil || len(rows) == 0 {
			return err
		}
		out, err = mapFavoriteDetail(rows[0], true)
		if err == nil && !owner.Owns(out.SiteID, out.UserID) {
			out = nil
			return auth.ErrNativeMemberRelations
		}
		return err
	})
	return out, err
}

func (r NativeMemberRelationsRepository) AddFavorite(ctx context.Context, owner *auth.NativeMemberRelationOwner, model *auth.WAPFavoriteDetail) (out NativeMemberRelationReceipt, err error) {
	if model == nil || !owner.Owns(model.SiteID, model.UserID) {
		return out, auth.ErrNativeMemberRelations
	}
	values, err := snapshotFavoriteDetailWrite(model, false)
	if err != nil {
		return out, err
	}
	out.Operation = "goadd"
	err = r.run(ctx, owner, "favdetail", "INSERT", func(ctx context.Context, conn *sql.Conn, site, user int64) error {
		plan, err := planFavoritesWrite(values, false, false)
		if err != nil {
			return err
		}
		if err := guardFavoritesWrite(ctx, conn, false, plan.packetBytes); err != nil {
			return err
		}
		out.Attempted = true
		if _, err := conn.ExecContext(ctx, plan.query, plan.args...); err != nil {
			return favoritesWriteError(err)
		}
		out.Committed = true
		if err := conn.QueryRowContext(ctx, "SELECT LAST_INSERT_ID()").Scan(&out.RecordID); err != nil {
			return err
		}
		if out.RecordID <= 0 || out.RecordID > 2147483647 {
			return legacy.ErrCLROverflow
		}
		rows, err := favoritesRows(ctx, conn, false, "SELECT "+favoriteDetailProjection+" FROM `favdetail` WHERE `id`=? LIMIT 1", out.RecordID)
		if err != nil || len(rows) != 1 {
			return errors.Join(auth.ErrNativeMemberRelations, err)
		}
		actual, err := mapFavoriteDetail(rows[0], true)
		expected := *model
		expected.ID = out.RecordID
		date, e := replySmallDateTime(model.AddDate)
		if e != nil {
			return e
		}
		expected.AddDate, e = counterSmallDate(date)
		if e != nil {
			return e
		}
		if err != nil || !reflect.DeepEqual(actual, &expected) {
			return errors.Join(auth.ErrNativeMemberRelations, err)
		}
		out.ReadBackVerified = true
		return nil
	})
	return out, err
}

func (r NativeMemberRelationsRepository) MoveFavorite(ctx context.Context, owner *auth.NativeMemberRelationOwner, model *auth.WAPFavoriteDetail) (out NativeMemberRelationReceipt, err error) {
	if model == nil || !owner.Owns(model.SiteID, model.UserID) {
		return out, auth.ErrNativeMemberRelations
	}
	values, err := snapshotFavoriteDetailWrite(model, true)
	if err != nil {
		return out, err
	}
	out.Operation, out.RecordID = "gomod", model.ID
	err = r.run(ctx, owner, "favdetail", "UPDATE", func(ctx context.Context, conn *sql.Conn, site, user int64) error {
		plan, err := planFavoritesWrite(values, false, true)
		if err != nil {
			return err
		}
		if err := guardFavoritesWrite(ctx, conn, false, plan.packetBytes); err != nil {
			return err
		}
		out.Attempted = true
		if _, err := conn.ExecContext(ctx, plan.query, plan.args...); err != nil {
			return favoritesWriteError(err)
		}
		out.Committed = true
		rows, err := favoritesRows(ctx, conn, false, "SELECT "+favoriteDetailProjection+" FROM `favdetail` WHERE `id`=? LIMIT 1", model.ID)
		if err != nil || len(rows) != 1 {
			return errors.Join(auth.ErrNativeMemberRelations, err)
		}
		actual, err := mapFavoriteDetail(rows[0], true)
		expected := *model
		date, e := replySmallDateTime(model.AddDate)
		if e != nil {
			return e
		}
		expected.AddDate, e = counterSmallDate(date)
		if e != nil {
			return e
		}
		if err != nil || !reflect.DeepEqual(actual, &expected) {
			return errors.Join(auth.ErrNativeMemberRelations, err)
		}
		out.ReadBackVerified = true
		return nil
	})
	return out, err
}

func (r NativeMemberRelationsRepository) DeleteRelations(ctx context.Context, owner *auth.NativeMemberRelationOwner, favorites bool, id, kind int64, all bool) (out NativeMemberRelationReceipt, err error) {
	table, operation := "wap_friends", "godel"
	if favorites {
		table = "favdetail"
	}
	if all {
		operation = "godelall"
	}
	out.Operation, out.RecordID = operation, id
	err = r.run(ctx, owner, table, "DELETE", func(ctx context.Context, conn *sql.Conn, site, user int64) error {
		where, args := "`siteid`=? AND `userid`=?", []any{site, user}
		if !all {
			where += " AND `id`=?"
			args = append(args, id)
		} else if !favorites || kind != 0 {
			column := "friendtype"
			if favorites {
				column = "favtypeid"
			}
			where += " AND `" + column + "`=?"
			args = append(args, kind)
		}
		out.Attempted = true
		if _, err := conn.ExecContext(ctx, "DELETE FROM `"+table+"` WHERE "+where, args...); err != nil {
			return err
		}
		out.Committed = true
		var count int64
		if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM `"+table+"` WHERE "+where, args...).Scan(&count); err != nil {
			return err
		}
		if count != 0 {
			return auth.ErrNativeMemberRelations
		}
		out.ReadBackVerified = true
		return nil
	})
	return out, err
}

func (r NativeMemberRelationsRepository) RemarkFriend(ctx context.Context, owner *auth.NativeMemberRelationOwner, m *auth.WAPReferenceFriendListItem) (out NativeMemberRelationReceipt, err error) {
	if m == nil || !owner.Owns(m.SiteID, m.UserID) {
		return out, auth.ErrNativeMemberRelations
	}
	out.Operation, out.RecordID = "gomod", m.ID
	err = r.run(ctx, owner, "wap_friends", "UPDATE", func(ctx context.Context, conn *sql.Conn, site, user int64) error {
		name, err := referenceFriendText(m.FriendUsername, -1)
		if err != nil {
			return err
		}
		nick, err := referenceFriendText(m.FriendNickname, -1)
		if err != nil {
			return err
		}
		if len(m.FriendUsername) > 50 || len(m.FriendNickname) > 50 {
			return auth.ErrNativeMemberRelations
		}
		for _, v := range []int64{m.Rank, m.FriendType, m.HangBiaoShi} {
			if err := referenceFriendInt32(v); err != nil {
				return err
			}
		}
		date, err := bbsAddDateTime(m.AddTime, false)
		if err != nil {
			return err
		}
		out.Attempted = true
		if _, err := conn.ExecContext(ctx, referenceFriendUpdateSQL, m.SiteID, m.UserID, m.FriendUserID, name, nick, m.Rank, date, m.FriendType, m.HangBiaoShi, m.ID); err != nil {
			return err
		}
		out.Committed = true
		rows, err := relationFriendRows(ctx, conn, referenceFriendGetSQL, m.ID)
		if err != nil || len(rows) != 1 || !reflect.DeepEqual(rows[0], m) {
			return errors.Join(auth.ErrNativeMemberRelations, err)
		}
		out.ReadBackVerified = true
		return nil
	})
	return out, err
}

// Compare complete local witnesses; normalize only line endings and the allocator.
// The admin-user matcher intentionally cannot admit action or lock tables.
var nativeRelationsAllocator = regexp.MustCompile(` AUTO_INCREMENT=[0-9]+`)

func nativeRelationsExactDDLMatches(witness, observed string) bool {
	if witness == "" || observed == "" {
		return false
	}
	expected := strings.Split(strings.ReplaceAll(witness, "\r\n", "\n"), "\n")
	actual := strings.Split(strings.ReplaceAll(observed, "\r\n", "\n"), "\n")
	if len(expected) < 2 || len(expected) != len(actual) {
		return false
	}
	for i := range expected {
		if i == len(expected)-1 {
			if len(nativeRelationsAllocator.FindAllStringIndex(expected[i], -1)) > 1 || len(nativeRelationsAllocator.FindAllStringIndex(actual[i], -1)) > 1 {
				return false
			}
			if nativeRelationsAllocator.ReplaceAllString(expected[i], "") != nativeRelationsAllocator.ReplaceAllString(actual[i], "") {
				return false
			}
		} else if expected[i] != actual[i] {
			return false
		}
	}
	return true
}
