package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const domainDeleteQuery = "DELETE FROM `domainname` WHERE `ID`<>1 AND `siteid`=?"
const domainUpdateQuery = "UPDATE `domainname` SET `domain`=?,`realpath`=?,`title`=? WHERE `ID`<>1 AND `siteid`=?"

type domainWritePlan struct {
	query       string
	args        []any
	insert      bool
	packetBytes int64
}

// These three MainBll commands are separate from Visit's SQL grammar and the
// DomainName_BLL typed Add/Update methods, which this page never calls.
func planWAPDomainWrite(source legacy.Text) (domainWritePlan, error) {
	tokens, literals, err := userVisitWriteTokensWithSymbols(source, "(),=<>+-")
	if err != nil {
		return domainWritePlan{}, domainStoragePending("MainBll raw Domain token domain")
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}
	plan := domainWritePlan{packetBytes: 4096}
	var text []legacy.Text
	literal := func() (legacy.Text, error) {
		if p.pos >= len(tokens) || tokens[p.pos].kind != "string" {
			return nil, domainStoragePending("Domain non-N SQL literal")
		}
		index, err := strconv.Atoi(tokens[p.pos].text)
		if err != nil || index < 0 || index >= len(literals) {
			return nil, domainStoragePending("Domain literal slot")
		}
		p.pos++
		wire, err := legacy.SQLVarCharCP936(literals[index])
		if err != nil {
			return nil, domainStoragePending("Domain non-N CP936 conversion")
		}
		return wire, nil
	}
	switch {
	case p.take("delete"):
		if !p.take("from") || p.ident() != "domainname" {
			return plan, domainStoragePending("original Domain DELETE")
		}
		plan.query = domainDeleteQuery
	case p.take("update"):
		if p.ident() != "domainname" || !p.take("set") {
			return plan, domainStoragePending("original Domain UPDATE")
		}
		for i, name := range []string{"domain", "realpath", "title"} {
			if i > 0 && !p.take(",") || p.ident() != name || !p.take("=") {
				return plan, domainStoragePending("Domain three UPDATE assignments")
			}
			value, err := literal()
			if err != nil {
				return plan, err
			}
			text = append(text, value)
		}
		plan.query = domainUpdateQuery
	case p.take("insert"):
		if !p.take("into") || p.ident() != "domainname" || !p.take("(") {
			return plan, domainStoragePending("original Domain INSERT")
		}
		for i, name := range []string{"domain", "realpath", "title", "siteimg", "siteid"} {
			if i > 0 && !p.take(",") || p.ident() != name {
				return plan, domainStoragePending("Domain five INSERT columns")
			}
		}
		if !p.take(")") || !p.take("values") || !p.take("(") {
			return plan, domainStoragePending("Domain VALUES")
		}
		for i := 0; i < 3; i++ {
			if i > 0 && !p.take(",") {
				return plan, domainStoragePending("Domain INSERT literal order")
			}
			value, err := literal()
			if err != nil {
				return plan, err
			}
			text = append(text, value)
		}
		if !p.take(",") || !p.take("getdate") || !p.take("(") || !p.take(")") || !p.take(",") {
			return plan, domainStoragePending("Domain original GETDATE expression")
		}
		plan.insert = true
	default:
		return plan, domainStoragePending("original MainBll Domain command")
	}
	if !plan.insert {
		if !p.take("where") || p.ident() != "id" || !p.take("<") || !p.take(">") || !domainTakeOne(&p.visitSQLParser) || !p.take("and") || p.ident() != "siteid" || !p.take("=") {
			return plan, domainStoragePending("Domain all-site rows with root exclusion")
		}
	}
	site, err := p.integer()
	if err != nil || plan.insert && !p.take(")") || p.pos != len(tokens) || len(literals) != len(text) {
		return plan, domainStoragePending("Domain SQL site integer/trailing command")
	}
	for i, value := range text {
		limit := 255
		if i == 0 {
			limit = 100
		}
		if len(value) > limit || !replyAddWellFormed(value) {
			return plan, domainStoragePending("Domain original NVARCHAR length/native error domain")
		}
		plan.args = append(plan.args, value.String())
		plan.packetBytes += int64(len(value.String()))*2 + 32
	}
	plan.args = append(plan.args, site)
	return plan, nil
}

