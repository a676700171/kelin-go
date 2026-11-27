package httpapp

import (
	"context"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

func (f LegacyFlow) openAdminUserManagementPage(r *http.Request) (*adminPageContext, error) {
	charset := "utf-8"
	if _, p, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err == nil && p["charset"] != "" {
		charset = p["charset"]
	}
	return f.openAdminPageCharset(r, charset)
}

func adminUserSession(p *adminPageContext, key string) string {
	v, _ := p.session.GetString(key)
	return v
}

func adminUserGate(p *adminPageContext) (int64, int64, string, error) {
	level := adminUserSession(p, "Cache:ManagerLvl")
	if !visiteManagerAllowed(level, "01") {
		return 0, 0, level, nil
	}
	site, err := legacy.ParseInt64(adminUserSession(p, "Cache:SiteId"))
	if err != nil {
		return 0, 0, level, err
	}
	id, err := legacy.ParseInt64(adminUserSession(p, "Cache:UserID"))
	if err == nil && (site <= 0 || id <= 0) {
		return 0, 0, "", nil
	}
	return site, id, level, err
}

func adminUserDenied(p *adminPageContext, r *http.Request, code string) Response {
	location := "http://" + r.Host + "/admin/sessiontimeout.html"
	if code != "" {
		location += "?type=" + code
	}
	return p.redirect(location)
}

func (f LegacyFlow) adminUserInputFilter() (legacy.InputFilter, error) {
	if f.WAPSettings == nil {
		return legacy.InputFilter{}, ErrCompatibilityPending
	}
	patterns, err := f.WAPSettings.GetAppString(legacy.TextFromString("KL_In"))
	if err != nil {
		return legacy.InputFilter{}, err
	}
	return legacy.InputFilter{KLIn: patterns.String()}, nil
}

func adminUserRead(values legacy.RequestValues, key string, applyFilter bool, filter legacy.InputFilter) (string, error) {
	v := values.RawValue(key)
	if applyFilter {
		var err error
		v, err = filter.Admin(v.Trim())
		if err != nil {
			return "", err
		}
	}
	return v.String(), nil
}

func adminUserOptionalNumber(value string) (*int64, error) {
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}
	n, err := legacy.ParseInt64(value)
	return &n, err
}

func adminUserSearchInput(p *adminPageContext, site int64, level string, filter legacy.InputFilter) (repository.AdminUserSearch, map[string]string, error) {
	s := repository.AdminUserSearch{SiteID: site, Super: level == "00", Page: 1, PageSize: 15, Sort: "userid"}
	fields := map[string]string{}
	for _, key := range []string{"DropDownList1", "DropDownList2", "DropDownList3", "TextBox1", "TextBox2", "TextBox3", "TextBox4", "TextBox5", "TextBox6", "TextBox7", "TextBox8", "tb_page", "tb_pagecount"} {
		v, err := adminUserRead(p.values, key, true, filter)
		if err != nil {
			return s, nil, err
		}
		fields[key] = v
	}
	s.State, s.Role, s.Username, s.Nickname = fields["DropDownList1"], fields["DropDownList2"], fields["TextBox2"], fields["TextBox3"]
	s.Email, s.Mobile, s.QQ = fields["TextBox5"], fields["TextBox7"], fields["TextBox8"]
	for _, entry := range []struct {
		key  string
		dest **int64
	}{{"TextBox1", &s.UserID}, {"DropDownList3", &s.Identity}, {"TextBox4", &s.ExpiredDays}, {"TextBox6", &s.RemainingDays}} {
		var err error
		*entry.dest, err = adminUserOptionalNumber(fields[entry.key])
		if err != nil {
			return s, nil, err
		}
	}
	size := fields["tb_pagecount"]
	if size == "" {
		size = adminUserSession(p, "Cache:PageSize")
	}
	if size != "" {
		n, err := strconv.ParseInt(size, 10, 32)
		if err != nil || n < 1 {
			return s, nil, ErrCompatibilityPending
		}
		s.PageSize = int(n)
	}
	page := fields["tb_page"]
	if strings.EqualFold(p.values.RawValue("__EVENTTARGET").String(), "AspNetPager1") {
		page = p.values.RawValue("__EVENTARGUMENT").String()
	}
	if page != "" {
		n, err := strconv.ParseInt(page, 10, 32)
		if err != nil || n < 1 {
			return s, nil, ErrCompatibilityPending
		}
		s.Page = int(n)
	}
	if v := adminUserSession(p, "AdminUserManagement:Sort"); v != "" {
		s.Sort = v
		s.Ascending = adminUserSession(p, "AdminUserManagement:Ascending") == "1"
	}
	if p.values.RawValue("__EVENTTARGET").String() == "DataGrid1" {
		if column, ok := strings.CutPrefix(p.values.RawValue("__EVENTARGUMENT").String(), "Sort$"); ok {
			if s.Sort == column {
				s.Ascending = !s.Ascending
			} else {
				s.Sort = column
				s.Ascending = false
			}
		}
	}
	return s, fields, nil
}

