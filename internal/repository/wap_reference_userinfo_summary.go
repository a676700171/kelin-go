package repository

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPReferenceUserInfoBLL struct {
	connection *WAPBLLConnection
	kind       string
}

func userInfoStoragePending(stage string) error {
	return fmt.Errorf("%w: %s", auth.ErrWAPReferenceUserInfoPending, stage)
}

func (r *WAPBLLRuntime) NewReferenceUserInfoBLL(kind string, instance legacy.Text) (*WAPReferenceUserInfoBLL, error) {
	if !slices.Contains([]string{"wap_log", "wap_rizhi", "wap_album", "wap2_userGuessBook", "wap_friends"}, kind) {
		return nil, userInfoStoragePending("unknown summary BLL")
	}
	if r == nil || r.Resolve == nil {
		return nil, userInfoStoragePending("summary provider")
	}
	c, err := r.Resolve(instance)
	if err != nil {
		return nil, err
	}
	return &WAPReferenceUserInfoBLL{connection: c, kind: kind}, nil
}

func (b *WAPReferenceUserInfoBLL) open(ctx context.Context) (*sql.Conn, context.Context, context.CancelFunc, error) {
	if b == nil || b.connection == nil || b.connection.CommandDB == nil {
		return nil, ctx, func() {}, userInfoStoragePending("saved summary command pool")
	}
	conn, err := b.connection.CommandDB.Conn(ctx)
	if err != nil {
		return nil, ctx, func() {}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	return conn, ctx, cancel, nil
}

type referenceUserInfoPredicate struct {
	pattern *regexp.Regexp
	table   string
	view    string
	where   string
}

var referenceUserInfoPredicates = map[string]referenceUserInfoPredicate{
	"wap_log":            {regexp.MustCompile(`^  siteid=(-?[0-9]+) and oper_userid=(-?[0-9]+) and oper_type=1$`), "wap_log", "wap_log", "`siteid`=? AND `oper_userid`=? AND `oper_type`=1"},
	"wap_rizhi":          {regexp.MustCompile(`^ischeck=0 and ishidden=0 and book_type=0 and userid=(-?[0-9]+) and makerid=(-?[0-9]+)$`), "wap_rizhi", "wap_rizhi_view", "`ischeck`=0 AND `ishidden`=0 AND `book_type`=0 AND `userid`=? AND `makerid`=?"},
	"wap_album":          {regexp.MustCompile(`^ ischeck=0 and ishidden=0  and userid=(-?[0-9]+) and makerid=(-?[0-9]+)$`), "wap_album", "wap_album_view", "`ischeck`=0 AND `ishidden`=0 AND `userid`=? AND `makerid`=?"},
	"wap2_userGuessBook": {regexp.MustCompile(`^ ischeck=0 and siteid=(-?[0-9]+) and userid=(-?[0-9]+)$`), "wap2_userguessbook", "wap2_userguessbook", "`ischeck`=0 AND `siteid`=? AND `userid`=?"},
	"wap_friends":        {regexp.MustCompile(`^siteid=(-?[0-9]+) and friendtype=0 and frienduserid=(-?[0-9]+)$`), "wap_friends", "wap_friends", "`siteid`=? AND `friendtype`=0 AND `frienduserid`=?"},
}

func referenceUserInfoWhere(kind string, raw legacy.Text) (referenceUserInfoPredicate, []any, error) {
	p, ok := referenceUserInfoPredicates[kind]
	if !ok {
		return p, nil, userInfoStoragePending("unknown summary predicate")
	}
	parts := p.pattern.FindStringSubmatch(raw.String())
	if len(parts) != 3 {
		return p, nil, userInfoStoragePending("non-source summary predicate")
	}
	args := make([]any, 2)
	for i, value := range parts[1:] {
		n, err := strconv.ParseInt(value, 10, 64)
		if err != nil || strconv.FormatInt(n, 10) != value {
			return p, nil, userInfoStoragePending("noncanonical summary Int64")
		}
		args[i] = n
	}
	return p, args, nil
}

func (b *WAPReferenceUserInfoBLL) Count(ctx context.Context, where legacy.Text) (int64, error) {
	conn, ctx, cancel, err := b.open(ctx)
	defer cancel()
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	p, args, err := referenceUserInfoWhere(b.kind, where)
	if err != nil {
		return 0, err
	}
	var count int64
	err = conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM `"+p.table+"` WHERE "+p.where, args...).Scan(&count)
	if err != nil {
		return 0, err
	}
	if count < 0 || count > 2147483647 {
		return 0, userInfoStoragePending("source SQL COUNT overflow domain")
	}
	return count, nil
}

func (b *WAPReferenceUserInfoBLL) List(ctx context.Context, q auth.WAPReferenceUserInfoListQuery) ([]auth.WAPReferenceUserInfoItem, error) {
	conn, ctx, cancel, err := b.open(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	p, args, err := referenceUserInfoWhere(b.kind, q.Where)
	if err != nil {
		return nil, err
	}
	wantSize := int64(3)
	if b.kind == "wap_album" {
		wantSize = 4
	}
	if b.kind == "wap_friends" || q.Page != 1 || q.Direction != 1 || q.Fields.String() != "*" || q.Order.String() != "id" || q.Size != wantSize {
		return nil, userInfoStoragePending("non-UserInfo stored-procedure arguments")
	}
	if q.Total < -2147483648 || q.Total > 2147483647 {
		return nil, legacy.ErrCLROverflow
	}
	returned := min(q.Size, q.Total)
	if returned < 0 {
		return nil, userInfoStoragePending("negative stored-procedure TOP")
	}
	// Preserve all three original TOP/order levels. A stale count below the
	// page size selects the reverse-order tail of the inner candidates.
	query := "SELECT * FROM (SELECT * FROM (SELECT * FROM `" + p.view + "` WHERE " + p.where + " ORDER BY `id` DESC,`HangBiaoShi` ASC LIMIT ?) AS ui_inner ORDER BY `id` ASC,`HangBiaoShi` DESC LIMIT ?) AS ui_outer ORDER BY `id` DESC,`HangBiaoShi` ASC"
	args = append(args, q.Size, returned)
	data, err := readReferenceUserInfoRows(ctx, conn, query, args...)
	if err != nil {
		return nil, err
	}
	if err := conn.Close(); err != nil {
		return nil, err
	}
	var result []auth.WAPReferenceUserInfoItem
	for _, row := range data {
		item, err := mapReferenceUserInfoItem(b.kind, row)
		if err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, nil
}

type referenceUserInfoRow map[string]sql.NullString

func readReferenceUserInfoRows(ctx context.Context, conn *sql.Conn, query string, args ...any) ([]referenceUserInfoRow, error) {
	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	var result []referenceUserInfoRow
	for rows.Next() {
		cells := make([]sql.NullString, len(names))
		dest := make([]any, len(cells))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		row := make(referenceUserInfoRow, len(names))
		for i, name := range names {
			name = strings.ToLower(name)
			if _, exists := row[name]; exists {
				return nil, userInfoStoragePending("ambiguous result column " + name)
			}
			row[name] = cells[i]
		}
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return result, nil
}

func (r referenceUserInfoRow) text(name string) (legacy.Text, error) {
	cell, ok := r[strings.ToLower(name)]
	if !ok {
		return nil, &auth.WAPCounterDataColumnError{Name: legacy.TextFromString(name)}
	}
	if !utf8.ValidString(cell.String) {
		return nil, userInfoStoragePending("UTF-16 result cell " + name)
	}
	return legacy.TextFromString(cell.String), nil
}

func referenceUserInfoDate(value legacy.Text) (legacy.CLRDateTimeValue, error) {
	cell, err := bbsListDateCell(value.String(), false)
	if err != nil {
		return legacy.CLRDateTimeValue{}, err
	}
	format := auth.WAPBBSListFormattingZhCN()
	text, err := auth.WAPCounterDatasetSteps(format).ToString(cell)
	if err != nil {
		return legacy.CLRDateTimeValue{}, err
	}
	return format.ParseDate(text)
}

// Read every original DAL-mapped field in source order, including fields the
// page does not print. Invalid unused cells must still fail the original load.
func mapReferenceUserInfoItem(kind string, row referenceUserInfoRow) (auth.WAPReferenceUserInfoItem, error) {
	var out auth.WAPReferenceUserInfoItem
	var fields []string
	switch kind {
	case "wap_log":
		fields = []string{"n:id", "n:siteid", "n:oper_userid", "s:oper_nickname", "o:oper_type", "s:log_info", "s:oper_ip", "d:oper_time"}
	case "wap_rizhi":
		fields = []string{"n:userid", "n:book_classid", "s:classname", "n:id", "s:book_title", "s:book_content", "s:book_img", "s:book_file", "n:book_click", "n:ischeck", "n:book_re", "n:book_type", "o:ishidden", "d:book_date", "o:makerid", "o:book_good", "s:sex", "s:city", "o:money", "o:expr", "s:headimg", "s:idname", "s:isonline", "s:nickname"}
	case "wap_album":
		fields = []string{"n:userid", "n:book_classid", "s:classname", "n:id", "s:book_title", "s:book_author", "s:book_img", "s:book_file", "n:ischeck", "o:ishidden", "n:book_click", "d:book_date", "o:smalltype"}
	case "wap2_userGuessBook":
		fields = []string{"n:id", "n:siteid", "n:userid", "n:fromuserid", "s:fromnickname", "s:content", "d:addtime", "n:ischeck"}
	default:
		return out, userInfoStoragePending("unknown summary model")
	}
	for _, field := range fields {
		name := field[2:]
		value, err := row.text(name)
		if err != nil {
			return out, err
		}
		switch field[0] {
		case 'n', 'o':
			if field[0] == 'o' && len(value) == 0 {
				continue
			}
			n, err := legacy.ParseCLRInt64ZhCN(value)
			if err != nil {
				return out, &UserInfoColumnError{Column: name, Cause: err}
			}
			switch name {
			case "id":
				out.ID = n
			case "book_classid":
				out.ClassID = n
			}
		case 'd':
			date, err := referenceUserInfoDate(value)
			if err != nil {
				return out, &UserInfoColumnError{Column: name, Cause: err}
			}
			if name == "oper_time" {
				out.OperTime = date
			}
		case 's':
			switch name {
			case "book_title":
				out.Title = value
			case "book_img":
				out.Image = value
			case "content":
				out.Content = value
			case "log_info":
				out.LogInfo = value
			}
		}
	}
	return out, nil
}
