package repository

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"unicode/utf8"

	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

var ErrNativeAdminOwnerRenameStorage = errors.New("native owner rename storage unavailable or changed")

// These preserve the existing source-only user-editor business receipt ABI.
type NativeAdminOwnerRenameInput struct {
	SiteID, UserID                                    int64
	DeploymentVersion, Role, OldUsername, NewUsername string
}

type NativeAdminOwnerRenameResult struct {
	Attempted, Complete         bool
	ConfirmedCommands           int
	UserMatched, CounterMatched int64
}

type NativeAdminOwnerRenameRepository struct{ Pool NativeAdminDirectPool }

func NewNativeAdminOwnerRenameRepository(pool NativeAdminDirectPool) (*NativeAdminOwnerRenameRepository, error) {
	if pool.ReadDB == nil || pool.CommandDB == nil || pool.ReadDB == pool.CommandDB || pool.Timeout <= 0 || !nativeAdminDirectBindingValid(pool.Binding) || !database.LegacyCommandUsesMatchedRows(pool.CommandDB) {
		return nil, ErrNativeAdminOwnerRenameStorage
	}
	return &NativeAdminOwnerRenameRepository{Pool: pool}, nil
}

func nativeAdminOwnerRenamePlan(input NativeAdminOwnerRenameInput) (string, error) {
	if input.SiteID != 1000 || input.UserID != 1000 || input.Role != "00" || input.DeploymentVersion == "" || input.DeploymentVersion == "0" || input.DeploymentVersion == "1" || !utf8.ValidString(input.NewUsername) || !utf8.ValidString(input.OldUsername) {
		return "", ErrNativeAdminOwnerRenameStorage
	}
	key, err := wapVuserComparisonKey(input.OldUsername)
	if err != nil || len(legacy.TextFromString(input.OldUsername)) > 50 {
		return "", errors.Join(ErrNativeAdminOwnerRenameStorage, err)
	}
	return key, nil
}

type nativeAdminOwnerRenameTarget struct {
	id   int64
	name string
}

func nativeAdminOwnerRenameTargets(ctx context.Context, conn *sql.Conn, table, idColumn, nameColumn, oldKey string) (targets []nativeAdminOwnerRenameTarget, err error) {
	if !(table == "user" && idColumn == "userid" && nameColumn == "username") && !(table == "vcount" && idColumn == "vid" && nameColumn == "vuser") {
		return nil, ErrNativeAdminOwnerRenameStorage
	}
	query := "SELECT `" + idColumn + "`,`" + nameColumn + "` FROM `" + table + "` WHERE " + vcountVisitStoredKeySQL("`"+nameColumn+"`") + "=CAST(? AS BINARY) ORDER BY `" + idColumn + "`"
	rows, err := conn.QueryContext(ctx, query, oldKey)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	columns, err := rows.Columns()
	if err != nil || !slices.Equal(columns, []string{idColumn, nameColumn}) {
		return nil, errors.Join(ErrNativeAdminOwnerRenameStorage, err)
	}
	seen := map[int64]bool{}
	for rows.Next() {
		var id sql.NullInt64
		var name sql.NullString
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		if !id.Valid || seen[id.Int64] || !name.Valid || !utf8.ValidString(name.String) {
			return nil, ErrNativeAdminOwnerRenameStorage
		}
		key, err := wapVuserComparisonKey(name.String)
		if err != nil || key != oldKey {
			return nil, errors.Join(ErrNativeAdminOwnerRenameStorage, err)
		}
		seen[id.Int64] = true
		targets = append(targets, nativeAdminOwnerRenameTarget{id: id.Int64, name: name.String})
	}
	return targets, rows.Err()
}

func nativeAdminOwnerRenameOwner(ctx context.Context, conn *sql.Conn, expected string) error {
	var site, locked int64
	var role, username string
	if err := conn.QueryRowContext(ctx, "SELECT `siteid`,`LockUser`,`managerlvl`,`username` FROM `user` WHERE `userid`=?", int64(1000)).Scan(&site, &locked, &role, &username); err != nil {
		return err
	}
	if site != 1000 || locked == 1 || role != "00" || username != expected {
		return ErrNativeAdminOwnerRenameStorage
	}
	return nil
}

func nativeAdminOwnerRenameWriteSQL(table, nameColumn, oldKey, newName, expectedOwner string) (string, []any, error) {
	if !(table == "user" && nameColumn == "username") && !(table == "vcount" && nameColumn == "vuser") {
		return "", nil, ErrNativeAdminOwnerRenameStorage
	}
	query := "UPDATE `" + table + "` AS t JOIN `user` AS a ON a.`userid`=? SET t.`" + nameColumn + "`=? WHERE " + vcountVisitStoredKeySQL("t.`"+nameColumn+"`") + "=CAST(? AS BINARY) AND a.`siteid`=? AND BINARY a.`managerlvl`=BINARY ? AND a.`LockUser`<>1 AND BINARY a.`username`=BINARY ?"
	return query, []any{int64(1000), newName, oldKey, int64(1000), "00", expectedOwner}, nil
}

