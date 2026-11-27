package repository

import (
	"context"
	"fmt"
	"strconv"

	"kelin-go/internal/auth"
)

func albumUploadStoragePending(stage string) error {
	return fmt.Errorf("%w: %s", auth.ErrWAPAlbumUploadPending, stage)
}

// Both upload editions use one space; S MyAlbum's double-space profile is separate.
func albumUploadSubjectSQL(q auth.WAPMyAlbumQuery) (string, []any, error) {
	if q.PageSize != 100 || q.PageIndex != 1 || q.TotalCount != 100 || q.OrderType != 0 || q.Fields.String() != "*" || q.OrderField.String() != "ordernum" {
		return "", nil, albumUploadStoragePending("subject stored-procedure arguments")
	}
	parts := myAlbumSubjectWhere.FindStringSubmatch(q.Where.String())
	if len(parts) != 3 {
		return "", nil, albumUploadStoragePending("subject SQL predicate")
	}
	args := make([]any, 0, 4)
	for _, text := range parts[1:] {
		n, err := strconv.ParseInt(text, 10, 64)
		if err != nil {
			return "", nil, albumUploadStoragePending("subject SQL literal outside BigInt")
		}
		args = append(args, n)
	}
	query := "SELECT * FROM (SELECT * FROM (SELECT * FROM `wap_albumSubject` WHERE `siteid`=? AND `userid`=?" +
		" ORDER BY `ordernum` ASC,`HangBiaoShi` ASC LIMIT ?) AS album_inner ORDER BY `ordernum` DESC," +
		"`HangBiaoShi` DESC LIMIT ?) AS album_outer ORDER BY `ordernum` ASC,`HangBiaoShi` ASC"
	return query, append(args, int64(100), int64(100)), nil
}

func (b *WAPMyAlbumBLL) UploadSubjects(ctx context.Context, q auth.WAPMyAlbumQuery) ([]*auth.WAPMyAlbumSubject, error) {
	if b == nil || b.reader == nil || !b.subjects || b.reference != q.ReferenceTemplate {
		return nil, albumUploadStoragePending("subject saved BLL owner/profile")
	}
	conn, ctx, cancel, err := b.reader.open(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	query, args, err := albumUploadSubjectSQL(q)
	if err != nil {
		return nil, err
	}
	rows, err := readReferenceUserInfoRows(ctx, conn, query, args...)
	if err != nil {
		return nil, err
	}
	if err := conn.Close(); err != nil {
		return nil, err
	}
	return mapMyAlbumSubjects(rows)
}
