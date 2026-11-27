package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const referenceAjaxClassByID = "SELECT " + classInfoColumns + " FROM ClassSystypeView AS a WHERE a.userid=? AND a.classid=? LIMIT 1"

// The reference class DAL has the same 29 assignments as the retained mapper,
// except its classname bracket replacement. Keep the saved command owner.
func (b *WAPClassBLL) GetReferenceModel(site, class int64) (*auth.WAPClassModel, error) {
	if b == nil {
		return nil, legacy.ErrCLRNullString
	}
	if b.connection == nil || b.connection.CommandDB == nil {
		return nil, ErrWAPClassPathPending
	}
	conn, err := b.connection.CommandDB.Conn(b.ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(b.ctx, 120*time.Second)
	defer cancel()
	var cells [29]sql.NullString
	dest := make([]any, len(cells))
	for i := range cells {
		dest[i] = &cells[i]
	}
	err = conn.QueryRowContext(ctx, referenceAjaxClassByID, site, class).Scan(dest...)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	model, err := decodeClassInfo(cells)
	if err != nil {
		return nil, err
	}
	model.Name = strings.NewReplacer("[", "\uff3b", "]", "\uff3d").Replace(model.Name)
	return auth.WAPClassModelFromInfo(model), nil
}

func (r *WAPBLLRuntime) BindReferenceAjax(ctx context.Context, p auth.WAPReferenceAjaxSteps) auth.WAPReferenceAjaxSteps {
	if p.NewBBS == nil {
		p.NewBBS = func(instance legacy.Text) (any, error) { return r.NewBBSListBLL(ctx, instance) }
	}
	if p.BookModel == nil {
		p.BookModel = func(owner any, id int64) (*auth.WAPBBSModel, error) {
			b, ok := owner.(*WAPBBSListBLL)
			if !ok {
				return nil, auth.ErrWAPReferenceAjaxPending
			}
			book, err := b.GetReferenceModel(id)
			if book == nil || err != nil {
				return nil, err
			}
			return book.Model, nil
		}
	}
	if p.UpdateXiNuHan == nil {
		p.UpdateXiNuHan = func(owner any, site, id, kind legacy.Text) error {
			b, ok := owner.(*WAPBBSListBLL)
			if !ok {
				return auth.ErrWAPReferenceAjaxPending
			}
			return b.UpdateReferenceReaction(site, id, kind)
		}
	}
	if p.NewClass == nil {
		p.NewClass = func(instance legacy.Text) (any, error) { return r.NewClassBLL(ctx, instance) }
	}
	if p.ClassModel == nil {
		p.ClassModel = func(owner any, site, class int64) (*auth.WAPClassModel, error) {
			b, ok := owner.(*WAPClassBLL)
			if !ok {
				return nil, auth.ErrWAPReferenceAjaxPending
			}
			return b.GetReferenceModel(site, class)
		}
	}
	return p
}

// Only the reference reaction endpoint admits these two signed BIGINT
// increments on the witnessed restored schema. Old counter gates stay intact.
func (b *WAPBBSListBLL) UpdateReferenceReaction(site, id, kind legacy.Text) error {
	connection, err := b.connection()
	if err != nil {
		return err
	}
	return runWAPBBSXiNuHan(site, id, kind, nil, func(command wapBBSXiNuHanCommand) (int64, error) {
		if command.Operator != "+" || (command.Column != "suport" && command.Column != "oppose") {
			return 0, auth.ErrWAPReferenceAjaxPending
		}
		return connection.executeWAPBBSXiNuHanWithDDL(b.ctx, command, func(ddl string) bool { return wapBBSXiNuHanDDLProven(ddl) || onlineBBSViewDDLProven(ddl) })
	})
}