func adminUserSelectedIDs(values legacy.RequestValues, filter legacy.InputFilter) (string, error) {
	var selected []string
	for _, field := range values.Form {
		if field.Name.String() != "hidHangBiaoShis" {
			continue
		}
		value, err := filter.Admin(field.Value.Trim())
		if err != nil {
			return "", err
		}
		selected = append(selected, value.String())
	}
	return strings.Join(selected, ","), nil
}

func adminUserLockMessage(locked bool, result repository.AdminUserLockBatchResult, err error) string {
	confirmed, skipped := 0, 0
	for _, entry := range result.Entries {
		if entry.Matched {
			confirmed++
		} else {
			skipped++
		}
	}
	summary := fmt.Sprintf("已确认 %d 项；未找到或不在当前网站 %d 项。", confirmed, skipped)
	if err != nil {
		if result.FailedIndex < 0 {
			return "请选择需要锁定或解锁的用户。"
		}
		if result.Unconfirmed {
			return fmt.Sprintf("第 %d 项结果未确认，可能已有部分写入；未继续后续用户，请重新核对。%s", result.FailedIndex+1, summary)
		}
		return fmt.Sprintf("第 %d 项用户编号无效；此前变更不回滚，未继续后续用户。%s", result.FailedIndex+1, summary)
	}
	operation := "解锁"
	if locked {
		operation = "锁定"
	}
	return operation + "处理完成。" + summary
}

func (f LegacyFlow) ServeAdminUserManage(ctx context.Context, r *http.Request) (Response, error) {
	if f.Sessions == nil || f.Users.DB == nil {
		return Response{}, ErrCompatibilityPending
	}
	p, err := f.openAdminUserManagementPage(r)
	if err != nil {
		return Response{}, err
	}
	defer p.session.LockRequest()()
	site, _, level, err := adminUserGate(p)
	if err != nil {
		return Response{}, err
	}
	if !visiteManagerAllowed(level, "01") {
		code := ""
		if level != "" {
			code = "01"
		}
		return adminUserDenied(p, r, code), nil
	}
	token, err := adminCSRFToken(p, "AdminUserManagement:CSRF")
	if err != nil {
		return Response{}, err
	}
	if r.Method == http.MethodPost && !adminCSRFValid(p, token) {
		return adminCSRFRejected(p), nil
	}
	filter, err := f.adminUserInputFilter()
	if err != nil {
		return Response{}, err
	}
	commandValue, err := filter.Admin(p.values.Form.Get("CommandType").Trim())
	if err != nil {
		return Response{}, err
	}
	command := strings.ToLower(commandValue.String())
	message := ""
	action, err := adminUserRead(p.values, "action", true, filter)
	if err != nil {
		return Response{}, err
	}
	if action != "" {
		return Response{}, ErrCompatibilityPending
	}
	s, fields, err := adminUserSearchInput(p, site, level, filter)
	if err != nil {
		return Response{}, err
	}
	if command != "" {
		if r.Method != http.MethodPost {
			return Response{}, ErrCompatibilityPending
		}
		selected, err := adminUserSelectedIDs(p.values, filter)
		if err != nil {
			return Response{}, err
		}
		switch command {
		case "edit":
			id, e := legacy.ParseInt64(selected)
			if e != nil {
				return Response{}, ErrCompatibilityPending
			}
			return p.redirect("UserModify.html?UserID=" + strconv.FormatInt(id, 10)), nil
		case "lock", "unlock":
			result, writeErr := f.Users.SetAdminManagedUserLocks(ctx, selected, site, level == "00", command == "lock")
			message = adminUserLockMessage(command == "lock", result, writeErr)
		default:
			return Response{}, ErrCompatibilityPending
		}
	}
	users, total, page, err := f.Users.AdminManagedUsers(ctx, s)
	if err != nil {
		if command == "lock" || command == "unlock" {
			response := p.htmlResponse(render.AdminUserManage(render.AdminUserManagePage{Token: token, Fields: fields, Message: message, ReadFailed: true}))
			response.Status = http.StatusServiceUnavailable
			return response, nil
		}
		return Response{}, err
	}
	identities, err := f.Users.AdminUserIdentities(ctx, site)
	if err != nil {
		if command == "lock" || command == "unlock" {
			response := p.htmlResponse(render.AdminUserManage(render.AdminUserManagePage{Token: token, Fields: fields, Message: message, ReadFailed: true}))
			response.Status = http.StatusServiceUnavailable
			return response, nil
		}
		return Response{}, err
	}
	if !p.session.SetString("Cache:PageSize", strconv.Itoa(s.PageSize)) || !p.session.SetString("AdminUserManagement:Sort", s.Sort) {
		return Response{}, ErrCompatibilityPending
	}
	ascending := "0"
	if s.Ascending {
		ascending = "1"
	}
	if !p.session.SetString("AdminUserManagement:Ascending", ascending) {
		return Response{}, ErrCompatibilityPending
	}
	return p.htmlResponse(render.AdminUserManage(render.AdminUserManagePage{Token: token, Users: users, Identities: identities, Fields: fields, Total: total, Page: page, PageSize: s.PageSize, Message: message})), nil
}

