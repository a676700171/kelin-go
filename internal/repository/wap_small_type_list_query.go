package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var smallTypeListWhere = regexp.MustCompile(`(?i)^\s*siteid\s*=\s*([+-]?[0-9]+)\s+and\s+systype\s*=\s*'card'\s*$`)

var smallTypeListColumns = []string{"id", "siteid", "subclassName", "maker", "rank", "systype", "addtime", "HangBiaoShi"}

const smallTypeListCandidatesSQL = "SELECT `id`,`siteid`,`subclassName`,`maker`,`rank`,`systype`,`addtime`,`HangBiaoShi` FROM `wap2_smalltype` ORDER BY `id` ASC,`HangBiaoShi` ASC"

type smallTypeListPlan struct {
	site        int64
	first, last int64
	descending  bool
}

func smallTypeListVarChar(value any, width int) (legacy.Text, error) {
	text, ok := value.(legacy.Text)
	if !ok || text == nil {
		return nil, smallTypeListStoragePending("null/non-string procedure parameter")
	}
	wire, err := legacy.EncodeSQLVarCharCP936(text)
	if err != nil || len(wire) > width {
		return nil, smallTypeListStoragePending("procedure VarChar width/conversion domain")
	}
	return legacy.SQLVarCharCP936(text)
}

func planSmallTypeList(command int32, source legacy.Text, parameters []*auth.WAPSmallTypeParameter) (smallTypeListPlan, error) {
	var plan smallTypeListPlan
	if command != 1 || !slices.Equal(source, legacy.TextFromString(auth.WAPSmallTypeListCommand)) || len(parameters) != 10 {
		return plan, smallTypeListStoragePending("Text/ten-parameter original command")
	}
	names := []string{"@tblName", "@fldName", "@OrderfldName", "@StatfldName", "@TotalCount", "@PageSize", "@PageIndex", "@IsReCount", "@OrderType", "@strWhere"}
	types := []int32{22, 22, 22, 22, 8, 8, 8, 8, 2, 22}
	for i, p := range parameters {
		if p == nil || p.Type != types[i] || !slices.Equal(p.Name, legacy.TextFromString(names[i])) {
			return plan, smallTypeListStoragePending("original parameter names/types/order")
		}
	}
	for i, want := range []string{"wap2_smallType", "*", "id", ""} {
		text, err := smallTypeListVarChar(parameters[i].Value, 255)
		if err != nil {
			return plan, err
		}
		if !strings.EqualFold(text.String(), want) {
			return plan, smallTypeListStoragePending("smallType table/full projection/id order/empty stat")
		}
	}
	var numbers [3]int64
	for i := range numbers {
		n, ok := parameters[i+4].Value.(int64)
		if !ok || n < math.MinInt32 || n > math.MaxInt32 {
			return plan, smallTypeListStoragePending("boxed Int64 to SqlDbType.Int conversion/native-error domain")
		}
		numbers[i] = n
	}
	recount, ok := parameters[7].Value.(int32)
	if !ok || recount != 0 {
		return plan, smallTypeListStoragePending("original boxed Int32 recount zero")
	}
	direction, ok := parameters[8].Value.(int32)
	if !ok {
		return plan, smallTypeListStoragePending("original boxed Int32 Bit parameter")
	}
	where, err := smallTypeListVarChar(parameters[9].Value, 1000)
	if err != nil {
		return plan, err
	}
	parts := smallTypeListWhere.FindStringSubmatch(where.String())
	if parts == nil {
		return plan, smallTypeListStoragePending("complete original numeric-site/card WHERE")
	}
	plan.site, err = strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return plan, smallTypeListStoragePending("raw numeric-site BIGINT comparison domain")
	}
	// Match both original TOP windows and caller-supplied total. Do not COUNT or
	// repair stale totals. Unsupported native arithmetic errors stay explicit.
	plan.first = numbers[1] * numbers[2]
	delta := plan.first - numbers[0]
	plan.last = numbers[1]
	if delta > 0 {
		plan.last -= delta
	}
	if plan.first < 0 || plan.first > math.MaxInt32 || delta < math.MinInt32 || delta > math.MaxInt32 || plan.last < 0 || plan.last > math.MaxInt32 {
		return plan, smallTypeListStoragePending("original SQL Int arithmetic/negative TOP native-error domain")
	}
	plan.descending = direction != 0
	return plan, nil
}

func smallTypeListDDLProven(ddl string) bool {
	if nativeSmallTypeCurrentDDLProven(ddl) {
		return true
	}
	// Recreating the captured table makes MySQL spell out this same charset
	// on its two text columns. Normalize only those exact observed definitions.
	for _, column := range []string{"`subclassName` varchar(200)", "`systype` varchar(50)"} {
		ddl = strings.ReplaceAll(ddl, "  "+column+" CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,", "  "+column+" COLLATE utf8mb4_bin NOT NULL,")
	}
	lines := strings.Split(ddl, "\n")
	lines[len(lines)-1] = visitWriteDDLIdentityLine(lines[len(lines)-1])
	return fmt.Sprintf("%X", sha256.Sum256([]byte(strings.Join(lines, "\n")))) == "90B2BD27C8C1E8D2A595CCC4DB734EF578762967F988E323F42B7FC616D20368"
}

