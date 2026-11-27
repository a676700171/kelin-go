package repository

import (
	"context"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const referenceGuestbookModelSQL = "SELECT `id`,`siteid`,`userid`,`fromuserid`,`fromnickname`,`content`,`addtime`,`ischeck` FROM `wap2_userguessbook` WHERE `id`=? LIMIT 1"
const referenceGuestbookUpdateSQL = "UPDATE `wap2_userguessbook` SET `siteid`=?,`userid`=?,`fromuserid`=?,`fromnickname`=?,`content`=?,`addtime`=?,`ischeck`=? WHERE `id`=?"
const referenceGuestbookDeleteSQL = "DELETE FROM `wap2_userguessbook` WHERE `siteid`=? AND `id`=? AND `userid`=?"

func (b *WAPReferenceGuestbookBLL) GetModel(ctx context.Context, id int64) (*auth.WAPReferenceGuestbookItem, error) {
	if b == nil || b.connection == nil {
		return nil, guestbookStoragePending("GetModel saved BLL")
	}
	rows, err := b.connection.referenceUserInfoQuery(ctx, referenceGuestbookModelSQL, id)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return mapReferenceGuestbookModel(rows[0])
}

// The DAL GetModel uses Parse for nonempty values, not the main page TryParse.
func mapReferenceGuestbookModel(row referenceUserInfoRow) (*auth.WAPReferenceGuestbookItem, error) {
	item := &auth.WAPReferenceGuestbookItem{}
	for _, field := range []struct {
		name   string
		number *int64
		text   *legacy.Text
	}{
		{"id", &item.ID, nil}, {"siteid", &item.SiteID, nil}, {"userid", &item.UserID, nil}, {"fromuserid", &item.FromUserID, nil},
		{"fromnickname", nil, &item.FromNickname}, {"content", nil, &item.Content}, {"addtime", nil, nil}, {"ischeck", &item.IsCheck, nil},
	} {
		value, err := row.text(field.name)
		if err != nil {
			return nil, err
		}
		switch {
		case field.text != nil:
			*field.text = value
		case len(value) == 0:
			// A freshly allocated source model keeps zero/DateTime.MinValue.
		case field.number != nil:
			*field.number, err = legacy.ParseCLRInt64ZhCN(value)
		default:
			item.AddTime, err = referenceUserInfoDate(value)
		}
		if err != nil {
			return nil, err
		}
	}
	return item, nil
}

func (b *WAPReferenceGuestbookBLL) Update(ctx context.Context, item *auth.WAPReferenceGuestbookItem) error {
	if b == nil || b.connection == nil {
		return guestbookStoragePending("Update saved BLL")
	}
	args, err := referenceGuestbookParameters(item)
	if err != nil {
		return err
	}
	args = append(args, item.ID)
	// Keep all seven original model fields and the id-only DAL predicate.
	// The ninth physical column is intentionally neither projected nor updated.
	return b.connection.referenceUserInfoExecute(ctx, referenceGuestbookUpdateSQL, args...)
}

func (c *WAPBLLConnection) DeleteReferenceGuestbook(ctx context.Context, site, id, user int64) error {
	// This page's direct statement is narrower than the DAL Delete(id).
	return c.referenceUserInfoExecute(ctx, referenceGuestbookDeleteSQL, site, id, user)
}
