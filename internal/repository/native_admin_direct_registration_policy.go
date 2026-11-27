package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"kelin-go/internal/database"
)

// The native Site receives this real bound pool, never a BLL resolver or a
// caller-supplied matched-row flag. Policy rows remain private to this store.
type NativeAdminDirectRegistrationPolicyRepository struct{ Pool NativeAdminDirectPool }

func NewNativeAdminDirectRegistrationPolicyRepository(pool NativeAdminDirectPool) (*NativeAdminDirectRegistrationPolicyRepository, error) {
	if pool.ReadDB == nil || pool.CommandDB == nil || pool.ReadDB == pool.CommandDB || pool.Timeout <= 0 ||
		!nativeAdminDirectBindingValid(pool.Binding) || !database.LegacyCommandUsesMatchedRows(pool.CommandDB) {
		return nil, ErrNativeAdminDirectPool
	}
	return &NativeAdminDirectRegistrationPolicyRepository{Pool: pool}, nil
}

const nativeRegistrationPolicyForeignKeySQL = "SELECT COUNT(*) FROM information_schema.REFERENTIAL_CONSTRAINTS WHERE (CONSTRAINT_SCHEMA=DATABASE() AND TABLE_NAME='wap_sms_reg') OR (UNIQUE_CONSTRAINT_SCHEMA=DATABASE() AND REFERENCED_TABLE_NAME='wap_sms_reg')"

func nativeDirectRegistrationPolicyDDLProven(ddl string) bool {
	return nativeRegistrationPolicyDDLProven(strings.ReplaceAll(ddl, "\r\n", "\n"))
}

func (r NativeAdminDirectRegistrationPolicyRepository) guard(ctx context.Context, conn *sql.Conn, packet int64) error {
	if err := guardNativeAdminDirectBinding(ctx, conn, r.Pool.Binding); err != nil {
		return err
	}
	if err := guardSMSRegMutationWithDDL(ctx, conn, packet, nativeDirectRegistrationPolicyDDLProven); err != nil {
		return err
	}
	var foreign int64
	if err := conn.QueryRowContext(ctx, nativeRegistrationPolicyForeignKeySQL).Scan(&foreign); err != nil {
		return err
	}
	if foreign != 0 {
		return smsRegPending("native registration policy foreign-key dependencies")
	}
	return nil
}

func (r NativeAdminDirectRegistrationPolicyRepository) open(ctx context.Context, packet int64, command bool) (*sql.Conn, context.Context, context.CancelFunc, error) {
	if _, err := NewNativeAdminDirectRegistrationPolicyRepository(r.Pool); err != nil {
		return nil, ctx, func() {}, err
	}
	var conn *sql.Conn
	var leased context.Context
	var cancel context.CancelFunc
	var err error
	if command {
		conn, leased, cancel, err = r.Pool.OpenCommand(ctx)
	} else {
		conn, leased, cancel, err = r.Pool.OpenRead(ctx)
	}
	if err != nil {
		return nil, leased, cancel, err
	}
	if err := r.guard(leased, conn, packet); err != nil {
		err = errors.Join(err, conn.Close())
		cancel()
		return nil, leased, cancel, err
	}
	return conn, leased, cancel, nil
}

func (r NativeAdminDirectRegistrationPolicyRepository) Read(ctx context.Context, siteID int64) (NativeAdminRegistrationPolicy, error) {
	return readNativeAdminRegistrationPolicy(ctx, siteID, func(ctx context.Context, packet int64) (*sql.Conn, context.Context, context.CancelFunc, error) {
		return r.open(ctx, packet, false)
	}, r.guard)
}

func (r NativeAdminDirectRegistrationPolicyRepository) Save(ctx context.Context, siteID int64, input NativeAdminRegistrationPolicyInput) (NativeAdminRegistrationPolicySaveResult, error) {
	return saveNativeAdminRegistrationPolicy(ctx, siteID, input, func(ctx context.Context, packet int64) (*sql.Conn, context.Context, context.CancelFunc, error) {
		return r.open(ctx, packet, true)
	}, r.guard)
}
