package repository

import (
	"context"
	"math"
	"slices"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const linkImageEditorFilesSQL = "UPDATE `wap_link` SET `book_file`=? WHERE `userid`=? AND `id`=?"

// Link reads/full model updates retain the link BLL's saved pool. The source's
// del SQL uses the separate page MainBll, whose saved pool is retained too.
type WAPLinkImageEditorModelStore struct {
	scope auth.WAPLinkImageEditorScope
	link  *WAPLinkBLL
	main  *WAPUserBLL
}

func NewWAPLinkImageEditorModelStore(scope auth.WAPLinkImageEditorScope, link *WAPLinkBLL, main *WAPUserBLL) (*WAPLinkImageEditorModelStore, error) {
	if err := auth.ValidateWAPLinkImageEditorScope(scope); err != nil {
		return nil, err
	}
	if link == nil || link.connection == nil || link.connection.CommandDB == nil || main == nil || main.dal == nil || main.dal.connection == nil || main.dal.connection.CommandDB == nil {
		return nil, linkStoragePending("image editor saved link/MainBll owners")
	}
	return &WAPLinkImageEditorModelStore{scope: scope, link: link, main: main}, nil
}

func (o *WAPLinkImageEditorModelStore) Load(ctx context.Context) (*auth.WAPLinkModel, error) {
	if o == nil || ctx == nil {
		return nil, auth.ErrWAPLinkImageEditorScope
	}
	m, err := o.link.GetLatestModel(ctx, o.scope.LinkID)
	if err != nil {
		return nil, err
	}
	if err := auth.ValidateWAPLinkImageEditorModel(o.scope, m); err != nil {
		return nil, err
	}
	return m, nil
}

func (o *WAPLinkImageEditorModelStore) WriteFiles(ctx context.Context, scope auth.WAPLinkImageEditorScope, files legacy.Text) error {
	if o == nil || ctx == nil || scope != o.scope || auth.ValidateWAPLinkImageEditorScope(scope) != nil {
		return auth.ErrWAPLinkImageEditorScope
	}
	value := slices.Clone(files)
	if value == nil || !replyAddWellFormed(value) {
		return linkStoragePending("image editor book_file UTF16 text")
	}
	conn, err := o.main.dal.connection.CommandDB.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	plan := userVisitWritePlan{table: "wap_link", query: linkImageEditorFilesSQL, args: []any{value.String(), scope.SiteID, scope.LinkID}}
	if err := guardLinkViewWrite(ctx, conn, plan); err != nil {
		return err
	}
	result, err := conn.ExecContext(ctx, plan.query, plan.args...)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n < 0 || n > math.MaxInt32 {
		return linkStoragePending("image editor ExecuteNonQuery Int32")
	}
	return nil
}

// Keep the exact existing parameterized 19-field UpdateLatest and id-only DAL
// predicate. Class/site are checked against the loaded model at this boundary;
// this is not an atomic row-version/concurrency or transport authorization seal.
func (o *WAPLinkImageEditorModelStore) Update(ctx context.Context, scope auth.WAPLinkImageEditorScope, model *auth.WAPLinkModel) error {
	if o == nil || ctx == nil || scope != o.scope || auth.ValidateWAPLinkImageEditorModel(scope, model) != nil || model.MakerID != scope.ActorID {
		return auth.ErrWAPLinkImageEditorScope
	}
	return o.link.UpdateLatest(ctx, model)
}