// Latest UserModify.CheckUserRight distinguishes deputies (site != actor)
// from primary accounts. The caller validates proposed role tokens separately.
func adminUserRightCode(level string, site, actor int64, target *repository.AdminManagedUser, proposed string) string {
	if level != "00" && site != target.SiteID {
		return "06"
	}
	self := actor == target.UserID
	allowed := func(v string) bool { return v == "01" || v == "02" || v == "03" || v == "04" }
	if level == "01" {
		if site != actor {
			if !self && target.Values["managerlvl"] != "02" {
				return "06"
			}
			want := "02"
			if self {
				want = "01"
			}
			if proposed != "" && proposed != want {
				return "07"
			}
		} else {
			if self {
				if proposed != "" && proposed != "01" {
					return "07"
				}
			} else {
				if proposed != "" && !allowed(proposed) {
					return "07"
				}
			}
		}
	}
	if level == "00" {
		if site != actor {
			if self {
				if proposed != "" && proposed != "00" {
					return "07"
				}
			} else {
				if !allowed(target.Values["managerlvl"]) {
					return "06"
				}
				if proposed != "" && !allowed(proposed) {
					return "07"
				}
			}
		} else if self && proposed != "" && proposed != "00" {
			return "07"
		}
	}
	return ""
}

func adminUserProfileChanges(values legacy.RequestValues, current *repository.AdminManagedUser, filter legacy.InputFilter) (map[string]any, string, error) {
	changes := map[string]any{}
	if v := values.Form.Get("tb_nickname"); v != nil && len(v.Trim()) == 0 {
		return nil, "请输入昵称！", nil
	}
	for _, entry := range []struct {
		form, col    string
		trim, filter bool
	}{
		{"tb_nickname", "nickname", false, true}, {"tb_shenggao", "shenggao", true, true}, {"tb_tizhong", "tizhong", true, true}, {"tb_xingzuo", "xingzuo", true, true},
		{"ddl_fenfuo", "fenfuo", false, false}, {"tb_zhiye", "zhiye", false, true}, {"tb_city", "city", false, true}, {"tb_mobile", "mobile", false, true}, {"tb_email", "email", false, true},
		{"tb_moneyname", "moneyname", false, false}, {"tb_remark", "remark", false, true}, {"tb_MailServerUserName", "MailServerUserName", true, true}, {"ddl_right", "managerlvl", false, false},
	} {
		v := values.Form.Get(entry.form)
		if v == nil {
			continue
		}
		if entry.trim {
			v = v.Trim()
		}
		if entry.col == "shenggao" || entry.col == "tizhong" {
			if _, err := strconv.ParseInt(v.String(), 10, 32); err != nil {
				fallback := "180"
				if entry.col == "tizhong" {
					fallback = "120"
				}
				v = legacy.TextFromString(fallback)
			}
		}
		if entry.filter {
			var err error
			v, err = filter.Admin(v)
			if err != nil {
				return nil, "", err
			}
		}
		changes[entry.col] = v.String()
	}
	for _, entry := range []struct {
		form, col string
		bits      int
	}{{"ddl_sex", "sex", 16}, {"tb_mybankmoney", "myBankMoney", 32}, {"tb_expr", "expr", 64}, {"tb_logintimes", "LoginTimes", 32}, {"ddl_LockUser", "LockUser", 16}, {"ddl_subtype", "SessionTimeout", 64}} {
		v := values.Form.Get(entry.form)
		if v == nil {
			continue
		}
		text := v.Trim().String()
		if text == "" {
			continue
		}
		n, err := strconv.ParseInt(text, 10, entry.bits)
		if err != nil {
			return nil, "数值格式不正确！", nil
		}
		if (entry.col == "sex" || entry.col == "LockUser") && n != 0 && n != 1 {
			return nil, "数值格式不正确！", nil
		}
		changes[entry.col] = n
	}
	if value := values.Form.Get("tb_age"); value != nil {
		age, err := strconv.ParseInt(value.Trim().String(), 10, 32)
		if err != nil {
			age = 20
		}
		changes["age"] = age
	}
	if v := values.Form.Get("tb_aihao"); v != nil {
		interest, err := filter.Admin(v.Trim())
		if err != nil {
			return nil, "", err
		}
		qq, err := filter.Admin(values.Form.Get("tb_qq").Trim())
		if err != nil {
			return nil, "", err
		}
		changes["aihao"] = interest.String() + "_" + qq.String()
	}
	password := values.Form.Get("tb_password").Trim()
	if len(password) != 0 {
		if !slices.Equal(password, values.Form.Get("tb_repw").Trim()) {
			return nil, "两次密码不一致,请重输！", nil
		}
		digest, err := legacy.MD5Text(password)
		if err != nil {
			return nil, "", err
		}
		changes["password"] = digest.String()
	}
	if role, ok := changes["managerlvl"]; ok {
		switch role {
		case "00", "01", "02", "03", "04":
		default:
			return nil, "权限级别可能选错了！", nil
		}
	}
	return changes, "", nil
}

