package repository

import (
	"context"
	"database/sql"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var toGroupViewClassColumns = strings.Split("classid,childid,userid,classname,typeid,position,smallimg,siteimg,sitelist,siterowremark,sitedowntip,hits,articlenum,adminusername,introduce,rank,creatdate,ismodel,ishidden,password,needMoney,subMoney,allowUser,topicID,bbsFace,bbsType,typename,typepath,type,remark,HangBiaoShi,total", ",")

func toGroupViewClassReadDDLProven(ddl string) bool {
	// Captured NULL date defaults affect inserts, not this read projection;
	// the witnessed physical row format does not change values or join keys.
	ddl = strings.Replace(ddl, "\n  `creatdate` datetime DEFAULT NULL,", "\n  `creatdate` datetime DEFAULT CURRENT_TIMESTAMP,", 1)
	ddl = strings.TrimSuffix(ddl, " ROW_FORMAT=DYNAMIC")
	return wapIndexEditClassDDLProven(ddl)
}

func toGroupViewSystypeDDLProven(ddl string) bool {
	ddl = strings.Replace(ddl, "\n  `createdate` datetime DEFAULT NULL,", "\n  `createdate` datetime DEFAULT CURRENT_TIMESTAMP,", 1)
	ddl = strings.TrimSuffix(ddl, " ROW_FORMAT=DYNAMIC")
	for name, kind := range map[string]string{"typename": "varchar(50)", "typepath": "varchar(1000)", "remark": "varchar(1000)"} {
		prefix := "\n  `" + name + "` " + kind
		ddl = strings.Replace(ddl, prefix+" CHARACTER SET utf8mb4 COLLATE utf8mb4_bin", prefix+" COLLATE utf8mb4_bin", 1)
	}
	return wapIndexEditDDLHash(ddl) == "3937E0B5A60FCDFD43FC71C1FE30ACD7757DB1C3DD085EF706818F33C4989F7D"
}

func guardToGroupViewClassRead(ctx context.Context, conn *sql.Conn, joined bool) error {
	var mode, zone, client, connection, results, catalog, roles string
	var auto, packet int64
	if err := conn.QueryRowContext(ctx, bbsUpdateSessionSQL).Scan(&mode, &zone, &auto, &client, &connection, &results, &catalog, &roles, &packet); err != nil {
		return err
	}
	strict := false
	for _, flag := range strings.Split(mode, ",") {
		strict = strict || flag == "STRICT_TRANS_TABLES" || flag == "STRICT_ALL_TABLES"
	}
	if !strict || auto != 1 || client != "utf8mb4" || connection != "utf8mb4" || results != "utf8mb4" || catalog == "" || roles != "NONE" {
		return toGroupViewClassStoragePending("read strict/autocommit/UTF8/catalog/session profile")
	}
	tables := []struct {
		name   string
		proven func(string) bool
	}{{"class", toGroupViewClassReadDDLProven}}
	if joined {
		tables = append(tables, struct {
			name   string
			proven func(string) bool
		}{"systype", toGroupViewSystypeDDLProven})
	}
	for _, expected := range tables {
		var table, ddl string
		if err := conn.QueryRowContext(ctx, "SHOW CREATE TABLE `"+expected.name+"`").Scan(&table, &ddl); err != nil {
			return err
		}
		if table != expected.name || !expected.proven(ddl) {
			return toGroupViewClassStoragePending("complete " + expected.name + " DDL/unique join key")
		}
	}
	return nil
}

func toGroupViewClassReadCells(rows *sql.Rows, expected []string) ([][]sql.NullString, error) {
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !slices.Equal(names, expected) {
		return nil, toGroupViewClassStoragePending("original class projection order")
	}
	var result [][]sql.NullString
	for rows.Next() {
		cells := make([]sql.NullString, len(names))
		dest := make([]any, len(cells))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		result = append(result, cells)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return result, nil
}

func toGroupViewClassNumber(cell sql.NullString, bits int) (int64, error) {
	n, err := strconv.ParseInt(cell.String, 10, bits)
	if err != nil || !cell.Valid || strconv.FormatInt(n, 10) != cell.String {
		return 0, toGroupViewClassStoragePending("canonical boxed class integer storage")
	}
	return n, nil
}

func toGroupViewClassMatches(cell sql.NullString, filter toGroupViewClassFilter) (bool, error) {
	if !cell.Valid {
		return false, nil
	}
	return toGroupViewClassAllowUserCandidate(cell.String, filter)
}

func toGroupViewClassDateTime(value string) (legacy.CLRDateTimeValue, error) {
	date, err := time.Parse("2006-01-02 15:04:05", value)
	if err != nil || date.Format("2006-01-02 15:04:05") != value || date.Second() != 0 || value < "1900-01-01 00:00:00" || value > "2079-06-06 23:59:00" {
		return legacy.CLRDateTimeValue{}, toGroupViewClassStoragePending("original class SQL SMALLDATETIME minute/range wall-clock storage")
	}
	// SQL SMALLDATETIME is an unspecified wall clock, not a UTC instant to convert
	// through the business timezone (which would shift it by eight hours).
	wall := legacy.CLRDateTimeValue{Ticks: (date.Unix() + 62135596800) * 10000000}
	return wall, wall.Validate()
}

func toGroupViewClassBox(column string, cell sql.NullString) (any, error) {
	if !cell.Valid {
		return &auth.WAPCountDBNull{}, nil
	}
	bits := 64
	switch column {
	case "classname", "position", "siteimg", "adminusername", "password", "needMoney", "subMoney", "allowUser", "topicID", "typename", "typepath", "remark", "smallimg", "siterowremark", "sitedowntip", "introduce", "bbsFace", "bbsType":
		width := map[string]int{"classname": 50, "position": 50, "siteimg": 255, "adminusername": 200, "password": 50, "needMoney": 10, "subMoney": 10, "allowUser": 500, "topicID": 50, "typename": 50, "typepath": 1000, "remark": 1000}[column]
		if !utf8.ValidString(cell.String) || width != 0 && len(legacy.TextFromString(cell.String)) > width {
			return nil, toGroupViewClassStoragePending("original class NVARCHAR/UTF16 width mapping")
		}
		return &auth.WAPCountString{Value: legacy.TextFromString(cell.String)}, nil
	case "creatdate":
		date, err := toGroupViewClassDateTime(cell.String)
		if err != nil {
			return nil, err
		}
		return &auth.WAPCounterDateTime{Value: date}, nil
	case "typeid", "sitelist", "articlenum", "HangBiaoShi":
		bits = 32
	case "ismodel", "ishidden", "type":
		bits = 16
	case "classid", "childid", "userid", "hits", "rank", "total":
	default:
		return nil, toGroupViewClassStoragePending("original class column type")
	}
	number, err := toGroupViewClassNumber(cell, bits)
	if err != nil {
		return nil, err
	}
	if bits == 16 {
		return &auth.WAPBBSListInt16{Value: int16(number)}, nil
	}
	if bits == 32 {
		return &auth.WAPCounterInt32{Value: int32(number)}, nil
	}
	return &auth.WAPCountInt64{Value: number}, nil
}

// Closed native/owned MySQL evidence accepts these bounded ASCII read leaves.
// Unknown comparison, storage and native-error domains still remain pending.
func (c *WAPBLLConnection) queryToGroupViewClassCountCandidate(ctx context.Context, command int32, source legacy.Text) (any, error) {
	if c == nil || c.CommandDB == nil {
		return nil, toGroupViewClassStoragePending("saved candidate class CommandDB")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	prefix := auth.WAPToGroupViewClassCountSQL + " where "
	if command != 1 || !strings.HasPrefix(source.String(), prefix) {
		return nil, toGroupViewClassStoragePending("original candidate class count command")
	}
	filter, err := planToGroupViewClassWhere(legacy.TextFromString(strings.TrimPrefix(source.String(), prefix)))
	if err != nil {
		return nil, err
	}
	if err := guardToGroupViewClassRead(ctx, conn, false); err != nil {
		return nil, err
	}
	rows, err := conn.QueryContext(ctx, toGroupViewClassCountCandidatesSQL, filter.site)
	if err != nil {
		return nil, err
	}
	candidates, err := toGroupViewClassReadCells(rows, []string{"classid", "allowUser"})
	if err != nil {
		return nil, err
	}
	var count int64
	for _, cells := range candidates {
		if _, err := toGroupViewClassNumber(cells[0], 64); err != nil {
			return nil, err
		}
		match, err := toGroupViewClassMatches(cells[1], filter)
		if err != nil {
			return nil, err
		}
		if match {
			count++
		}
	}
	if count > math.MaxInt32 {
		return nil, toGroupViewClassStoragePending("original SQL COUNT Int32 overflow")
	}
	return &auth.WAPCounterInt32{Value: int32(count)}, nil
}

func (c *WAPBLLConnection) queryToGroupViewClassListCandidate(ctx context.Context, command int32, source legacy.Text, parameters []*auth.WAPToGroupViewClassParameter) (*auth.WAPCounterDataset, error) {
	if c == nil || c.CommandDB == nil {
		return nil, toGroupViewClassStoragePending("saved candidate class CommandDB")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	plan, err := planToGroupViewClassList(command, source, parameters)
	if err != nil {
		return nil, err
	}
	if err := guardToGroupViewClassRead(ctx, conn, true); err != nil {
		return nil, err
	}
	rows, err := conn.QueryContext(ctx, toGroupViewClassListCandidatesSQL, plan.filter.site)
	if err != nil {
		return nil, err
	}
	candidates, err := toGroupViewClassReadCells(rows, toGroupViewClassColumns)
	if err != nil {
		return nil, err
	}
	var matches [][]sql.NullString
	var previous int64
	for i, cells := range candidates {
		id, err := toGroupViewClassNumber(cells[0], 64)
		if err != nil {
			return nil, err
		}
		if i != 0 && id >= previous {
			return nil, toGroupViewClassStoragePending("original unique classid/join descending order")
		}
		previous = id
		match, err := toGroupViewClassMatches(cells[22], plan.filter)
		if err != nil {
			return nil, err
		}
		if match {
			matches = append(matches, cells)
		}
	}
	var mapped []*auth.WAPCounterRow
	for _, cells := range toGroupViewClassWindow(matches, plan.first, plan.last) {
		row := &auth.WAPCounterRow{Cells: make(map[string]any, len(cells))}
		for i, column := range toGroupViewClassColumns {
			value, err := toGroupViewClassBox(column, cells[i])
			if err != nil {
				return nil, err
			}
			row.Cells[column] = value
		}
		mapped = append(mapped, row)
	}
	return auth.NewWAPCounterDataset(mapped), nil
}
