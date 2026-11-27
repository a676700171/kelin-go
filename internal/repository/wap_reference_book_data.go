package repository

import (
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const wapReferenceBookColumns = wapBBSViewModelColumns + ",myGetMoney,book_img,MarkSixBetID,MarkSixWin"

func referenceBookTitle(value legacy.Text) legacy.Text {
	old, replacement := legacy.TextFromString("[img]face/"), legacy.TextFromString("[img]/bbs/face/")
	result := legacy.Text{}
	for i := 0; i < len(value); {
		if i+len(old) <= len(value) && slices.Equal(value[i:i+len(old)], old) {
			result = append(result, replacement...)
			i += len(old)
		} else {
			result = append(result, value[i])
			i++
		}
	}
	return result
}

func wapReferenceReplyColumns() []string {
	return append(slices.Clone(wapBBSReplyColumns), "sex", "city", "money", "expr", "headimg", "idname", "isonline")
}

// Opt-in profile queries keep the retained DAL's connection and use one data
// query. Old GetModel/GetListVo continue using their original projections.
func (b *WAPBBSListBLL) GetReferenceModel(id int64) (*auth.WAPReferenceBookModel, error) {
	connection, err := b.connection()
	if err != nil {
		return nil, err
	}
	reference := &auth.WAPReferenceBookModel{}
	model, err := runWAPBBSViewModel(func() (*auth.WAPCounterDataset, error) {
		return connection.queryWAPBBSViewModelColumns(b.ctx, id, wapReferenceBookColumns)
	}, WAPBBSViewModelOptions{reference: reference, Formatting: auth.WAPBBSListFormattingZhCN()})
	if err != nil || model == nil {
		return nil, err
	}
	return reference, nil
}

func (b *WAPBBSReplyBLL) GetReferenceListVo(size, index int64, where, fields, order legacy.Text, total int64, direction int32) (*auth.WAPBBSReplyList, error) {
	if b == nil || b.dal == nil {
		return nil, legacy.ErrCLRNullString
	}
	return auth.WAPReferenceBBSReplyGetListVo(size, index, where, fields, order, total, direction, auth.WAPBBSReplyListSteps{
		Formatting: auth.WAPBBSListFormattingZhCN(),
		Connection: func() (any, error) { return b.dal.connection, nil },
		ExecuteDataset: func(saved any, command int32, source legacy.Text, parameters []*auth.WAPBBSReplyParameter) (*auth.WAPCounterDataset, error) {
			connection, ok := saved.(*WAPBLLConnection)
			if !ok {
				return nil, bbsReplyStoragePending("saved reference reply provider")
			}
			return connection.queryWAPBBSReplyListProfile(b.ctx, command, source, parameters, true)
		},
	})
}
