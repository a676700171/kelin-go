package repository

import (
	"context"
	"errors"

	"kelin-go/internal/auth"
	"kelin-go/internal/database"
)

type nativeSigninStartupTable struct {
	Table  string
	Writes []string
}

// One inventory of this module's actual command capabilities. These are only
// names passed to the same runtime metadata guards, never SQL statements.
var nativeSigninStartupTables = []nativeSigninStartupTable{
	{"wap_qiandao", []string{"INSERT", "DELETE"}},
	{"wap_qiandao_total", []string{"INSERT", "UPDATE"}},
	{"wap_qiandao_config", []string{"INSERT", "UPDATE"}},
	{"user", []string{"UPDATE"}},
	{"wap_message", []string{"INSERT"}},
	{"wap_action", []string{"UPDATE"}},
	{"wap_banklog", []string{"INSERT"}},
}

type NativeSigninStartupFailure struct {
	Table, Privilege string
	Cause            error
}

func (e *NativeSigninStartupFailure) Error() string {
	return "native signin startup metadata failed at " + e.Table + " " + e.Privilege
}
func (e *NativeSigninStartupFailure) Unwrap() error { return e.Cause }

// ValidateStartup takes exactly one read-pool lease. It checks SELECT and each
// required write privilege on that read connection using SHOW/metadata SELECT,
// but never opens the command pool, executes DML, reads online/SID/business
// cells, inserts missing defaults, or installs a listener. Command qualification
// is the existing connector registry proof, not an application-supplied flag.
func (r NativeSigninRepository) ValidateStartup(ctx context.Context) (err error) {
	if ctx == nil {
		return auth.ErrNativeSignin
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if r.Pool.ReadDB == nil || r.Pool.CommandDB == nil || r.Pool.ReadDB == r.Pool.CommandDB || !database.LegacyCommandUsesMatchedRows(r.Pool.CommandDB) {
		return errors.Join(auth.ErrNativeSignin, ErrNativeAdminDirectPool)
	}
	conn, leaseContext, cancel, err := r.Pool.OpenRead(ctx)
	if cancel != nil {
		defer cancel()
	}
	if err != nil {
		return err
	}
	// Check cancellation both before and after Close, without discarding an
	// earlier guard/query/close error. cancel runs after this deferred receipt.
	defer func() { err = errors.Join(err, leaseContext.Err(), conn.Close(), leaseContext.Err()) }()
	failure := func(table, privilege string, cause error) error {
		return &NativeSigninStartupFailure{Table: table, Privilege: privilege, Cause: errors.Join(auth.ErrNativeSignin, cause)}
	}
	for _, table := range nativeSigninStartupTables {
		if err = leaseContext.Err(); err != nil {
			return err
		}
		if err = r.guard(leaseContext, conn, table.Table, ""); err != nil {
			return failure(table.Table, "DDL", err)
		}
		// Read metadata success alone does not prove the ordinary SELECT needed
		// by runtime reads. The existing exact-scope guard also requires TRIGGER
		// visibility; no broad or caller-defined privilege rule is introduced.
		if err = nativeRelationsPrivilege(leaseContext, conn, r.Pool.Binding.Schema, table.Table, "SELECT"); err != nil {
			return failure(table.Table, "SELECT", err)
		}
		for _, privilege := range table.Writes {
			if err = leaseContext.Err(); err != nil {
				return err
			}
			if err = r.guard(leaseContext, conn, table.Table, privilege); err != nil {
				return failure(table.Table, privilege, err)
			}
		}
	}
	return leaseContext.Err()
}
