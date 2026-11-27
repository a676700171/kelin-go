package repository

import (
	"context"
	"database/sql"
	"maps"
	"strconv"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type NativeMemberUARepository struct {
	Store NativeMemberUserInfoRepository
}

func NewNativeMemberUARepository(pool NativeAdminDirectPool) (NativeMemberUARepository, error) {
	store, err := NewNativeMemberUserInfoRepository(pool)
	return NativeMemberUARepository{Store: store}, err
}

const nativeMemberUAModelSQL = "SELECT `id`,`nameCN`,`nameEN`,`Mode`,`Series`,`OSystem`,`widthpx`,`heightpx`,`version`,`ischeck`,`ismodify`,`userid`,`siteid`,`rand`,`addtime`,`ShowIndex`,`Remark` FROM `wap2_mobile_ua` WHERE `id`=? LIMIT 1"
const nativeMemberUAInsertSQL = "INSERT INTO `wap2_mobile_ua` (`nameCN`,`nameEN`,`Mode`,`Series`,`OSystem`,`widthpx`,`heightpx`,`version`,`ischeck`,`ismodify`,`userid`,`siteid`,`rand`,`addtime`,`ShowIndex`,`Remark`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)"

func nativeMemberUAModel(row referenceUserInfoRow, detail bool) (out auth.NativeMemberUA, err error) {
	// Latest GetModel skips only its explicitly optional setters. Generic
	// list rows require integer values, with ShowIndex the sole optional int.
	for _, field := range []struct {
		name     string
		dest     any
		optional bool
	}{
		{"id", &out.ID, detail}, {"namecn", &out.NameCN, false}, {"nameen", &out.NameEN, false}, {"mode", &out.Mode, false}, {"series", &out.Series, false}, {"osystem", &out.OSystem, false},
		{"widthpx", &out.WidthPX, detail}, {"heightpx", &out.HeightPX, detail}, {"version", &out.Version, detail}, {"ischeck", &out.IsCheck, detail}, {"ismodify", &out.IsModify, detail},
		{"userid", &out.UserID, detail}, {"siteid", &out.SiteID, detail}, {"rand", &out.Rand, detail}, {"addtime", &out.AddTime, false}, {"showindex", &out.ShowIndex, true}, {"remark", &out.Remark, false},
	} {
		value, e := row.text(field.name)
		if e != nil {
			return out, e
		}
		if field.optional && len(value) == 0 {
			continue
		}
		switch dest := field.dest.(type) {
		case *int64:
			*dest, e = legacy.ParseCLRInt64ZhCN(value)
		case *legacy.Text:
			*dest = value
		case *time.Time:
			*dest, e = nativeMemberDataRowDate(value.String())
		}
		if e != nil {
			return out, e
		}
	}
	return out, nil
}
func (r NativeMemberUARepository) ReadModel(ctx context.Context, id int64) (out *auth.NativeMemberUA, err error) {
	err = r.Store.with(ctx, false, []string{"wap2_mobile_ua"}, func(ctx context.Context, conn *sql.Conn) error {
		rows, e := readReferenceUserInfoRows(ctx, conn, nativeMemberUAModelSQL, id)
		if e != nil || len(rows) == 0 {
			return e
		}
		value, e := nativeMemberUAModel(rows[0], true)
		if e != nil {
			return e
		}
		out = &value
		return nil
	})
	return out, err
}

type NativeMemberUAFilter struct{ Key, NameCN, NameEN, Width, Height, OSystem legacy.Text }

func nativeMemberUAWhere(filter NativeMemberUAFilter) (string, []any, error) {
	where := "`ischeck`=0"
	var args []any
	for _, value := range []legacy.Text{filter.Key, filter.NameCN, filter.NameEN, filter.Width, filter.Height, filter.OSystem} {
		if value == nil {
			return "", nil, ErrNativeMemberUserInfo
		}
	}
	if len(filter.Key.Trim()) > 0 {
		where += " AND `Mode` LIKE ?"
		args = append(args, "%"+filter.Key.String()+"%")
	}
	if len(filter.NameCN.Trim()) > 0 {
		where += " AND `nameCN`=? AND `nameEN`=?"
		args = append(args, filter.NameCN.String(), filter.NameEN.String())
	}
	if len(filter.Width.Trim()) > 0 {
		width, e := nativeMemberUASQLIntegerLiteral(filter.Width, "towidthpx")
		if e != nil {
			return "", nil, e
		}
		height, e := nativeMemberUASQLIntegerLiteral(filter.Height, "toheightpx")
		if e != nil {
			return "", nil, e
		}
		// The latest source repeats this complete predicate twice.
		where += " AND `widthpx`=? AND `heightpx`=? AND `widthpx`=? AND `heightpx`=?"
		args = append(args, width, height, width, height)
	}
	if len(filter.OSystem.Trim()) > 0 {
		where += " AND `OSystem`=?"
		args = append(args, filter.OSystem.String())
	}
	return where, args, nil
}
func (r NativeMemberUARepository) Count(ctx context.Context, filter NativeMemberUAFilter) (count int64, err error) {
	where, args, err := nativeMemberUAWhere(filter)
	if err != nil {
		return 0, err
	}
	err = r.Store.with(ctx, false, []string{"wap2_mobile_ua"}, func(ctx context.Context, conn *sql.Conn) error {
		var e error
		count, e = nativeUserInfoCount(ctx, conn, "SELECT COUNT(*) FROM `wap2_mobile_ua` WHERE "+where, args...)
		return e
	})
	return count, err
}
func nativeMemberUAListSQL(where string, size, page, total, direction int64) (string, []any, error) {
	if size <= 0 || size > 2147483647 || page < 0 || page > 2147483647 || total < 0 || total > 2147483647 || direction != 0 && direction != 1 {
		return "", nil, ErrNativeMemberUserInfo
	}
	// Captured UP_GetRecordByPageOrder keeps HangBiaoShi ASC in the
	// forward order, regardless of primary direction. total=0 reaches
	// CheckCurrpage page=0 and executes TOP 0, not a pre-query rejection.
	first, second := "`id` ASC,`hangbiaoshi` ASC", "`id` DESC,`hangbiaoshi` DESC"
	if direction == 1 {
		first, second = "`id` DESC,`hangbiaoshi` ASC", "`id` ASC,`hangbiaoshi` DESC"
	}
	inner, outer, err := bbsListPageWindow(int32(total), int32(size), int32(page))
	if err != nil {
		return "", nil, err
	}
	query := "SELECT * FROM (SELECT * FROM (SELECT * FROM `wap2_mobile_ua` WHERE " + where + " ORDER BY " + first + " LIMIT ?) AS ua_inner ORDER BY " + second + " LIMIT ?) AS ua_outer ORDER BY " + first
	return query, []any{int64(inner), int64(outer)}, nil
}
func (r NativeMemberUARepository) List(ctx context.Context, filter NativeMemberUAFilter, size, page, total int64) ([]auth.NativeMemberUA, error) {
	where, args, err := nativeMemberUAWhere(filter)
	if err != nil {
		return nil, err
	}
	return r.list(ctx, where, args, size, page, total, 0)
}
func (r NativeMemberUARepository) list(ctx context.Context, where string, args []any, size, page, total, direction int64) (out []auth.NativeMemberUA, err error) {
	query, paging, err := nativeMemberUAListSQL(where, size, page, total, direction)
	if err != nil {
		return nil, err
	}
	args = append(args, paging...)
	err = r.Store.with(ctx, false, []string{"wap2_mobile_ua"}, func(ctx context.Context, conn *sql.Conn) error {
		rows, e := readReferenceUserInfoRows(ctx, conn, query, args...)
		if e != nil {
			return e
		}
		for _, row := range rows {
			value, e := nativeMemberUAModel(row, false)
			if e != nil {
				return e
			}
			out = append(out, value)
		}
		return nil
	})
	if err != nil {
		out = nil
	}
	return out, err
}
func (r NativeMemberUARepository) Grouped(ctx context.Context, kind legacy.Text) (out []auth.NativeMemberUA, err error) {
	query := "SELECT `nameCN`,`nameEN`,COUNT(`id`) AS `id` FROM `wap2_mobile_ua` WHERE `ischeck`=0 GROUP BY `nameCN`,`nameEN`"
	switch kind.String() {
	case "3":
		query = "SELECT `OSystem` AS `nameCN`,`OSystem` AS `nameEN`,COUNT(`id`) AS `id` FROM `wap2_mobile_ua` WHERE `ischeck`=0 GROUP BY `OSystem`"
	case "2":
		query = "SELECT * FROM (SELECT `widthpx` AS `nameCN`,`heightpx` AS `nameEN`,COUNT(`id`) AS `id`,(`widthpx`-`heightpx`) AS `p` FROM `wap2_mobile_ua` WHERE `ischeck`=0 GROUP BY `widthpx`,`heightpx`) AS ua_groups ORDER BY `p` ASC"
	case "1":
	default:
		return nil, ErrNativeMemberUserInfo
	}
	err = r.Store.with(ctx, false, []string{"wap2_mobile_ua"}, func(ctx context.Context, conn *sql.Conn) error {
		rows, e := readReferenceUserInfoRows(ctx, conn, query)
		if e != nil {
			return e
		}
		for _, row := range rows {
			var value auth.NativeMemberUA
			value.NameCN, e = row.text("nameCN")
			if e != nil {
				return e
			}
			value.NameEN, e = row.text("nameEN")
			if e != nil {
				return e
			}
			value.ID, e = nativeUserInfoRowInt(row, "id")
			if e != nil {
				return e
			}
			out = append(out, value)
		}
		return nil
	})
	if err != nil {
		out = nil
	}
	return out, err
}
func (r NativeMemberUARepository) FastBrand(ctx context.Context, name legacy.Text) ([]auth.NativeMemberUA, error) {
	if name == nil {
		return nil, ErrNativeMemberUserInfo
	}
	return r.list(ctx, "`nameCN`=? AND `ShowIndex`=1", []any{name.String()}, 100, 1, 100, 1)
}
func (r NativeMemberUARepository) CurrentText(ctx context.Context, id, lang, sid legacy.Text) (out legacy.Text, err error) {
	t := legacy.TextFromString
	if !auth.NativeMemberProfileSourceNumeric(id) {
		id = t("0")
	}
	if id.String() == "0" {
		return auth.GetWAPLang(t("\u672a\u9009|\u672a\u9009|\u672a\u9009"), lang)
	}
	number, e := legacy.ParseCLRInt64ZhCN(id)
	if e != nil {
		return nil, e
	}
	err = r.Store.with(ctx, false, []string{"wap2_mobile_ua"}, func(ctx context.Context, conn *sql.Conn) error {
		rows, e := readReferenceUserInfoRows(ctx, conn, "SELECT `nameCN`,`nameEN`,`Mode`,`Remark` FROM `wap2_mobile_ua` WHERE `id`=?", number)
		if e != nil {
			return e
		}
		if len(rows) == 0 {
			out, e = auth.GetWAPLang(t("\u672a\u9009|\u672a\u9009|\u672a\u9009"), lang)
			return e
		}
		language, e := legacy.ParseCLRInt64ZhCN(lang)
		if e != nil {
			return e
		}
		name := "nameCN"
		if language > 1 {
			name = "nameEN"
		}
		brand, e := rows[0].text(name)
		if e != nil {
			return e
		}
		mode, e := rows[0].text("Mode")
		if e != nil {
			return e
		}
		remark, e := rows[0].text("Remark")
		if e != nil {
			return e
		}
		out = append(append(append(append(brand, ' '), mode...), ' '), remark.Replace("[sid]", sid.String())...)
		return nil
	})
	if err != nil {
		out = nil
	}
	return out, err
}

type NativeMemberUAOptions struct{ Brand, Platform, Screen, Series []legacy.Text }

func (r NativeMemberUARepository) Options(ctx context.Context) (out NativeMemberUAOptions, err error) {
	err = r.Store.with(ctx, false, []string{"sys_wap_all_type"}, func(ctx context.Context, conn *sql.Conn) error {
		for _, kind := range []struct {
			name string
			dest *[]legacy.Text
		}{{"mobileBand", &out.Brand}, {"mobilePlatForm", &out.Platform}, {"mobileScreen", &out.Screen}, {"mobileSerial", &out.Series}} {
			rows, e := readReferenceUserInfoRows(ctx, conn, "SELECT * FROM `sys_wap_all_type` WHERE `systype`=? ORDER BY `rank` ASC", kind.name)
			if e != nil {
				return e
			}
			for _, row := range rows {
				value, e := row.text("typename")
				if e != nil {
					return e
				}
				*kind.dest = append(*kind.dest, value)
			}
		}
		return nil
	})
	if err != nil {
		out = NativeMemberUAOptions{}
	}
	return out, err
}
func (r NativeMemberUARepository) Select(ctx context.Context, site, user, id int64) (receipt NativeMemberUserInfoReceipt, err error) {
	receipt.Stage = "native-ua-select"
	if site <= 0 || user <= 0 || id < 0 {
		return receipt, ErrNativeMemberUserInfo
	}
	err = r.Store.with(ctx, true, []string{"user"}, func(ctx context.Context, conn *sql.Conn) error {
		query := "SELECT * FROM `user` WHERE `siteid`=? AND `userid`=?"
		before, e := readReferenceUserInfoRows(ctx, conn, query, site, user)
		if e != nil {
			return e
		}
		if len(before) != 1 {
			return ErrNativeMemberUserInfo
		}
		want := maps.Clone(before[0])
		want["mailserverusername"] = sql.NullString{String: strconv.FormatInt(id, 10), Valid: true}
		if e := nativeUserInfoExec(ctx, conn, &receipt, "UPDATE `user` SET `MailServerUserName`=? WHERE `siteid`=? AND `userid`=?", strconv.FormatInt(id, 10), site, user); e != nil {
			return e
		}
		after, e := readReferenceUserInfoRows(ctx, conn, query, site, user)
		if e != nil {
			return e
		}
		if receipt.Affected != 1 || !nativeUserInfoRowsEqual([]referenceUserInfoRow{want}, after) {
			return ErrNativeMemberUserInfo
		}
		receipt.ReadBackVerified = true
		return nil
	})
	return receipt, err
}
func (r NativeMemberUARepository) Add(ctx context.Context, model auth.NativeMemberUA) (receipt NativeMemberUserInfoReceipt, err error) {
	receipt.Stage = "native-ua-add"
	if model.ID != 0 || model.SiteID <= 0 || model.UserID < 0 || model.ShowIndex != 0 || model.Rand != 0 || model.IsCheck < 0 || model.IsCheck > 1 || model.AddTime.IsZero() || model.IsModify == nil || len(model.IsModify) != 0 || model.Remark == nil || len(model.Remark) != 0 {
		return receipt, ErrNativeMemberUserInfo
	}
	for _, value := range []legacy.Text{model.NameCN, model.NameEN, model.Mode, model.Series, model.OSystem, model.Version} {
		if value == nil {
			return receipt, ErrNativeMemberUserInfo
		}
	}
	storedDate, err := nativeMemberUASQLDateTime(model.AddTime)
	if err != nil {
		return receipt, err
	}
	err = r.Store.with(ctx, true, []string{"wap2_mobile_ua"}, func(ctx context.Context, conn *sql.Conn) error {
		args := []any{model.NameCN.String(), model.NameEN.String(), model.Mode.String(), model.Series.String(), model.OSystem.String(), model.WidthPX, model.HeightPX, model.Version.String(), model.IsCheck, model.IsModify.String(), model.UserID, model.SiteID, model.Rand, storedDate.Format("2006-01-02 15:04:05.000"), model.ShowIndex, model.Remark.String()}
		if e := nativeUserInfoExec(ctx, conn, &receipt, nativeMemberUAInsertSQL, args...); e != nil {
			return e
		}
		if receipt.Affected != 1 || receipt.InsertID <= 0 || receipt.InsertID > 2147483647 {
			return ErrNativeMemberUserInfo
		}
		rows, e := readReferenceUserInfoRows(ctx, conn, "SELECT * FROM `wap2_mobile_ua` WHERE `id`=?", receipt.InsertID)
		if e != nil {
			return e
		}
		if len(rows) != 1 || len(rows[0]) != 18 {
			return ErrNativeMemberUserInfo
		}
		row := rows[0]
		for name, want := range map[string]string{"id": strconv.FormatInt(receipt.InsertID, 10), "namecn": model.NameCN.String(), "nameen": model.NameEN.String(), "mode": model.Mode.String(), "series": model.Series.String(), "osystem": model.OSystem.String(), "widthpx": strconv.FormatInt(model.WidthPX, 10), "heightpx": strconv.FormatInt(model.HeightPX, 10), "version": model.Version.String(), "ischeck": strconv.FormatInt(model.IsCheck, 10), "ismodify": "", "userid": strconv.FormatInt(model.UserID, 10), "siteid": strconv.FormatInt(model.SiteID, 10), "rand": "0", "showindex": "0", "remark": ""} {
			cell := row[name]
			if !cell.Valid || cell.String != want {
				return ErrNativeMemberUserInfo
			}
		}
		date, e := nativeLatestUserInfoDate(row["addtime"].String)
		if e != nil || !row["addtime"].Valid || !date.Equal(storedDate) || row["hangbiaoshi"].Valid {
			return ErrNativeMemberUserInfo
		}
		receipt.ReadBackVerified = true
		return nil
	})
	return receipt, err
}
