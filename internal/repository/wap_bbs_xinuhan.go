package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type wapBBSXiNuHanEvent struct {
	Stage, Name, Number, ValueType string
	Text, Right                    legacy.Text
	Completed                      bool
}

type wapBBSXiNuHanParameter struct {
	Name  string
	Value legacy.Text
	Size  int32
}

type wapBBSXiNuHanCommand struct {
	SQL        legacy.Text
	Parameters []wapBBSXiNuHanParameter
	Column     string
	Operator   string
}

func runWAPBBSXiNuHan(site, id, typ legacy.Text, observe func(*wapBBSXiNuHanEvent) error, execute func(wapBBSXiNuHanCommand) (int64, error)) error {
	begin := func(stage, name string, action func(*wapBBSXiNuHanEvent) error) error {
		event := &wapBBSXiNuHanEvent{Stage: stage, Name: name}
		if observe != nil {
			if err := observe(event); err != nil {
				return err
			}
		}
		if err := action(event); err != nil {
			return err
		}
		event.Completed = true
		return nil
	}
	command := wapBBSXiNuHanCommand{}
	appendSQL := func(text string) error {
		return begin("append", "", func(event *wapBBSXiNuHanEvent) error {
			event.Text = legacy.TextFromString(text)
			command.SQL = append(command.SQL, event.Text...)
			return nil
		})
	}
	if err := appendSQL("update wap_bbs set "); err != nil {
		return err
	}
	for _, branch := range []struct{ typ, column, operator string }{
		{"0", "book_click", "+"}, {"1", "suport", "+"}, {"2", "oppose", "+"}, {"+1", "book_re", "+"}, {"-1", "book_re", "-"},
	} {
		matched := false
		if err := begin("equal", "", func(event *wapBBSXiNuHanEvent) error {
			event.Text, event.Right = typ, legacy.TextFromString(branch.typ)
			matched = slices.Equal(typ, event.Right)
			event.Number = "0"
			if matched {
				event.Number = "1"
			}
			return nil
		}); err != nil {
			return err
		}
		if matched {
			command.Column, command.Operator = branch.column, branch.operator
			if err := appendSQL(branch.column + "=" + branch.column + " " + branch.operator + " 1 "); err != nil {
				return err
			}
			break
		}
	}
	if err := appendSQL(" where userid=@siteid and id=@id  "); err != nil {
		return err
	}
	for _, name := range []string{"@siteid", "@id"} {
		if err := begin("new-parameter", name, func(event *wapBBSXiNuHanEvent) error {
			event.Number = "0" // SqlDbType.BigInt, with no explicit Size.
			command.Parameters = append(command.Parameters, wapBBSXiNuHanParameter{Name: name})
			return nil
		}); err != nil {
			return err
		}
	}
	for i, value := range []legacy.Text{site, id} {
		if err := begin("set-value", command.Parameters[i].Name, func(event *wapBBSXiNuHanEvent) error {
			event.Text = value
			if value != nil {
				event.ValueType = "System.String"
			}
			command.Parameters[i].Value = value
			command.Parameters[i].Size = int32(len(value))
			return nil
		}); err != nil {
			return err
		}
	}
	if err := begin("sql-text", "", func(event *wapBBSXiNuHanEvent) error {
		event.Text = command.SQL
		return nil
	}); err != nil {
		return err
	}
	return begin("execute", "", func(event *wapBBSXiNuHanEvent) error {
		count, err := execute(command)
		if err == nil {
			event.Number = strconv.FormatInt(count, 10)
		}
		return err
	})
}

func wapBBSXiNuHanNativeSQL(command wapBBSXiNuHanCommand) string {
	assignment := ""
	if command.Column != "" {
		assignment = "`" + command.Column + "`=`" + command.Column + "` " + command.Operator + " 1 "
	}
	return "UPDATE `wap_bbs` SET " + assignment + " WHERE `userid`=? AND `id`=?"
}

