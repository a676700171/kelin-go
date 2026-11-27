package repository

import (
	"context"
	"fmt"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// The DDL witnesses pin both primary keys. The type path is checked on the
// specific type ID, so other type rows with the same path cannot widen the update.
const wapLinkClassTotalRefreshSQL = "UPDATE `class` AS c JOIN `systype` AS s ON c.`typeid`=s.`typeid` " +
	"CROSS JOIN (SELECT COUNT(*) AS n FROM `wap_link` WHERE `userid`=? AND `book_classid`=?) AS fresh " +
	"SET c.`total`=fresh.n WHERE c.`userid`=? AND c.`classid`=? AND c.`typeid`=? " +
	"AND CAST(s.`typepath` AS BINARY)=CAST('link/index.aspx' AS BINARY) " +
	"AND c.`total` IS NOT NULL AND c.`total`<>fresh.n AND fresh.n<=2147483647"

// RefreshWAPLinkClassTotal is limited to a real, authorized friend-link class.
// The stored total comes from the same SQL statement, not the page total.
// Its Int32 limit matches the list Count even if new rows appeared since that read.
func (r *WAPBLLRuntime) RefreshWAPLinkClassTotal(ctx context.Context, instance func() (legacy.Text, error), site, column int64, class *auth.WAPClassModel) error {
	if column == 0 {
		return nil
	}
	if site <= 0 || column < 0 || class == nil || class.UserID != site || class.ClassID != column ||
		class.TypeID <= 0 || class.TypePath.String() != "link/index.aspx" {
		return fmt.Errorf("%w: scoped friend-link class", ErrWAPClassTotalStoragePending)
	}
	if instance == nil {
		return fmt.Errorf("%w: WapTool instance", ErrWAPClassTotalStoragePending)
	}
	typeID := class.TypeID
	name, err := instance()
	if err != nil {
		return err
	}
	dal, err := r.NewNavigationDAL(name)
	if err != nil {
		return err
	}
	if dal == nil || !dal.resolved || dal.connection.CommandDB == nil {
		return fmt.Errorf("%w: saved friend-link class command pool", ErrWAPClassTotalStoragePending)
	}
	conn, err := dal.connection.CommandDB.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	if err := guardWapIndexEditWrite(ctx, conn, "class", linkReturnClassDDLProven); err != nil {
		return fmt.Errorf("%w: class write guard: %w", ErrWAPClassTotalStoragePending, err)
	}
	for _, table := range []struct {
		name  string
		query string
		proof func(string) bool
	}{
		{"wap_link", "SHOW CREATE TABLE `wap_link`", linkAddDDLProven},
		{"systype", "SHOW CREATE TABLE `systype`", linkClassConfigAllSystypeDDLProven},
	} {
		var observed, ddl string
		if err := conn.QueryRowContext(ctx, table.query).Scan(&observed, &ddl); err != nil {
			return fmt.Errorf("%w: %s metadata: %w", ErrWAPClassTotalStoragePending, table.name, err)
		}
		if observed != table.name || !table.proof(ddl) {
			return fmt.Errorf("%w: mapped %s schema", ErrWAPClassTotalStoragePending, table.name)
		}
	}
	_, err = conn.ExecContext(ctx, wapLinkClassTotalRefreshSQL, site, column, site, column, typeID)
	return err
}
