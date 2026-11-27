package repository

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrWAPBBSReplyModelPending = errors.New("original reply GetModel storage is pending")

var replyModelColumns = strings.Split("id,devid,userid,nickname,classid,bookid,content,redate,myGetMoney,book_top,HangBiaoShi,isdown,reply", ",")

const replyModelQuery = "SELECT `id`,`devid`,`userid`,`nickname`,`classid`,`bookid`,`content`,`redate`,`myGetMoney`,`book_top`,`HangBiaoShi`,`isdown`,`reply` FROM `wap_bbsre` WHERE `id`=? LIMIT 1"

func (b *WAPBBSReplyBLL) GetModel(id int64) (*auth.WAPBBSReplyModel, error) {
	if b == nil || b.dal == nil {
		return nil, legacy.ErrCLRNullString
	}
	model := auth.NewWAPBBSReplyModel()
	c := b.dal.connection
	if c == nil || c.CommandDB == nil {
		return nil, ErrWAPBBSReplyModelPending
	}
	conn, err := c.CommandDB.Conn(b.ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(b.ctx, 120*time.Second)
	defer cancel()
	rows, err := conn.QueryContext(ctx, replyModelQuery, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !slices.Equal(names, replyModelColumns) {
		return nil, ErrWAPBBSReplyModelPending
	}
	var data [][]sql.NullString
	for rows.Next() {
		row := make([]sql.NullString, len(names))
		dest := make([]any, len(row))
		for i := range row {
			dest[i] = &row[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		data = append(data, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	var result []*auth.WAPCounterRow
	for _, row := range data {
		cells := &auth.WAPCounterRow{Cells: make(map[string]any, len(names))}
		for i, name := range names {
			cell, err := bbsReplyListCell(name, row[i])
			if err != nil {
				return nil, err
			}
			cells.Cells[name] = cell
		}
		result = append(result, cells)
	}
	return auth.MapWAPBBSReplyModelDataset(auth.NewWAPCounterDataset(result), model, auth.WAPBBSReplyDatasetOptions{Formatting: auth.WAPBBSReplyFormattingZhCN()})
}
