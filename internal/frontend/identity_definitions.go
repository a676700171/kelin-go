package frontend

import (
	"embed"
	"errors"
	"html/template"
	"io"
	"net/url"
	"strconv"
	"strings"
)

//go:embed templates/identity_definitions.html templates/identity_definitions_palette.html assets/identity-definitions.css
var identityDefinitionsAssets embed.FS

var identityDefinitionsTemplate = template.Must(template.Must(template.ParseFS(files, "templates/layout.html")).ParseFS(identityDefinitionsAssets, "templates/identity_definitions.html", "templates/identity_definitions_palette.html"))

type identityDefinitionsTemplateData struct {
	IdentityDefinitionsView
	Layout                                                            pageLayout
	Labels                                                            map[string]string
	PasswordLabels                                                    memberPasswordLabels
	ListReady, ModifyReady, DeleteReady, ColorReady, PasswordRejected bool
}

func identityDefinitionsLabels(lang string) map[string]string {
	labels := map[string]string{
		"LIST": "\u4f1a\u5458\u8eab\u4efd\u5206\u7c7b\u7ba1\u7406", "MODIFY": "\u4fee\u6539\u5206\u7c7b", "DELETE": "\u5220\u9664", "COLOR": "\u67e5\u770b\u5e38\u7528\u989c\u8272",
		"ADDOK": "\u6dfb\u52a0\u6210\u529f\uff01", "MODOK": "\u4fee\u6539\u6210\u529f\uff01", "OK": "\u5220\u9664\u6210\u529f\uff01",
		"ListNull":   "\u8eab\u4efd\u540d\u79f0\u4e0d\u80fd\u4e3a\u7a7a\uff0c\u6216\u56fe\u6807\u683c\u5f0f\u53ea\u80fdjpg,png,gif",
		"ModifyNull": "\u540d\u79f0\u6216\u56fe\u7247\u5176\u4e2d\u4e00\u4e2a\u4e0d\u80fd\u4e3a\u7a7a\uff0c\u56fe\u7247\u53ea\u80fd\u662fgif,jpg,gif,png\u683c\u5f0f",
		"Icon":       "\u4f18\u5148\u7ea7\u4e00\u8eab\u4efd\u56fe\u6807", "Name": "\u4f18\u5148\u7ea7\u4e8c\u8eab\u4efd\u540d\u79f0", "ModifyName": "\u5206\u7c7b\u540d\u79f0\u6216\u56fe\u7247\u5730\u5740", "ModifyIcon": "\u66f4\u6362\u56fe\u6807",
		"Color": "\u6635\u79f0\u989c\u8272", "MoneyPercent": "\u53d1\u5e16\u5e01\u9012\u589e", "ExperiencePercent": "\u56de\u5e16\u7ecf\u9a8c\u9012\u589e",
		"MonthlyRMB": "\u6bcf\u6708(30\u5929)\u8d2d\u4e70\u9700\u8981RMB(0\u4e3a\u5173\u95ed\u8d2d\u4e70\u529f\u80fd)", "ModifyRMB": "\u8d2d\u4e70\u9700\u8981RMB(0\u4e3a\u5173\u95ed\u8d2d\u4e70\u529f\u80fd)",
		"Add": " \u786e\u5b9a\u6dfb\u52a0 ", "Modify": "\u4fee\u6539", "Save": "\u4fdd\u5b58", "ConfirmDelete": "\u786e\u5b9a\u8981\u5220\u9664\u5417\uff1f\u662f\uff01",
		"Columns":  "\u8eab\u4efdID_\u5206\u7c7b\u540d_\u6635\u79f0\u989c\u8272_\u5e01\u589e%_\u7ecf\u9a8c\u589e%_\u9700\u8981RMB",
		"Ordinary": "0_\u666e\u901a\u4f1a\u5458_\u9ed8\u8ba4\u989c\u8272_0%_0%_\uffe50.00", "Empty": "\u6ca1\u6709\u5efa\u5206\u7c7b\uff0c\u8bf7\u5148\u6dfb\u52a0",
		"Policy":     "\u8bf4\u660e:\u4e3a\u9632\u5237\u5e01\u548c\u7ecf\u9a8c\uff0c\u5728\u7f51\u7ad9\u9ed8\u8ba4\u8bbe\u7f6e\u301061\u3011\u301062\u3011\u4e2d\u8bbe\u7f6e\u6700\u5927\u503c \u3002",
		"Relation":   "\u4e00\u5bf9\u4e00\u5173\u7cfb\uff0c\u5373\u4e00\u4e2a\u7528\u6237\u53ea\u80fd\u5bf9\u5e94\u4e00\u4e2a\u8eab\u4efd\u7ea7\u522b\uff0c\u5efa\u8bae\u8eab\u4efd\u7ea7\u522b\u662f\u6309\u8eab\u4efdID\u9012\u589e\u7684(\u5982VIP1,VIP2)\uff0c\u4f1a\u5458\u53ef\u4ee5\u5728WAP\u4e0a\u7528RMB\u76f4\u63a5\u8d2d\u4e70\uff01",
		"Permission": "\u8bbf\u95ee\u6743\u9650\u8bbe\u7f6e", "PermissionTip": "\u680f\u76ee\u63a7\u5236\u8bbf\u95ee\u8bf7\u5728\u3010\u9875\u9762\u7efc\u5408\u6392\u7248\u3011\u2192\u3010\u4fee\u6539\u3011\u2192\u680f\u76ee\u5c5e\u6027\u4e2d\u7684\u3010\u5141\u8bb8\u4f1a\u5458\u8eab\u4efdID\u3011\u4e2d\u5f55\u5165\u672c\u9875\u9762\u4e2d\u7684\u8eab\u4efdID\u503c\u3002",
		"ColorTip": "\u6635\u79f0\u989c\u8272\u5728WAP2.0\u4ee5\u4e0a\u7248\u672c\u6709\u6548\u3002", "InfoTitle": "\u754c\u9762\u63d0\u793a", "InfoContent": "\u65e0\u6743\u9650\u65f6\u63d0\u793a\u5185\u5bb9(\u652f\u6301UBB)",
	}
	if lang != "0" && lang != "1" {
		labels["LIST"], labels["MODIFY"], labels["DELETE"], labels["COLOR"] = "my fav admin", "modify class", "delete", "delete"
		labels["ADDOK"], labels["MODOK"], labels["OK"] = "add successfully!", "modify successfully!", "Deleted successfully!"
		labels["Add"], labels["Modify"], labels["ConfirmDelete"] = " submit ", "submit", "Are you sure? YES"
	}
	return labels
}