var adminUserExpiryCalendar = regexp.MustCompile(`^([0-9]{4})-([0-9]{2})-([0-9]{2})$`)

// The original day.js picker emits yyyy-MM-dd. Translate only that observed
// language into the existing SQL-range CLR date parser's canonical input.
// Do not treat the database-cell parser as arbitrary DateTime.Parse support.
func parseAdminUserExpiryCalendar(value legacy.Text) (time.Time, error) {
	parts := adminUserExpiryCalendar.FindStringSubmatch(value.Trim().String())
	if parts == nil {
		return time.Time{}, ErrCompatibilityPending
	}
	year, _ := strconv.Atoi(parts[1])
	month, _ := strconv.Atoi(parts[2])
	day, _ := strconv.Atoi(parts[3])
	canonical := legacy.TextFromString(fmt.Sprintf("%04d/%d/%d 0:00:00", year, month, day))
	date, err := auth.ParseWAPTitleDatabaseDate(canonical)
	if err != nil {
		return time.Time{}, legacy.ErrCLRFormat
	}
	return date, nil
}

func adminUserExpiryChange(value legacy.Text, current *repository.AdminManagedUser) (*time.Time, string, error) {
	if len(value.Trim()) == 0 {
		return nil, "", nil
	}
	// c() skips UpdateUserEndTime when the target user owns its site, even
	// for a super administrator and even if a forged date is unparseable.
	if current.UserID == current.SiteID {
		return nil, "站长本人有效期保持原值。", nil
	}
	date, err := parseAdminUserExpiryCalendar(value)
	if errors.Is(err, ErrCompatibilityPending) {
		return nil, "", err
	}
	if err != nil {
		return nil, "有效期日期无效，未修改有效期。", nil
	}
	return &date, "", nil
}

