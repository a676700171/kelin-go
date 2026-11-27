package httpapp

import (
	"context"
	"mime"
	"net/http"
	"regexp"

	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

var classIntegerLiteral = regexp.MustCompile(`^[\t\r\n ]*[+-]?[0-9]+[\t\r\n ]*$`)

func (f LegacyFlow) ServeAdminAddClass(ctx context.Context, r *http.Request) (Response, error) {
	if f.Users.DB == nil || f.Sessions == nil {
		return Response{}, ErrCompatibilityPending
	}
	// The separately tested original template uses CP936. Its live preview is
	// UTF-8, as declared on the rendered form; explicit CP936 replay is retained.
	charset := "utf-8"
	if _, params, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err == nil && params["charset"] != "" {
		charset = params["charset"]
	}
	page, err := f.openAdminPageCharset(r, charset)
	if err != nil {
		return Response{}, err
	}
	defer page.session.LockRequest()()
	level, _ := page.session.GetString("Cache:ManagerLvl")
	if !visiteManagerAllowed(level, "01") {
		location := "http://" + r.Host + "/admin/sessiontimeout.aspx"
		if level != "" {
			location += "?type=01"
		}
		return page.redirect(location), nil
	}
	site, _ := page.session.GetString("Cache:SiteId")
	fields := make(map[string]legacy.Text)
	for _, key := range []string{"Action", "classid", "backurl"} {
		value, err := page.values.GetRequestValue(key, legacy.InputFilter{}, true)
		if err != nil {
			return Response{}, err
		}
		fields[key] = value
	}
	sid, _ := page.session.GetString("Cache:SID")
	jump, _ := page.session.GetString("reflashJump")
	p := render.AdminAddClassPage{ParentID: fields["classid"].String(), SiteID: site, SID: sid, BackURL: fields["backurl"].String(), RefreshJump: jump, Stat: "0"}
	submittedType := ""
	if fields["Action"].String() == "add" {
		for _, key := range []string{"classname", "typeid", "adminusername", "ismodel", "ishidden", "password", "siterowremark", "needMoney", "subMoney", "allowUser", "rank"} {
			value, err := page.values.GetRequestValue(key, legacy.InputFilter{}, true)
			if err != nil {
				return Response{}, err
			}
			fields[key] = value
		}
		submittedType = fields["typeid"].String()
		if len(fields["classname"].Trim()) == 0 || len(fields["typeid"].Trim()) == 0 {
			p.Stat, p.Message = "2", "新增失败!栏目名称不能为空或没有选择对应的模块或有特殊字符!"
		} else {
			in, err := prepareClassInsert(fields, site)
			if err != nil {
				return Response{}, err
			}
			if _, err := f.Users.AddClass(ctx, in); err != nil {
				return Response{}, err
			}
			p.Stat, p.Message = "1", "新增成功!"
			if p.BackURL != "" {
				return page.redirect(p.BackURL + "?classid=" + p.ParentID), nil
			}
		}
	}
	categories, err := f.Users.ClassCategories(ctx)
	if err != nil {
		return Response{}, err
	}
	if p.ParentID == "0" {
		p.ParentName = "栏目首页"
	} else {
		id, err := parseClassInteger(p.ParentID)
		if err != nil {
			return Response{}, err // Original empty/invalid classid is not repaired to 0.
		}
		p.ParentName, err = f.Users.ClassParentName(ctx, id)
		if err != nil {
			return Response{}, err
		}
	}
	templates, err := f.Users.ClassTemplates(ctx)
	if err != nil {
		return Response{}, err
	}
	p.First, p.Second, p.Javascript, err = render.ClassOptionMarkup(categories, templates, submittedType)
	if err != nil {
		return Response{}, err
	}
	return page.htmlResponse(render.AdminAddClassEnhanced(p)), nil
}

func parseClassInteger(value string) (int64, error) {
	// Other original T-SQL expressions are not translated by this adapter yet.
	// Report pending, not a fabricated validation message or successful insert.
	if !classIntegerLiteral.MatchString(value) {
		return 0, ErrCompatibilityPending
	}
	return legacy.ParseInt64(value)
}

func prepareClassInsert(fields map[string]legacy.Text, site string) (repository.AddClassInput, error) {
	in := repository.AddClassInput{Rank: fields["rank"].String()}
	for _, pair := range []struct {
		value  string
		target *int64
	}{{site, &in.SiteID}, {fields["classid"].String(), &in.ParentID}, {fields["typeid"].String(), &in.TypeID}, {fields["ismodel"].String(), &in.IsModel}, {fields["ishidden"].String(), &in.IsHidden}} {
		value, err := parseClassInteger(pair.value)
		if err != nil {
			return in, err
		}
		*pair.target = value
	}
	for _, pair := range []struct {
		key    string
		max    int
		target *string
	}{{"classname", 50, &in.Name}, {"adminusername", 200, &in.AdminUsername}, {"password", 50, &in.Password}, {"siterowremark", 0, &in.RowRemark}, {"needMoney", 10, &in.NeedMoney}, {"subMoney", 10, &in.SubMoney}, {"allowUser", 500, &in.AllowUser}} {
		value, err := legacy.ClassSQLText(fields[pair.key], pair.max)
		if err != nil {
			return in, err
		}
		*pair.target = value
	}
	return in, nil
}
