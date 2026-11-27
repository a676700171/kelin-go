package repository

import (
	"context"
	"database/sql"
	"kelin-go/internal/legacy"
)

// The restored online user has 70 columns. Reuse its existing full fingerprint,
// not a shortened headimg-only schema check or a change to older guard defaults.
func albumHeadDDLProven(ddl string) bool {
	return userVisitWriteDDLProven(ddl) || registrationInsertDDLProven("user", ddl)
}

func guardAlbumHead(ctx context.Context, conn *sql.Conn, packetBytes int64) error {
	return guardWAPUserPersonalWithDDL(ctx, conn, packetBytes, albumHeadDDLProven)
}

func planAlbumHead(source legacy.Text) (wapUserPersonalPlan, error) {
	tokens, literals, err := userVisitWriteTokens(source)
	if err != nil {
		return wapUserPersonalPlan{}, albumBookPending("raw avatar tokens")
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}
	if !p.take("update") || p.ident() != "user" || !p.take("set") || p.ident() != "headimg" || !p.take("=") || p.pos >= len(tokens) || tokens[p.pos].kind != "string" || len(literals) != 1 {
		return wapUserPersonalPlan{}, albumBookPending("raw avatar UPDATE")
	}
	p.pos++
	if !p.take("where") || p.ident() != "userid" || !p.take("=") {
		return wapUserPersonalPlan{}, albumBookPending("avatar userid predicate")
	}
	user, err := p.number()
	if err != nil || p.pos != len(tokens) {
		return wapUserPersonalPlan{}, albumBookPending("avatar complete numeric predicate")
	}
	image, err := legacy.SQLVarCharCP936(literals[0])
	if err != nil {
		return wapUserPersonalPlan{}, err
	}
	if len(image) > 100 {
		return wapUserPersonalPlan{}, albumBookPending("avatar original column overflow")
	}
	return wapUserPersonalPlan{query: "UPDATE `user` SET `headimg`=? WHERE `userid`=" + user, args: []any{image.String()}, packetBytes: 4096 + int64(len(image.String()))*2}, nil
}

// First package calls the already-saved MainBll. Unlike the personal-settings
// UPDATE, its original predicate has no siteid.
func (b *WAPUserBLL) UpdateSQLAlbumHead(ctx context.Context, source legacy.Text) error {
	return b.executePersonalWithGuard(ctx, true, func() (wapUserPersonalPlan, error) { return planAlbumHead(source) }, guardAlbumHead)
}

// The page resolves WapTool's connection after constructing both parameters.
// Parameter attachment/truncation happens after Open, not before it.
func (c *WAPBLLConnection) SetAlbumHead(ctx context.Context, image legacy.Text, user int64) error {
	conn, ctx, cancel, err := (&WAPReferenceUserInfoBLL{connection: c}).open(ctx)
	defer cancel()
	if err != nil {
		return err
	}
	defer conn.Close()
	if len(image) > 500 {
		image = image[:500]
	}
	if !replyAddWellFormed(image) {
		return albumBookPending("avatar parameter surrogate domain")
	}
	if len(image) > 100 {
		return albumBookPending("avatar original column overflow")
	}
	if err := guardAlbumHead(ctx, conn, 4096+int64(len(image.String()))*2); err != nil {
		return err
	}
	var value any
	if image != nil {
		value = image.String()
	}
	_, err = conn.ExecContext(ctx, "UPDATE `user` SET `headimg`=? WHERE `userid`=?", value, user)
	return err
}
