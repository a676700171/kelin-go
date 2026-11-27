package repository

import (
	"context"
	"fmt"
	"regexp"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPWMLContentBLL struct{ reader *WAPReferenceUserInfoBLL }

func wmlContentStoragePending(stage string) error {
	return fmt.Errorf("%w: %s", auth.ErrWAPWMLContentPending, stage)
}

func (r *WAPBLLRuntime) NewWMLContentBLL(instance legacy.Text) (*WAPWMLContentBLL, error) {
	if r == nil || r.Resolve == nil {
		return nil, wmlContentStoragePending("saved provider")
	}
	c, err := r.Resolve(instance)
	if err != nil {
		return nil, err
	}
	return &WAPWMLContentBLL{reader: &WAPReferenceUserInfoBLL{connection: c}}, nil
}

var wmlContentListWhere = regexp.MustCompile(`^ ischeck=0 and \(userid=1000 or userid=(-?[0-9]+)\)$`)

func (b *WAPWMLContentBLL) List(ctx context.Context, where legacy.Text) (*auth.WAPWMLContentList, error) {
	if b == nil || b.reader == nil {
		return nil, wmlContentStoragePending("list owner")
	}
	conn, ctx, cancel, err := b.reader.open(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	parts := wmlContentListWhere.FindStringSubmatch(where.String())
	if len(parts) != 2 {
		return nil, wmlContentStoragePending("original list condition")
	}
	site, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(parts[1]))
	if err != nil {
		return nil, err
	}
	rows, err := readReferenceUserInfoRows(ctx, conn, "SELECT `id`,`userid`,`book_classid`,`book_content`,`book_content2` FROM `wap_wml` WHERE `ischeck`=0 AND (`userid`=1000 OR `userid`=?)", site)
	if err != nil {
		return nil, err
	}
	if err := conn.Close(); err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	result := &auth.WAPWMLContentList{}
	for _, row := range rows {
		model := &auth.WAPWMLContentModel{}
		if model.ID, err = myAlbumRowInt(row, "id", false); err != nil {
			return nil, err
		}
		if model.UserID, err = myAlbumRowInt(row, "userid", false); err != nil {
			return nil, err
		}
		if model.ClassID, err = myAlbumRowInt(row, "book_classid", true); err != nil {
			return nil, err
		}
		value, err := row.text("book_content")
		if err != nil {
			return nil, err
		}
		model.Content = value.Replace("getwml=", "*******")
		value, err = row.text("book_content2")
		if err != nil {
			return nil, err
		}
		model.Content2 = value.Replace("getwml=", "*******")
		result.Values = append(result.Values, model)
	}
	return result, nil
}
