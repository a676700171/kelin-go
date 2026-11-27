package repository

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrWAPLinkAdminDel00WritePending = fmt.Errorf("%w: Link super-admin id-only DELETE storage", auth.ErrWAPLinkPending)

const linkAdminDel00SQL = "DELETE FROM `wap_link` WHERE `id`=?"

func linkAdminDel00WritePending(stage string) error {
	return fmt.Errorf("%w: %s", ErrWAPLinkAdminDel00WritePending, stage)
}

func planWAPLinkAdminDel00Write(source legacy.Text) (int64, error) {
	prefix := legacy.TextFromString("delete from wap_link where id=")
	if len(source) <= len(prefix) {
		return 0, linkAdminDel00WritePending("original parsed id-only command")
	}
	for i, unit := range prefix {
		if source[i] != unit {
			return 0, linkAdminDel00WritePending("original parsed id-only command")
		}
	}
	value := source[len(prefix):]
	for i, unit := range value {
		if unit == '-' && i == 0 {
			continue
		}
		if unit < '0' || unit > '9' {
			return 0, linkAdminDel00WritePending("canonical signed Int64 literal")
		}
	}
	n, err := strconv.ParseInt(value.String(), 10, 64)
	if err != nil || strconv.FormatInt(n, 10) != value.String() {
		return 0, linkAdminDel00WritePending("canonical signed Int64 literal")
	}
	return n, nil
}

func guardWAPLinkAdminDel00Write(ctx context.Context, conn *sql.Conn) error {
	var mode, zone, client, encoding, results, catalog, roles string
	var auto, packet int64
	if err := conn.QueryRowContext(ctx, linkViewWriteSessionSQL).Scan(&mode, &zone, &auto, &client, &encoding, &results, &catalog, &roles, &packet); err != nil {
		return err
	}
	strict := false
	for _, flag := range strings.Split(mode, ",") {
		strict = strict || flag == "STRICT_TRANS_TABLES" || flag == "STRICT_ALL_TABLES"
	}
	if !strict || zone != "+08:00" || auto != 1 || client != "utf8mb4" || encoding != "utf8mb4" || results != "utf8mb4" || roles != "NONE" || packet <= 4096 {
		return linkAdminDel00WritePending("strict/autocommit/UTF8/role/packet profile")
	}
	return guardWAPWriteTableMetadata(ctx, conn, "wap_link", linkAddDDLProven, catalog)
}

func (c *WAPBLLConnection) ExecuteWAPLinkAdminDel00Query(ctx context.Context, source legacy.Text) (int32, error) {
	if c == nil || c.CommandDB == nil {
		return 0, linkAdminDel00WritePending("saved MainBLL command pool")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	// MainBLL uses ExecuteQuery's default timeout, not DbHelperSQL's 120s.
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if len(source) == 0 {
		return 0, &WAPUserVisitEmptyCommand{}
	}
	if len(source) == 1 && source[0] == ' ' {
		return -1, nil
	}
	id, err := planWAPLinkAdminDel00Write(source)
	if err != nil {
		return 0, err
	}
	if err := guardWAPLinkAdminDel00Write(ctx, conn); err != nil {
		return 0, err
	}
	result, err := conn.ExecContext(ctx, linkAdminDel00SQL, id)
	if err != nil {
		return 0, err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	if n < 0 || n > math.MaxInt32 {
		return 0, linkAdminDel00WritePending("ExecuteQuery Int32 result")
	}
	return int32(n), nil
}

func (b *WAPUserBLL) UpdateWAPLinkAdminDel00SQL(ctx context.Context, source legacy.Text) (int64, error) {
	return b.updateBookManagementSQL(ctx, source, (*WAPBLLConnection).ExecuteWAPLinkAdminDel00Query, ErrWAPLinkAdminDel00WritePending)
}
