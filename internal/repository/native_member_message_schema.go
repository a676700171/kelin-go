package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/go-sql-driver/mysql"

	"kelin-go/internal/auth"
)

type NativeMemberMessageOptionalSchema struct {
	CodeReady, UAReady bool
	CodeTable          string
	// Actual missing-table/proof/query causes are retained for parent logging.
	// They do not make optional providers ready or fabricate empty module rows.
	CodeError, UAError error
}

func nativeMessageSchemaMissing(cause error) bool {
	var sqlError *mysql.MySQLError
	return errors.As(cause, &sqlError) && sqlError.Number == 1146
}

// CaptureNativeMemberMessageRepository constructs from the actual selected
// native Pool, never a schema JSON fixture. It only reads metadata. The parent
// remains responsible for main binding, SQL execution and service publication.
func CaptureNativeMemberMessageRepository(ctx context.Context, pool NativeAdminDirectPool) (out NativeMemberMessageRepository, optional NativeMemberMessageOptionalSchema, err error) {
	out = NativeMemberMessageRepository{Pool: pool, Schema: map[string]string{}}
	if ctx == nil || !out.MessageStoragePoolConfigured() {
		return out, optional, auth.ErrNativeMemberMessage
	}
	conn, ctx, cancel, e := pool.OpenRead(ctx)
	if e != nil {
		return out, optional, e
	}
	defer func() { err = errors.Join(err, conn.Close()); cancel() }()
	capture := func(name string, code bool) (string, string, error) {
		qualified, e := out.table(name)
		if e != nil {
			return "", "", e
		}
		var actual, ddl string
		if e := conn.QueryRowContext(ctx, "SHOW CREATE TABLE "+qualified).Scan(&actual, &ddl); e != nil {
			return "", "", e
		}
		// SHOW may echo the requested alias while its exact header names the
		// lower physical code table. Only these two known code names qualify.
		if code && (name == "wap3_ModelFunc" || name == "wap3_modelfunc") && (actual == "wap3_ModelFunc" || actual == "wap3_modelfunc") && strings.HasPrefix(ddl, "CREATE TABLE `wap3_modelfunc` (") {
			actual = "wap3_modelfunc"
		}
		if (!code && actual != name) || (code && actual != "wap3_ModelFunc" && actual != "wap3_modelfunc") || !strings.HasPrefix(ddl, "CREATE TABLE `"+actual+"` (") || !strings.Contains(ddl, "ENGINE=InnoDB") {
			return "", "", fmt.Errorf("%w: actual message schema identity %s", auth.ErrNativeMemberMessage, name)
		}
		return actual, ddl, nil
	}
	for _, name := range nativeMessageTables {
		actual, ddl, e := capture(name, false)
		if e != nil {
			return out, optional, e
		}
		if name == "wap_message" && !nativeMessageDDLProven(ddl) || name == "wap_banklog" && !nativeBankLogDDLProven(ddl) {
			return out, optional, fmt.Errorf("%w: original message schema mapping %s", auth.ErrNativeMemberMessage, name)
		}
		out.Schema[actual] = ddl
	}
	actual, ddl, e := capture("wap3_ModelFunc", true)
	if nativeMessageSchemaMissing(e) {
		actual, ddl, e = capture("wap3_modelfunc", true)
	}
	if e == nil {
		out.CodeTable = actual
		out.Schema[actual] = ddl
		optional.CodeReady = true
		optional.CodeTable = actual
	} else {
		optional.CodeError = e
	}
	actual, ddl, e = capture("wap2_mobile_ua", false)
	if e == nil {
		out.Schema[actual] = ddl
		optional.UAReady = true
	} else {
		optional.UAError = e
	}
	if e := ctx.Err(); e != nil {
		return out, optional, e
	}
	if !out.MessageStorageReady() {
		return out, optional, auth.ErrNativeMemberMessage
	}
	return out, optional, nil
}

func (r NativeMemberMessageRepository) MessageStoragePoolConfigured() bool {
	return r.Pool.ReadDB != nil && r.Pool.CommandDB != nil && r.Pool.Timeout > 0 && nativeAdminDirectBindingValid(r.Pool.Binding)
}
