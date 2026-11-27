package repository

import (
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// This is a separate reply-deletion read shape. The old bbs attachment planner
// remains unchanged; siteid and book_id are numeric, book_type is CI_AS text.
func planWAPAttachmentReplyQuery(source legacy.Text) (string, []any, error) {
	fail := func(stage string) (string, []any, error) {
		return "", nil, attachmentStoragePending("reply attachment " + stage)
	}
	tokens, literals, err := chargeBanklogSQLTokens(source)
	if err != nil {
		return fail("tokens")
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}
	if !p.take("select") {
		return fail("SELECT")
	}
	var projection []string
	for i, column := range strings.Split(wapAttachmentColumns, ",") {
		if i != 0 && !p.take(",") || p.ident() != strings.ToLower(column) {
			return fail("15 columns")
		}
		projection = append(projection, "`"+column+"` AS `"+column+"`")
	}
	if !p.take("from") || p.ident() != "wap2_attachment" || !p.take("where") || p.ident() != "siteid" || !p.take("=") {
		return fail("site predicate")
	}
	site, err := chargeMoneyInteger(&p)
	if err != nil || !p.take("and") || p.ident() != "book_type" || !p.take("=") {
		return fail("type predicate")
	}
	typ, err := p.literalWithByteLimit(8000)
	if err != nil {
		return fail("type literal")
	}
	key, err := wapVuserComparisonKey(typ)
	if err != nil || key != "bbsre" {
		return fail("bbsre type")
	}
	if !p.take("and") || p.ident() != "book_id" || !p.take("=") {
		return fail("reply predicate")
	}
	id, err := chargeMoneyInteger(&p)
	if err != nil || !p.take("order") || !p.take("by") || p.ident() != "id" || !p.take("asc") || p.pos != len(tokens) {
		return fail("ID ASC / complete command")
	}
	return "SELECT " + strings.Join(projection, ",") + " FROM `wap2_attachment` WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `book_id`=CAST(? AS DECIMAL(38,0)) ORDER BY `ID` ASC", []any{site, id}, nil
}

func (b *WAPAttachmentBLL) GetReplyListVo(where legacy.Text) (*auth.WAPAttachmentList, error) {
	if b == nil {
		return nil, legacy.ErrCLRNullString
	}
	return auth.WAPAttachmentGetListVo(where, auth.WAPAttachmentListSteps{
		Formatting: auth.WAPAttachmentFormattingZhCN(),
		Connection: func() (any, error) { return b.connection, nil },
		ExecuteDataset: func(saved any, command int32, source legacy.Text) (*auth.WAPCounterDataset, error) {
			c, ok := saved.(*WAPBLLConnection)
			if !ok {
				return nil, attachmentStoragePending("reply saved provider")
			}
			return c.queryWAPAttachmentList(b.ctx, command, source, planWAPAttachmentReplyQuery, "bbsre")
		},
	})
}