func nativeAdminOwnerRenameWrite(ctx context.Context, conn *sql.Conn, table, idColumn, nameColumn, oldKey, newName, expectedOwner string, targets []nativeAdminOwnerRenameTarget) (int64, error) {
	query, args, err := nativeAdminOwnerRenameWriteSQL(table, nameColumn, oldKey, newName, expectedOwner)
	if err != nil {
		return 0, err
	}
	written, err := conn.ExecContext(ctx, query, args...)
	if err != nil || written == nil {
		return 0, errors.Join(ErrNativeAdminOwnerRenameStorage, err)
	}
	matched, err := written.RowsAffected()
	if err != nil || matched != int64(len(targets)) {
		return matched, errors.Join(ErrNativeAdminOwnerRenameStorage, err)
	}
	for _, target := range targets {
		var current sql.NullString
		query := "SELECT CAST(`" + nameColumn + "` AS BINARY) FROM `" + table + "` WHERE `" + idColumn + "`=?"
		if err := conn.QueryRowContext(ctx, query, target.id).Scan(&current); err != nil {
			return matched, err
		}
		if !current.Valid || current.String != newName {
			return matched, ErrNativeAdminOwnerRenameStorage
		}
	}
	if err := nativeAdminOwnerRenameOwner(ctx, conn, newName); err != nil {
		return matched, err
	}
	return matched, nil
}

func (r *NativeAdminOwnerRenameRepository) RenameNativeAdminOwner(ctx context.Context, input NativeAdminOwnerRenameInput) (result NativeAdminOwnerRenameResult, err error) {
	if r == nil {
		return result, ErrNativeAdminOwnerRenameStorage
	}
	key, err := nativeAdminOwnerRenamePlan(input)
	if err != nil {
		return result, err
	}
	conn, leased, cancel, err := r.Pool.OpenCommand(ctx)
	if err != nil {
		return result, err
	}
	defer cancel()
	defer func() {
		if closeErr := conn.Close(); closeErr != nil {
			err = errors.Join(err, closeErr)
			result.Complete = false
		}
	}()
	return r.renameOnLease(leased, conn, input, key)
}

func (r *NativeAdminOwnerRenameRepository) renameOnLease(ctx context.Context, conn *sql.Conn, input NativeAdminOwnerRenameInput, key string) (result NativeAdminOwnerRenameResult, err error) {
	if r == nil || ctx == nil || conn == nil {
		return result, ErrNativeAdminOwnerRenameStorage
	}
	if expected, err := nativeAdminOwnerRenamePlan(input); err != nil || expected != key {
		return result, errors.Join(ErrNativeAdminOwnerRenameStorage, err)
	}
	for _, table := range []string{"user", "vcount"} {
		if err := guardNativeAdminOperation(ctx, conn, table); err != nil {
			return result, err
		}
	}
	if err := nativeAdminOwnerRenameOwner(ctx, conn, input.OldUsername); err != nil {
		return result, err
	}
	targets, err := nativeAdminOwnerRenameTargets(ctx, conn, "user", "userid", "username", key)
	if err != nil {
		return result, err
	}
	if !slices.ContainsFunc(targets, func(target nativeAdminOwnerRenameTarget) bool { return target.id == input.UserID }) {
		return result, ErrNativeAdminOwnerRenameStorage
	}
	if err := guardNativeAdminDirectBinding(ctx, conn, r.Pool.Binding); err != nil {
		return result, err
	}
	result.Attempted = true
	result.UserMatched, err = nativeAdminOwnerRenameWrite(ctx, conn, "user", "userid", "username", key, input.NewUsername, input.OldUsername, targets)
	if err != nil {
		return result, err
	}
	result.ConfirmedCommands = 1
	// Keep the original independent global user -> vcount autocommit order.
	// A later failure never erases the already confirmed first command.
	targets, err = nativeAdminOwnerRenameTargets(ctx, conn, "vcount", "vid", "vuser", key)
	if err != nil {
		return result, err
	}
	if err := guardNativeAdminDirectBinding(ctx, conn, r.Pool.Binding); err != nil {
		return result, err
	}
	result.CounterMatched, err = nativeAdminOwnerRenameWrite(ctx, conn, "vcount", "vid", "vuser", key, input.NewUsername, input.NewUsername, targets)
	if err != nil {
		return result, err
	}
	result.ConfirmedCommands, result.Complete = 2, true
	return result, nil
}