func wapBBSXiNuHanDDLProven(ddl string) bool {
	for name, kind := range map[string]string{"book_title": "varchar(200)", "book_author": "varchar(50)", "book_pub": "varchar(50)", "book_content": "longtext", "whylock": "longtext", "freeRule": "longtext"} {
		prefix := "\n  `" + name + "` " + kind
		ddl = strings.Replace(ddl, prefix+" CHARACTER SET utf8mb4 COLLATE utf8mb4_bin", prefix+" COLLATE utf8mb4_bin", 1)
	}
	lines := strings.Split(ddl, "\n")
	lines[len(lines)-1] = visitWriteDDLIdentityLine(lines[len(lines)-1])
	return fmt.Sprintf("%X", sha256.Sum256([]byte(strings.Join(lines, "\n")))) == "2A2CA5B817D9208BC2097FF5A82C59F43072CD5AEA3C515E1F5C5F10812ECEFE"
}

func guardWAPBBSXiNuHan(ctx context.Context, conn *sql.Conn) error {
	return guardWAPBBSXiNuHanDDL(ctx, conn, wapBBSXiNuHanDDLProven)
}

func guardWAPBBSXiNuHanDDL(ctx context.Context, conn *sql.Conn, ddlProven func(string) bool) error {
	var mode, client, connection, results, catalog, roles string
	var auto int
	if err := conn.QueryRowContext(ctx, "SELECT @@session.sql_mode,@@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE()").Scan(&mode, &auto, &client, &connection, &results, &catalog, &roles); err != nil {
		return err
	}
	strict := false
	for _, value := range strings.Split(mode, ",") {
		strict = strict || value == "STRICT_ALL_TABLES" || value == "STRICT_TRANS_TABLES"
	}
	if !strict || auto != 1 || client != "utf8mb4" || connection != "utf8mb4" || results != "utf8mb4" || roles != "NONE" {
		return bbsListPending("XiNuHan strict/autocommit/native connection profile")
	}
	if err := guardWAPWriteTableMetadata(ctx, conn, "wap_bbs", ddlProven, catalog); err != nil {
		if errors.Is(err, auth.ErrWAPUserVisitDALPending) {
			return fmt.Errorf("%w: XiNuHan table evidence: %w", ErrWAPBBSListStoragePending, err)
		}
		return err
	}
	return nil
}

func wapBBSXiNuHanError(err error) error {
	var native *mysql.MySQLError
	if errors.As(err, &native) {
		switch native.Number {
		case 1064:
			return &WAPBBSListSQLError{Number: 156}
		case 1264, 1690:
			return &WAPBBSListSQLError{Number: 8115}
		case 1142, 1143:
			return bbsListPending("XiNuHan existing UPDATE permission")
		}
	}
	return err
}

func (c *WAPBLLConnection) executeWAPBBSXiNuHan(ctx context.Context, command wapBBSXiNuHanCommand) (int64, error) {
	return c.executeWAPBBSXiNuHanWithDDL(ctx, command, wapBBSXiNuHanCommandDDLProven(command))
}

func (c *WAPBLLConnection) executeWAPBBSXiNuHanWithDDL(ctx context.Context, command wapBBSXiNuHanCommand, ddlProven func(string) bool) (int64, error) {
	conn, err := c.bbsListConnection(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var args []any
	// Original Open precedes SqlClient coercion. The saved parameter order also
	// determines which conversion error wins over invalid type SQL or metadata.
	for _, parameter := range command.Parameters {
		value, err := legacy.CoerceSQLBigInt(parameter.Value)
		if err != nil {
			return 0, err
		}
		if value == nil {
			args = append(args, nil) // Original DbHelper attaches DBNull for null Value.
		} else {
			args = append(args, *value)
		}
	}
	if command.Column != "" {
		if !c.userVisitWriteFoundRows {
			return 0, bbsListPending("XiNuHan connector matched-row proof")
		}
		if err := guardWAPBBSXiNuHanDDL(ctx, conn, ddlProven); err != nil {
			return 0, err
		}
	}
	// Unknown type keeps the original invalid empty SET, not a new business
	// validation rule. This syntax-only command cannot modify a row.
	result, err := conn.ExecContext(ctx, wapBBSXiNuHanNativeSQL(command), args...)
	if err != nil {
		return 0, wapBBSXiNuHanError(err)
	}
	return result.RowsAffected()
}

func (b *WAPBBSListBLL) UpdateXiNuHan(siteid, id, typ legacy.Text) error {
	connection, err := b.connection()
	if err != nil {
		return err
	}
	return runWAPBBSXiNuHan(siteid, id, typ, nil, func(command wapBBSXiNuHanCommand) (int64, error) {
		return connection.executeWAPBBSXiNuHan(b.ctx, command)
	})
}
