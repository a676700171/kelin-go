package repository

import (
	"context"
	"errors"
	"strings"

	"kelin-go/internal/auth"
)

// Capture the actual ten complete definitions on one bound read lease. No DDL
// fixture or caller readiness boolean can authorize a later command lease.
func CaptureNativeForumReplySchema(ctx context.Context, pool NativeAdminDirectPool) (schema map[string]string, err error) {
	conn, ctx, cancel, err := pool.OpenRead(ctx)
	if err != nil {
		return nil, err
	}
	defer func() {
		err = errors.Join(err, conn.Close())
		cancel()
		if err != nil {
			schema = nil
		}
	}()
	schema = make(map[string]string, len(nativeReplyTables))
	reader := NativeForumReplyRepository{Pool: pool, Schema: schema}
	for _, table := range nativeReplyTables {
		qualified, e := reader.table(table)
		if e != nil {
			return nil, e
		}
		var name, ddl string
		if e := conn.QueryRowContext(ctx, "SHOW CREATE TABLE "+qualified).Scan(&name, &ddl); e != nil {
			return nil, e
		}
		if name != table || !strings.HasPrefix(ddl, "CREATE TABLE `"+table+"` (") || !strings.Contains(ddl, "ENGINE=InnoDB") {
			return nil, auth.ErrNativeForumReply
		}
		schema[table] = ddl
	}
	// The ordinary typed reply/post/bank providers enforce their mapped DDL
	// contracts here and all complete definitions again before each operation.
	if err := reader.guard(ctx, conn, false); err != nil {
		return nil, err
	}
	return schema, nil
}