// Complete previously protected mapped DDL. Only its allocator and redundant
// declarations for the known original text columns are normalized.
func domainWriteDDLProven(ddl string) bool {
	textColumns := map[string]string{
		"domain": "varchar(100)", "realpath": "varchar(255)", "filter": "varchar(4000)",
		"title": "varchar(255)", "siteimg": "varchar(255)", "sitebanner": "varchar(255)",
		"email": "varchar(255)", "tel": "varchar(50)", "copyright": "varchar(4000)",
		"remark": "varchar(500)", "infolock": "longtext", "infoclose": "longtext", "infodomainname": "longtext",
	}
	lines := strings.Split(ddl, "\n")
	for i, line := range lines {
		if !strings.HasPrefix(line, "  `") {
			continue
		}
		name, declaration, ok := strings.Cut(line[3:], "` ")
		typeName, known := textColumns[name]
		prefix := typeName + " CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"
		if !ok || !known || !strings.HasPrefix(declaration, prefix) {
			continue
		}
		tail := declaration[len(prefix):]
		if tail == "" || tail[0] == ' ' || tail[0] == ',' {
			lines[i] = "  `" + name + "` " + typeName + " COLLATE utf8mb4_bin" + tail
		}
	}
	lines[len(lines)-1] = visitWriteDDLIdentityLine(lines[len(lines)-1])
	return fmt.Sprintf("%X", sha256.Sum256([]byte(strings.Join(lines, "\n")))) == "55E02D64A6338430505DB3E63BDBDAABE46B5A98F7A9527C68969116789143DA"
}

func guardWAPDomainWrite(ctx context.Context, conn *sql.Conn, packetBytes int64) error {
	return guardWAPDomainWriteWithDDL(ctx, conn, packetBytes, domainWriteDDLProven)
}

func guardWAPDomainWriteWithDDL(ctx context.Context, conn *sql.Conn, packetBytes int64, proven func(string) bool) error {
	var mode, zone, client, connection, results, catalog, roles string
	var auto, packet int64
	if err := conn.QueryRowContext(ctx, bbsUpdateSessionSQL).Scan(&mode, &zone, &auto, &client, &connection, &results, &catalog, &roles, &packet); err != nil {
		return err
	}
	strict := false
	for _, flag := range strings.Split(mode, ",") {
		strict = strict || flag == "STRICT_TRANS_TABLES" || flag == "STRICT_ALL_TABLES"
	}
	if !strict || zone != "+08:00" || auto != 1 || client != "utf8mb4" || connection != "utf8mb4" || results != "utf8mb4" || roles != "NONE" || packetBytes >= packet {
		return domainStoragePending("Domain strict/autocommit/UTF8/packet profile")
	}
	if err := guardWAPWriteTableMetadata(ctx, conn, "domainname", proven, catalog); err != nil {
		return fmt.Errorf("%w: %w", ErrWAPDomainStoragePending, err)
	}
	return nil
}

func (c *WAPBLLConnection) executeWAPDomainQuery(ctx context.Context, source legacy.Text) (int32, error) {
	if c == nil || c.CommandDB == nil {
		return 0, domainStoragePending("saved MainBll user_DAL CommandDB")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if len(source) == 0 {
		return 0, &WAPUserVisitEmptyCommand{}
	}
	if len(source) == 1 && source[0] == ' ' {
		return -1, nil
	}
	plan, err := planWAPDomainWrite(source)
	if err != nil {
		return 0, err
	}
	if plan.insert {
		// siteimg is NVARCHAR255. SQL's implicit GETDATE-to-text language/style,
		// clock/default/failed-IDENTITY behavior is not an ISO/app-clock value.
		return 0, domainStoragePending("Domain INSERT implicit GETDATE NVARCHAR/default/identity acceptance")
	}
	if plan.query == domainUpdateQuery && !c.userVisitWriteFoundRows {
		return 0, domainStoragePending("Domain UPDATE matched-row connector profile")
	}
	if err := guardWAPDomainWrite(ctx, conn, plan.packetBytes); err != nil {
		return 0, err
	}
	result, err := conn.ExecContext(ctx, plan.query, plan.args...)
	if err != nil {
		return 0, err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("%w: post-command RowsAffected: %w", ErrWAPDomainStoragePending, err)
	}
	if count < math.MinInt32 || count > math.MaxInt32 {
		return 0, domainStoragePending("Domain ExecuteQuery Int32 result after command")
	}
	return int32(count), nil
}

func (b *WAPUserBLL) UpdateSQLDomain(ctx context.Context, source legacy.Text) (int64, error) {
	if b == nil {
		return 0, legacy.ErrCLRNullString
	}
	return auth.UpdateSQLWAPUserBLL(&auth.WAPUserVisitBLLReference{DAL: b.dal}, source, auth.WAPUserVisitBLLSteps{UpdateSQL: func(saved any, source legacy.Text) (int64, error) {
		dal, ok := saved.(*wapUserDAL)
		if !ok {
			return 0, domainStoragePending("saved MainBll DAL receiver")
		}
		if dal == nil {
			return 0, legacy.ErrCLRNullString
		}
		return auth.UpdateSQLWAPUserDAL(source, auth.WAPUserVisitDALSteps{
			Connection: func() (any, error) { return dal.connection, nil },
			ExecuteQuery: func(owner any, raw legacy.Text) (int32, error) {
				c, ok := owner.(*WAPBLLConnection)
				if !ok {
					return 0, domainStoragePending("saved MainBll command receiver")
				}
				return c.executeWAPDomainQuery(ctx, raw)
			},
		})
	}})
}