func (f LegacyFlow) ServeAdminUserModify(ctx context.Context, r *http.Request) (Response, error) {
	if f.Sessions == nil || f.Users.DB == nil {
		return Response{}, ErrCompatibilityPending
	}
	p, err := f.openAdminUserManagementPage(r)
	if err != nil {
		return Response{}, err
	}
	defer p.session.LockRequest()()
	site, actor, level, err := adminUserGate(p)
	if err != nil {
		return Response{}, err
	}
	if !visiteManagerAllowed(level, "01") {
		code := ""
		if level != "" {
			code = "01"
		}
		return adminUserDenied(p, r, code), nil
	}
	token, err := adminCSRFToken(p, "AdminUserManagement:CSRF")
	if err != nil {
		return Response{}, err
	}
	if r.Method == http.MethodPost && !adminCSRFValid(p, token) {
		return adminCSRFRejected(p), nil
	}
	filter, err := f.adminUserInputFilter()
	if err != nil {
		return Response{}, err
	}
	id := actor
	if text := p.values.RawValue("UserID").Trim().String(); text != "" {
		id, err = legacy.ParseInt64(text)
		if err != nil {
			return Response{}, err
		}
	}
	if id <= 0 {
		return Response{}, ErrCompatibilityPending
	}
	user, err := f.Users.AdminManagedUser(ctx, id)
	if err != nil {
		return Response{}, err
	}
	if user == nil {
		return Response{Status: http.StatusNotFound, Header: http.Header{"Content-Type": {"text/plain; charset=utf-8"}}, Body: []byte("用户不存在")}, nil
	}
	if code := adminUserRightCode(level, site, actor, user, ""); code != "" {
		return adminUserDenied(p, r, code), nil
	}
	if r.Method == http.MethodPost && p.values.Form.Get("bt_return") != nil {
		return p.redirect("UserManage.html"), nil
	}
	card, err := f.Users.AdminManagedUserCard(ctx, id)
	if err != nil {
		return Response{}, err
	}
	message := ""
	saved := false
	if r.Method == http.MethodPost && (p.values.Form.Get("bt_ok") != nil || p.values.Form.Get("Action").String() == "save") {
		changes, msg, e := adminUserProfileChanges(p.values, user, filter)
		if e != nil {
			return Response{}, e
		}
		message = msg
		if message == "" {
			proposed := user.Values["managerlvl"]
			if v, ok := changes["managerlvl"]; ok {
				proposed = v.(string)
			}
			if code := adminUserRightCode(level, site, actor, user, proposed); code != "" {
				return adminUserDenied(p, r, code), nil
			}
			if len(changes) == 0 {
				return Response{}, ErrCompatibilityPending
			}
			expiry, expiryNotice, e := adminUserExpiryChange(p.values.Form.Get("tb_changDate"), user)
			if e != nil {
				return Response{}, e
			}
			if expiry != nil {
				// Original date UPDATE is before UpdateUser and its catch does
				// not roll back or prevent the later profile/card statements.
				if e = f.Users.UpdateAdminManagedUserEndTime(ctx, user.SiteID, id, *expiry); e != nil {
					expiryNotice = "有效期修改失败，未确认有效期变更。"
				}
			}
			profileOK, cardOK := true, true
			if err = f.Users.SaveAdminManagedUser(ctx, id, changes); err != nil {
				profileOK = false
				message = "资料保存失败，未确认全部变更；可能已有部分写入，请核对。"
			} else {
				touched := false
				submittedCard := make(map[string]string, len(card))
				for column, value := range card {
					submittedCard[column] = value
				}
				for _, entry := range []struct{ form, col string }{{"tb_ltd", "ltd"}, {"tb_realname", "realname"}, {"tb_id", "nameID"}, {"tb_zhiye", "zhiye"}, {"tb_tel", "tel"}, {"tb_mobile", "mobile"}, {"tb_email", "email"}, {"tb_website", "website"}, {"tb_address", "address"}, {"tb_postcode", "post"}, {"tb_sale", "sale"}, {"tb_bank", "bank"}, {"tb_account", "cardnum"}} {
					if v := p.values.Form.Get(entry.form); v != nil {
						submittedCard[entry.col] = v.String()
						touched = true
					}
				}
				if touched {
					if err = f.Users.SaveAdminManagedUserCard(ctx, id, submittedCard, f.clock()); err != nil {
						cardOK = false
						message = "资料已保存，但名片保存失败；可能已有部分写入，请核对。"
					}
				}
			}
			freshUser, userReadErr := f.Users.AdminManagedUser(ctx, id)
			freshCard, cardReadErr := f.Users.AdminManagedUserCard(ctx, id)
			readOK := userReadErr == nil && freshUser != nil && cardReadErr == nil
			if userReadErr == nil && freshUser != nil {
				user = freshUser
			}
			if cardReadErr == nil {
				card = freshCard
			}
			// Even failed statements can leave partial writes. Render confirmed
			// database readback, never the submitted values as a success result.
			saved = true
			if profileOK && cardOK && readOK {
				message = "保存成功!"
				if expiryNotice != "" {
					message = "资料保存成功! " + expiryNotice
				}
			} else {
				if !readOK {
					message += " 保存后读取失败，页面资料未全部确认，请重新查询。"
				}
				if expiryNotice != "" {
					message += " " + expiryNotice
				}
			}
		}
	}
	identities, err := f.Users.AdminUserIdentities(ctx, site)
	if err != nil {
		return Response{}, err
	}
	fields := map[string]string{}
	if message != "" && !saved {
		for _, v := range p.values.Form {
			if v.Name != nil && !strings.Contains(strings.ToLower(v.Name.String()), "password") && !strings.EqualFold(v.Name.String(), "tb_repw") {
				fields[v.Name.String()] = v.Value.String()
			}
		}
	}
	return p.htmlResponse(render.AdminUserModify(render.AdminUserModifyPage{Token: token, User: *user, Card: card, Identities: identities, Fields: fields, Message: message})), nil
}