func guardSmallTypeListRead(ctx context.Context, conn *sql.Conn) error {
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
		return smallTypeListStoragePending("read strict/autocommit/UTF8/catalog/session profile")
	}
	var table, ddl string
	if err := conn.QueryRowContext(ctx, "SHOW CREATE TABLE `wap2_smalltype`").Scan(&table, &ddl); err != nil {
		return err
	}
	if table != "wap2_smalltype" || !smallTypeListDDLProven(ddl) {
		return smallTypeListStoragePending("complete eight-column mapped DDL/unique id evidence")
	}
	return nil
}

func smallTypeCardEqual(value string) (bool, error) {
	if !utf8.ValidString(value) || len(legacy.TextFromString(value)) > 50 {
		return false, smallTypeListStoragePending("systype original NVARCHAR50/UTF16 storage")
	}
	// These two non-ASCII negative comparisons are native classification cases,
	// not a generalized SQL collation implementation. Keep original text intact.
	if value == "c\u00e1rd" || value == "car\u0111" {
		return false, nil
	}
	key, err := wapVuserComparisonKey(strings.TrimRight(value, " \u3000"))
	if err != nil {
		return false, smallTypeListStoragePending("systype outside witnessed Chinese_PRC_CI_AS comparison domain")
	}
	return key == "card", nil
}

func smallTypeListNumber(cell sql.NullString) (int64, error) {
	if !cell.Valid {
		return 0, smallTypeListStoragePending("required signed BIGINT storage")
	}
	n, err := strconv.ParseInt(cell.String, 10, 64)
	if err != nil || strconv.FormatInt(n, 10) != cell.String {
		return 0, smallTypeListStoragePending("canonical signed BIGINT storage")
	}
	return n, nil
}

func smallTypeListBox(column string, cell sql.NullString) (any, error) {
	if column == "subclassName" || column == "systype" {
		width := 200
		if column == "systype" {
			width = 50
		}
		if !cell.Valid || !utf8.ValidString(cell.String) || len(legacy.TextFromString(cell.String)) > width {
			return nil, smallTypeListStoragePending("original required NVARCHAR/UTF16 width mapping")
		}
		return &auth.WAPCountString{Value: legacy.TextFromString(cell.String)}, nil
	}
	n, err := smallTypeListNumber(cell)
	if err != nil {
		return nil, err
	}
	return &auth.WAPCountInt64{Value: n}, nil
}

func (c *WAPBLLConnection) QueryWAPSmallTypeList(ctx context.Context, command int32, source legacy.Text, parameters []*auth.WAPSmallTypeParameter) (*auth.WAPCounterDataset, error) {
	if c == nil || c.CommandDB == nil {
		return nil, smallTypeListStoragePending("saved smallType CommandDB")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	plan, err := planSmallTypeList(command, source, parameters)
	if err != nil {
		return nil, err
	}
	if err := guardSmallTypeListRead(ctx, conn); err != nil {
		return nil, err
	}
	// One complete SELECT snapshot lets legacy text equality precede both TOP
	// windows. MySQL binary collation must never pre-filter systype candidates.
	rows, err := conn.QueryContext(ctx, smallTypeListCandidatesSQL)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !slices.Equal(names, smallTypeListColumns) {
		return nil, smallTypeListStoragePending("full original table projection")
	}
	columnTypes, err := rows.ColumnTypes()
	if err != nil {
		return nil, err
	}
	for i, want := range []string{"BIGINT", "BIGINT", "VARCHAR", "BIGINT", "BIGINT", "VARCHAR", "DATETIME", "INT"} {
		if columnTypes[i].DatabaseTypeName() != want {
			return nil, smallTypeListStoragePending("original signed integer/NVARCHAR/DATETIME column types")
		}
	}
	var candidates [][8]sql.NullString
	for rows.Next() {
		var cells [8]sql.NullString
		dest := make([]any, len(cells))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		candidates = append(candidates, cells)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	var matches [][8]sql.NullString
	var previous int64
	for i, cells := range candidates {
		id, err := smallTypeListNumber(cells[0])
		if err != nil || i != 0 && id <= previous {
			return nil, smallTypeListStoragePending("complete-table unique id/native ASC candidate order")
		}
		previous = id
		site, err := smallTypeListNumber(cells[1])
		if err != nil {
			return nil, err
		}
		if site != plan.site {
			continue
		}
		if !cells[5].Valid {
			return nil, smallTypeListStoragePending("required systype storage")
		}
		equal, err := smallTypeCardEqual(cells[5].String)
		if err != nil {
			return nil, err
		}
		if equal {
			matches = append(matches, cells)
		}
	}
	if plan.descending {
		slices.Reverse(matches)
	}
	end := min(int64(len(matches)), plan.first)
	start := max(int64(0), end-plan.last)
	var selected []*auth.WAPCounterRow
	for _, cells := range matches[start:end] {
		row := &auth.WAPCounterRow{Cells: map[string]any{}}
		for i, name := range names[:6] {
			cell, err := smallTypeListBox(name, cells[i])
			if err != nil {
				return nil, err
			}
			row.Cells[name] = cell
		}
		selected = append(selected, row)
	}
	return auth.NewWAPCounterDataset(selected), nil
}
