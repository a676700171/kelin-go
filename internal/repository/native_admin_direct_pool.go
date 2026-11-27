package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"kelin-go/internal/database"
)

var ErrNativeAdminDirectPool = errors.New("native admin direct pool is unavailable or binding is unproven")

// CommandDB must be the actual qualified command pool, not a read-pool alias
// accompanied by a caller-supplied matched-row flag.
type NativeAdminDirectPool struct {
	ReadDB, CommandDB *sql.DB
	Timeout           time.Duration
	Binding           NativeMemberCommonEffectsBinding
}

func nativeAdminDirectBindingValid(binding NativeMemberCommonEffectsBinding) bool {
	for _, value := range []string{binding.ServerUUID, binding.Schema, binding.Actor} {
		if value == "" || !utf8.ValidString(value) || strings.TrimSpace(value) != value || strings.ContainsAny(value, "\x00\r\n") {
			return false
		}
	}
	return true
}

// Binding and session admission is repeated on the same lease before DML;
// module-specific complete metadata guards remain the caller's responsibility.
func guardNativeAdminDirectBinding(ctx context.Context, conn *sql.Conn, binding NativeMemberCommonEffectsBinding) error {
	if ctx == nil || conn == nil || !nativeAdminDirectBindingValid(binding) {
		return ErrNativeAdminDirectPool
	}
	var server, schema, actor, client, connection, results, zone, roles, mode string
	var auto int
	if err := conn.QueryRowContext(ctx, nativeMemberOnlineBindingSQL).Scan(&server, &schema, &actor, &auto, &client, &connection, &results, &zone, &roles, &mode); err != nil {
		return fmt.Errorf("%w: %w", ErrNativeAdminDirectPool, err)
	}
	strict := slices.Contains(strings.Split(mode, ","), "STRICT_TRANS_TABLES") || slices.Contains(strings.Split(mode, ","), "STRICT_ALL_TABLES")
	if server != binding.ServerUUID || schema != binding.Schema || actor != binding.Actor || auto != 1 || client != "utf8mb4" || connection != "utf8mb4" || results != "utf8mb4" || zone != "+08:00" || roles != "NONE" || !strict {
		return ErrNativeAdminDirectPool
	}
	return nil
}

func (p NativeAdminDirectPool) OpenRead(ctx context.Context) (*sql.Conn, context.Context, context.CancelFunc, error) {
	return p.open(ctx, p.ReadDB, false)
}

func (p NativeAdminDirectPool) OpenCommand(ctx context.Context) (*sql.Conn, context.Context, context.CancelFunc, error) {
	return p.open(ctx, p.CommandDB, true)
}

func (p NativeAdminDirectPool) open(ctx context.Context, db *sql.DB, command bool) (*sql.Conn, context.Context, context.CancelFunc, error) {
	if ctx == nil || db == nil || p.Timeout <= 0 || !nativeAdminDirectBindingValid(p.Binding) || command && !database.LegacyCommandUsesMatchedRows(db) {
		return nil, ctx, func() {}, ErrNativeAdminDirectPool
	}
	ctx, cancel := context.WithTimeout(ctx, p.Timeout)
	conn, err := db.Conn(ctx)
	if err != nil {
		cancel()
		return nil, ctx, cancel, err
	}
	if err := guardNativeAdminDirectBinding(ctx, conn, p.Binding); err != nil {
		err = errors.Join(err, conn.Close())
		cancel()
		return nil, ctx, cancel, err
	}
	return conn, ctx, cancel, nil
}
