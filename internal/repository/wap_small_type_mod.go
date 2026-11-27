package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const smallTypeGetModelSQL = "SELECT `id`,`siteid`,`subclassName`,`maker`,`rank`,`systype` FROM `wap2_smalltype` WHERE `id`=? LIMIT 1"
const smallTypeUpdateSQL = "UPDATE `wap2_smalltype` SET `siteid`=?,`subclassName`=?,`maker`=?,`rank`=?,`systype`=? WHERE `id`=?"

func planSmallTypeGetModel(command int32, source legacy.Text, parameters []*auth.WAPSmallTypeParameter) (int64, error) {
	if command != 1 || !slices.Equal(source, legacy.TextFromString(auth.WAPSmallTypeGetModelCommand)) || len(parameters) != 1 {
		return 0, smallTypeListStoragePending("GetModel original Text/id parameter command")
	}
	p := parameters[0]
	if p == nil || p.Type != 0 || !slices.Equal(p.Name, legacy.TextFromString("@id")) {
		return 0, smallTypeListStoragePending("GetModel original signed BigInt id parameter")
	}
	id, ok := p.Value.(int64)
	if !ok {
		return 0, smallTypeListStoragePending("GetModel boxed signed BigInt id")
	}
	return id, nil
}

func smallTypeModNativeError(stage string, err error) error {
	var native *mysql.MySQLError
	if errors.As(err, &native) {
		return fmt.Errorf("%w: %s original SQL failure domain: %w", auth.ErrWAPSmallTypeListPending, stage, err)
	}
	return err
}

func (c *WAPBLLConnection) QueryWAPSmallTypeGetModel(ctx context.Context, command int32, source legacy.Text, parameters []*auth.WAPSmallTypeParameter) (*auth.WAPCounterDataset, error) {
	if c == nil || c.CommandDB == nil {
		return nil, smallTypeListStoragePending("GetModel saved CommandDB")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	id, err := planSmallTypeGetModel(command, source, parameters)
	if err != nil {
		return nil, err
	}
	if err := guardSmallTypeListRead(ctx, conn); err != nil {
		return nil, smallTypeModNativeError("GetModel metadata", err)
	}
	rows, err := conn.QueryContext(ctx, smallTypeGetModelSQL, id)
	if err != nil {
		return nil, smallTypeModNativeError("GetModel", err)
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !slices.Equal(names, smallTypeListColumns[:6]) {
		return nil, smallTypeListStoragePending("GetModel original six-column projection")
	}
	types, err := rows.ColumnTypes()
	if err != nil {
		return nil, err
	}
	if len(types) != len(names) {
		return nil, smallTypeListStoragePending("GetModel complete column type metadata")
	}
	for i, want := range []string{"BIGINT", "BIGINT", "VARCHAR", "BIGINT", "BIGINT", "VARCHAR"} {
		if types[i].DatabaseTypeName() != want {
			return nil, smallTypeListStoragePending("GetModel original signed integer/NVARCHAR column types")
		}
	}
	var selected []*auth.WAPCounterRow
	for rows.Next() {
		if len(selected) != 0 {
			return nil, smallTypeListStoragePending("GetModel witnessed unique id/first-row projection")
		}
		var cells [6]sql.NullString
		dest := make([]any, len(cells))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, smallTypeModNativeError("GetModel row", err)
		}
		row := &auth.WAPCounterRow{Cells: map[string]any{}}
		for i, name := range names {
			cell, err := smallTypeListBox(name, cells[i])
			if err != nil {
				return nil, err
			}
			row.Cells[name] = cell
		}
		selected = append(selected, row)
	}
	if err := rows.Err(); err != nil {
		return nil, smallTypeModNativeError("GetModel rows", err)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return auth.NewWAPCounterDataset(selected), nil
}

func planSmallTypeUpdate(command int32, source legacy.Text, parameters []*auth.WAPSmallTypeParameter) (smallTypeAddPlan, error) {
	p := smallTypeAddPlan{packetBytes: 4096}
	if command != 1 || !slices.Equal(source, legacy.TextFromString(auth.WAPSmallTypeUpdateCommand)) || len(parameters) != 6 {
		return p, smallTypeListStoragePending("Update original Text/six-parameter command")
	}
	converted := make([]any, len(parameters))
	for i, name := range []string{"id", "siteid", "subclassName", "maker", "rank", "systype"} {
		parameter := parameters[i]
		typ := int32(0)
		if i == 2 || i == 5 {
			typ = 12
		}
		if parameter == nil || parameter.Type != typ || !slices.Equal(parameter.Name, legacy.TextFromString("@"+name)) {
			return p, smallTypeListStoragePending("Update original parameter names/types/order")
		}
		if typ == 0 {
			n, ok := parameter.Value.(int64)
			if !ok {
				return p, smallTypeListStoragePending("Update boxed signed BigInt model property")
			}
			converted[i] = n
			continue
		}
		text, ok := parameter.Value.(legacy.Text)
		width := 200
		if i == 5 {
			width = 50
		}
		if !ok || text == nil || len(text) > width || !replyAddWellFormed(text) {
			return p, smallTypeListStoragePending("Update required NVARCHAR UTF16 width/surrogate/native-failure domain")
		}
		converted[i] = text.String()
		p.packetBytes += int64(len(text.String()))*2 + 32
	}
	p.args = append(converted[1:], converted[0])
	return p, nil
}

func guardSmallTypeUpdate(ctx context.Context, conn *sql.Conn, packetBytes int64) error {
	var mode, zone, client, connection, results, catalog, roles string
	var auto, packet int64
	if err := conn.QueryRowContext(ctx, bbsUpdateSessionSQL).Scan(&mode, &zone, &auto, &client, &connection, &results, &catalog, &roles, &packet); err != nil {
		return err
	}
	flags := strings.Split(mode, ",")
	if !(slices.Contains(flags, "STRICT_TRANS_TABLES") || slices.Contains(flags, "STRICT_ALL_TABLES")) || auto != 1 || client != "utf8mb4" || connection != "utf8mb4" || results != "utf8mb4" || roles != "NONE" || packetBytes >= packet {
		return smallTypeListStoragePending("Update strict/autocommit/UTF8/packet session profile")
	}
	if err := guardWAPWriteTableMetadata(ctx, conn, "wap2_smalltype", smallTypeListDDLProven, catalog); err != nil {
		return fmt.Errorf("%w: Update metadata: %w", auth.ErrWAPSmallTypeListPending, err)
	}
	return nil
}

func (c *WAPBLLConnection) ExecuteWAPSmallTypeUpdate(ctx context.Context, command int32, source legacy.Text, parameters []*auth.WAPSmallTypeParameter) (int64, error) {
	if c == nil || c.CommandDB == nil {
		return 0, smallTypeListStoragePending("Update saved CommandDB")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	plan, err := planSmallTypeUpdate(command, source, parameters)
	if err != nil {
		return 0, err
	}
	if err := guardSmallTypeUpdate(ctx, conn, plan.packetBytes); err != nil {
		return 0, err
	}
	// The original void Update ignores affected rows and has no identity query.
	_, err = conn.ExecContext(ctx, smallTypeUpdateSQL, plan.args...)
	return 0, smallTypeModNativeError("Update", err)
}