func identityDefinitionsNumber(value string, positive bool) bool {
	n, err := strconv.ParseInt(value, 10, 64)
	return err == nil && strconv.FormatInt(n, 10) == value && (n > 0 || !positive && n == 0)
}

func identityDefinitionsNavigation(value, site string, nested bool, paths ...string) (*url.URL, error) {
	u, err := accountNavigationURL(value, paths...)
	if err != nil || u.Fragment != "" || u.ForceQuery || layoutURLHasLegacyTarget(value) {
		return nil, errors.New("identity definition navigation is not native")
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(query["siteid"]) != 1 || query.Get("siteid") != site {
		return nil, errors.New("identity definition navigation changes site")
	}
	seen := map[string]bool{}
	for key, values := range query {
		name := strings.ToLower(key)
		if seen[name] || len(values) != 1 || !bookViewContentText(values[0]) || bookViewContentChoice(name, "sid", "csrf", "password", "needpassword", "secret") {
			return nil, errors.New("identity definition navigation carries credentials or duplicates")
		}
		seen[name] = true
		if name == "action" && bookViewContentChoice(values[0], "goadd", "gomod", "goaddinfo", "godel", "godelall") {
			return nil, errors.New("identity definition navigation cannot mutate through GET")
		}
		if name == "backurl" || name == "return" {
			if nested {
				return nil, errors.New("identity definition return navigation is recursive")
			}
			if _, err := identityDefinitionsNavigation(values[0], site, true); err != nil {
				return nil, err
			}
		}
	}
	return u, nil
}

func identityDefinitionsLink(link BookListLink, view IdentityDefinitionsView, required bool, paths ...string) error {
	if err := validateBookListLink(link); err != nil {
		return err
	}
	if err := bookViewText(link.Key, link.Label, link.URL, link.PendingReason); err != nil {
		return err
	}
	if link.URL == "" {
		if required {
			return errors.New("identity definition navigation cannot be pending")
		}
		return nil
	}
	_, err := identityDefinitionsNavigation(link.URL, view.SiteID, false, paths...)
	return err
}

func identityDefinitionsEndpoint(value, path string, allowed map[string]string) error {
	u, err := accountNavigationURL(value, path)
	if err != nil || u.Fragment != "" || u.ForceQuery || layoutURLHasLegacyTarget(value) {
		return errors.New("identity definition form action is not its native endpoint")
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(query) != len(allowed) {
		return errors.New("identity definition form query context is invalid")
	}
	for name, want := range allowed {
		if len(query[name]) != 1 || query.Get(name) != want || !bookViewContentText(want) {
			return errors.New("identity definition form query changed admission context")
		}
	}
	return nil
}

func identityDefinitionsHidden(fields []NativeHiddenField, view IdentityDefinitionsView, action string, extra map[string]string) error {
	want := map[string]string{"action": action, "siteid": view.SiteID, "classid": view.ClassID}
	for key, value := range extra {
		want[key] = value
	}
	if len(fields) != len(want)+2 {
		return errors.New("identity definition hidden context is incomplete or shadowed")
	}
	order := []string{"action", "siteid", "classid"}
	if _, ok := extra["id"]; ok {
		order = append(order, "id")
	}
	order = append(order, "backurl", "csrf")
	for i, name := range order {
		if fields[i].Name != name {
			return errors.New("identity definition original hidden field order changed")
		}
	}
	seen := map[string]bool{}
	for _, field := range fields {
		if !nativeHiddenFieldName(field.Name) || field.Name != strings.ToLower(field.Name) || seen[field.Name] || !bookViewContentText(field.Value) {
			return errors.New("identity definition hidden context is duplicated or invalid")
		}
		seen[field.Name] = true
		switch field.Name {
		case "csrf":
			if strings.TrimSpace(field.Value) == "" {
				return errors.New("identity definition native CSRF is missing")
			}
		case "backurl":
			if _, err := identityDefinitionsNavigation(field.Value, view.SiteID, false); err != nil {
				return err
			}
			if view.SourceLink.URL != "" && field.Value != view.SourceLink.URL {
				return errors.New("identity definition hidden backurl differs from original source link")
			}
		default:
			value, ok := want[field.Name]
			if !ok || field.Value != value {
				return errors.New("identity definition hidden field shadows a control or changes admission")
			}
		}
	}
	for key := range want {
		if !seen[key] {
			return errors.New("identity definition hidden context is incomplete")
		}
	}
	if !seen["csrf"] || !seen["backurl"] {
		return errors.New("identity definition CSRF or backurl is missing")
	}
	return nil
}

func validateIdentityDefinitionsForm(form *IdentityDefinitionsForm, view IdentityDefinitionsView) error {
	if form == nil {
		return errors.New("identity definition form is missing")
	}
	path, action := IdentityDefinitionsPath, "goadd"
	extra := map[string]string{}
	if view.Page == IdentityDefinitionsModifyPage {
		path, action = IdentityDefinitionsModifyPath, "gomod"
		for _, field := range form.HiddenFields {
			if field.Name == "id" {
				extra["id"] = field.Value
			}
		}
		if !identityDefinitionsNumber(extra["id"], true) {
			return errors.New("identity definition modify identity is missing")
		}
	}
	if err := identityDefinitionsEndpoint(form.ActionURL, path, nil); err != nil {
		return err
	}
	if err := identityDefinitionsHidden(form.HiddenFields, view, action, extra); err != nil {
		return err
	}
	if err := bookViewText(form.SubjectName, form.Color, form.AddPercent, form.AddPercentExp, form.OrderNum, form.UploadPendingReason); err != nil {
		return err
	}
	if form.Upload == nil {
		if strings.TrimSpace(form.UploadPendingReason) == "" {
			return errors.New("identity definition real upload capability or pending reason is missing")
		}
	} else if form.UploadPendingReason != "" || bookViewText(form.Upload.Accept, form.Upload.Hint) != nil {
		return errors.New("identity definition upload display is ambiguous")
	}
	return identityDefinitionsLink(form.ColorLink, view, false, IdentityDefinitionsColorPath)
}

func validateIdentityDefinitionsList(list *IdentityDefinitionsList, view IdentityDefinitionsView) error {
	if list == nil || list.InfoForm == nil || list.NoDefinitions && len(list.Rows) != 0 {
		return errors.New("identity definition actual list or card_info form is missing")
	}
	info := list.InfoForm
	if err := identityDefinitionsEndpoint(info.ActionURL, IdentityDefinitionsPath, nil); err != nil {
		return err
	}
	if err := identityDefinitionsHidden(info.HiddenFields, view, "goaddinfo", nil); err != nil {
		return err
	}
	if err := bookViewText(info.Content); err != nil {
		return err
	}
	if err := identityDefinitionsLink(list.Preview, view, false); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, row := range list.Rows {
		if !identityDefinitionsNumber(row.ID, true) || seen[row.ID] {
			return errors.New("identity definition row has duplicated or invalid ID")
		}
		seen[row.ID] = true
		if err := bookViewText(row.Name, row.Color, row.AddPercent, row.AddPercentExp, row.Rank); err != nil {
			return err
		}
		if row.Image != nil {
			if _, ok := bookViewContentURL(row.Image.URL, true); !ok {
				return errors.New("identity definition icon URL is not an admitted image")
			}
			if err := validateBookViewImage(*row.Image); err != nil {
				return err
			}
		}
		for _, control := range []struct {
			link              BookListLink
			path, identityKey string
		}{
			{row.Modify, IdentityDefinitionsModifyPath, "id"}, {row.Delete, IdentityDefinitionsDeletePath, "id"}, {row.Permission, "", "toid"},
		} {
			paths := []string{}
			if control.path != "" {
				paths = append(paths, control.path)
			}
			if err := identityDefinitionsLink(control.link, view, false, paths...); err != nil {
				return err
			}
			if control.link.URL != "" {
				u, _ := url.Parse(control.link.URL)
				if u.Query().Get(control.identityKey) != row.ID {
					return errors.New("identity definition row navigation changes its definition ID")
				}
			}
		}
	}
	return nil
}

func validateIdentityDefinitionsDelete(form *IdentityDefinitionsDeleteForm, view IdentityDefinitionsView) error {
	if form == nil {
		return errors.New("identity definition delete confirmation is missing")
	}
	query := map[string]string{"id": form.QueryID}
	if form.Page != "" {
		query["page"] = form.Page
	}
	if form.FavTypeID != "" {
		query["favtypeid"] = form.FavTypeID
	}
	if err := identityDefinitionsEndpoint(form.ActionURL, IdentityDefinitionsDeletePath, query); err != nil {
		return err
	}
	action := ""
	for _, field := range form.HiddenFields {
		if field.Name == "action" {
			action = field.Value
		}
	}
	if action != "godel" && action != "godelall" {
		return errors.New("identity definition delete action is unsupported")
	}
	return identityDefinitionsHidden(form.HiddenFields, view, action, nil)
}

func validateIdentityDefinitionsPassword(prompt *IdentityDefinitionsPasswordPrompt, view IdentityDefinitionsView) error {
	if prompt == nil || strings.TrimSpace(prompt.ClientIP) == "" || bookViewText(prompt.ClientIP) != nil {
		return errors.New("identity definition password gate context is missing")
	}
	u, err := accountNavigationURL(prompt.ActionURL, identityDefinitionsPathForPage(view.Page))
	if err != nil || u.Fragment != "" || layoutURLHasLegacyTarget(prompt.ActionURL) {
		return errors.New("identity definition password gate has a nonnative action")
	}
	seen := map[string]bool{}
	for _, field := range prompt.HiddenFields {
		if !nativeHiddenFieldName(field.Name) || field.Name != strings.ToLower(field.Name) || seen[field.Name] || !bookViewContentText(field.Value) {
			return errors.New("identity definition password gate hidden context is invalid")
		}
		seen[field.Name] = true
		switch field.Name {
		case "siteid":
			if field.Value != view.SiteID {
				return errors.New("identity definition gate site mismatch")
			}
		case "classid":
			if field.Value != view.ClassID {
				return errors.New("identity definition gate class mismatch")
			}
		case "csrf":
			if strings.TrimSpace(field.Value) == "" {
				return errors.New("identity definition gate empty CSRF")
			}
		case "action":
			if !bookViewContentChoice(field.Value, "", "mod", "del") {
				return errors.New("identity definition password gate cannot auto-submit a mutation")
			}
		case "backurl":
			if _, err := identityDefinitionsNavigation(field.Value, view.SiteID, false); err != nil {
				return err
			}
		case "id", "page", "favtypeid":
		default:
			return errors.New("identity definition gate cannot reflect credentials or identity controls")
		}
	}
	if !seen["siteid"] || !seen["classid"] {
		return errors.New("identity definition gate hidden context is incomplete")
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return err
	}
	for name, values := range query {
		if len(values) != 1 || !bookViewContentChoice(name, "id", "page", "favtypeid") || !bookViewContentText(values[0]) {
			return errors.New("identity definition password gate query can only preserve original lookup fields")
		}
	}
	return nil
}

func identityDefinitionsInfoValid(page IdentityDefinitionsPage, info string) bool {
	switch page {
	case IdentityDefinitionsListPage:
		return bookViewContentChoice(info, "", "NULL", "ADDOK")
	case IdentityDefinitionsModifyPage:
		return bookViewContentChoice(info, "", "NULL", "MODOK")
	case IdentityDefinitionsDeletePage:
		return bookViewContentChoice(info, "", "OK")
	case IdentityDefinitionsColorPage:
		return info == ""
	}
	return false
}

func ValidateIdentityDefinitionsView(view IdentityDefinitionsView) error {
	return RenderIdentityDefinitions(io.Discard, view)
}

func identityDefinitionsCookieLayout(layout *pageLayout) error {
	// The shared fallback builder emits sid= even after public SID stripping.
	// This cookie-only page removes that empty transport key from its own copy.
	for _, target := range []*string{&layout.HomeURL, &layout.RegisterURL, &layout.SearchURL, &layout.LoginURL, &layout.MyFileURL, &layout.LogoutURL} {
		if *target == "" {
			continue
		}
		u, err := url.Parse(*target)
		if err != nil {
			return err
		}
		query, err := url.ParseQuery(u.RawQuery)
		if err != nil {
			return err
		}
		for key := range query {
			if strings.EqualFold(key, "sid") {
				delete(query, key)
			}
		}
		u.RawQuery = query.Encode()
		*target = u.String()
	}
	return nil
}

func RenderIdentityDefinitions(w io.Writer, view IdentityDefinitionsView) error {
	view.PageContext = ClonePageContext(view.PageContext)
	if !identityDefinitionsNumber(view.SiteID, true) || !identityDefinitionsNumber(view.ClassID, false) || identityDefinitionsPathForPage(view.Page) == "" {
		return errors.New("identity definition native page context is invalid")
	}
	if err := bookViewText(view.INFO, view.ErrorText, view.Message); err != nil {
		return err
	}
	data := identityDefinitionsTemplateData{Labels: identityDefinitionsLabels(view.Lang), PasswordLabels: memberPasswordLabelsFor(view.Lang)}
	switch view.Outcome {
	case IdentityDefinitionsReady:
		if !identityDefinitionsInfoValid(view.Page, view.INFO) || view.PasswordPrompt != nil {
			return errors.New("identity definition INFO or ready password state is inconsistent")
		}
		switch view.Page {
		case IdentityDefinitionsListPage:
			if view.Confirmation != nil {
				return errors.New("identity definition list carries a delete confirmation")
			}
			if err := validateIdentityDefinitionsForm(view.Form, view); err != nil {
				return err
			}
			if err := validateIdentityDefinitionsList(view.List, view); err != nil {
				return err
			}
			data.ListReady = true
		case IdentityDefinitionsModifyPage:
			if view.List != nil || view.Confirmation != nil {
				return errors.New("identity definition modify carries unrelated private state")
			}
			if view.INFO == "MODOK" {
				if view.Form != nil {
					return errors.New("identity definition MODOK cannot redisplay the form")
				}
			} else if err := validateIdentityDefinitionsForm(view.Form, view); err != nil {
				return err
			}
			data.ModifyReady = true
		case IdentityDefinitionsDeletePage:
			if view.Form != nil || view.List != nil {
				return errors.New("identity definition delete carries unrelated private state")
			}
			if view.INFO == "OK" {
				if view.Confirmation != nil {
					return errors.New("identity definition delete OK cannot repeat the confirmation")
				}
			} else if err := validateIdentityDefinitionsDelete(view.Confirmation, view); err != nil {
				return err
			}
			data.DeleteReady = true
		case IdentityDefinitionsColorPage:
			if view.Form != nil || view.List != nil || view.Confirmation != nil {
				return errors.New("identity definition palette carries mutation state")
			}
			data.ColorReady = true
		}
	case IdentityDefinitionsPasswordRequired, IdentityDefinitionsPasswordRejected:
		if view.Page == IdentityDefinitionsColorPage {
			return errors.New("original identity palette has no password form")
		}
		if err := validateIdentityDefinitionsPassword(view.PasswordPrompt, view); err != nil {
			return err
		}
		view.Form, view.List, view.Confirmation, view.CustomLayout = nil, nil, nil, nil
		view.INFO, view.ErrorText = "", ""
		data.PasswordRejected = view.Outcome == IdentityDefinitionsPasswordRejected
	case IdentityDefinitionsDenied, IdentityDefinitionsPending:
		if strings.TrimSpace(view.Message) == "" {
			return errors.New("identity definition unavailable state requires an actual message")
		}
		view.Form, view.List, view.Confirmation, view.PasswordPrompt, view.CustomLayout = nil, nil, nil, nil, nil
		view.INFO, view.ErrorText = "", ""
	default:
		return errors.New("unknown identity definition outcome")
	}
	if data.ListReady || data.ModifyReady {
		if err := identityDefinitionsLink(view.SourceLink, view, true); err != nil {
			return err
		}
	} else if view.SourceLink.URL != "" || view.SourceLink.PendingReason != "" {
		if err := identityDefinitionsLink(view.SourceLink, view, false); err != nil {
			return err
		}
	}
	if len(view.ReturnLinks) == 0 {
		return errors.New("identity definition original return navigation is missing")
	}
	for _, link := range view.ReturnLinks {
		if err := identityDefinitionsLink(link, view, true); err != nil {
			return err
		}
	}
	public, err := bookViewPublicContext(view.PageContext)
	if err != nil {
		return err
	}
	public.Stylesheets = append(public.Stylesheets, IdentityDefinitionsCSSPath+"?v="+IdentityDefinitionsVersion)
	view.PageContext = public
	data.IdentityDefinitionsView = view
	data.Layout, err = newPageLayout(public, data.Labels[string(view.Page)])
	if err != nil {
		return err
	}
	if err := identityDefinitionsCookieLayout(&data.Layout); err != nil {
		return err
	}
	return renderNativeLayout(w, identityDefinitionsTemplate, "identity_definitions.html", view.CustomLayout, nativeLayoutData{Layout: data.Layout, Page: data})
}
