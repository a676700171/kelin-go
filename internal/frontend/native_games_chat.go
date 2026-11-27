package frontend

import (
	"errors"
	"fmt"
	"html/template"
	"io"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
)

var gamesChatPages = []GamesChatPage{GamesChatConversation, GamesChatLocalList, GamesChatGlobalList, GamesChatLocalDelete, GamesChatGlobalDelete}

func gamesChatPath(page GamesChatPage) string { return "/games/chat/" + string(page) + ".html" }

func gamesChatText(values ...string) bool {
	for _, value := range values {
		if !utf8.ValidString(value) || len(value) > 16384 {
			return false
		}
		for _, r := range value {
			if unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' {
				return false
			}
		}
	}
	return true
}

func gamesChatID(value string) bool {
	if value == "" || len(value) > 20 {
		return false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func gamesChatGameID(value string) bool {
	if value == "" || len(value) > 64 {
		return false
	}
	for _, r := range value {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '_') {
			return false
		}
	}
	return true
}

func gamesChatSourceVersion(value string) bool {
	if value == "" || len(value) > 128 || !utf8.ValidString(value) {
		return false
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func gamesChatQuery(v GamesChatView, extra ...string) url.Values {
	q := url.Values{"siteid": {v.SiteID}, "classid": {v.ClassID}}
	for i := 0; i < len(extra); i += 2 {
		q.Set(extra[i], extra[i+1])
	}
	return q
}

func gamesChatURLCheck(raw, path string, expected url.Values) error {
	if !gamesChatText(raw) || strings.ContainsAny(raw, "\r\n\t\\") || layoutURLHasLegacyTarget(raw) {
		return errors.New("invalid games/chat native URL")
	}
	if _, err := NativePageURL(raw); err != nil {
		return err
	}
	u, err := url.Parse(raw)
	if err != nil || u.Path != path || u.RawPath != "" || u.Fragment != "" || u.ForceQuery {
		return errors.New("games/chat native path differs from source role")
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(q) != len(expected) {
		return errors.New("games/chat native query differs from source fields")
	}
	for key, want := range expected {
		got, ok := q[key]
		if !ok || len(got) != 1 || len(want) != 1 || got[0] != want[0] {
			return fmt.Errorf("games/chat native context differs: %s", key)
		}
	}
	return nil
}

func gamesChatControlCheck(c GamesChatControl, path string, query url.Values) error {
	if c.URL == "" {
		if c.Bound || !gamesChatText(c.UnavailableReason) || strings.TrimSpace(c.UnavailableReason) == "" {
			return errors.New("games/chat pending control requires an actual dependency reason")
		}
		return nil
	}
	if !c.Bound || c.UnavailableReason != "" {
		return errors.New("games/chat control requires actual native binding")
	}
	return gamesChatURLCheck(c.URL, path, query)
}

// One decode checks the pre-encoded hidden value. It is neither normalized nor
// rebuilt: HttpUtility encoding casing/spacing and the original actoin survive.
func gamesChatBackURLCheck(encoded, siteID, classID, gameID string) error {
	return gamesChatBackURLVersionCheck(encoded, siteID, classID, gameID, "2")
}

func gamesChatBackURLVersionCheck(encoded, siteID, classID, gameID, version string) error {
	if encoded == "" || !gamesChatText(encoded) || strings.ContainsAny(encoded, "/?&=#\\\r\n\t") {
		return errors.New("games/chat original pre-encoded backurl is required")
	}
	decoded, err := url.QueryUnescape(encoded)
	if err != nil {
		return err
	}
	key := "actoin"
	if version == "1" {
		key = "action"
	}
	return gamesChatURLCheck(decoded, gamesChatPath(GamesChatConversation), url.Values{key: {"class"}, "siteid": {siteID}, "classid": {classID}, "id": {gameID}})
}

type gamesChatLinkSpec struct {
	Path  string
	Query url.Values
}

func gamesChatLinkSpecs(v GamesChatView) map[string]gamesChatLinkSpec {
	s := make(map[string]gamesChatLinkSpec)
	if c := v.Conversation; c != nil {
		s["parent"] = gamesChatLinkSpec{}
		if c.GameID != "" {
			s["parent"] = gamesChatLinkSpec{"/games/" + c.GameID + "/index.html", gamesChatQuery(v, "id", c.GameID, "lpage", c.LPage)}
		}
		// Original lowercase ASPX migrates to the separately sealed directory's
		// exact native registrar ABI. No lowercase alias is invented here.
		s["center"] = gamesChatLinkSpec{"/Games/gamesindex.html", gamesChatQuery(v)}
		if v.Info == "OK" {
			s["success-return"] = gamesChatLinkSpec{}
			if c.GameID != "" {
				s["success-return"] = gamesChatLinkSpec{"/games/" + c.GameID + "/index.html", gamesChatQuery(v, "nid", c.GameID, "lpage", c.LPage)}
			}
		}
		if v.SourceVersion == "1" {
			s["refresh"] = gamesChatLinkSpec{gamesChatPath(v.Page), gamesChatQuery(v, "nid", c.GameID, "lpage", c.LPage, "rnd", c.Random, "sid", v.SID)}
			if c.UserID == "0" {
				backurl, _ := url.QueryUnescape(c.EncodedBackURL)
				s["login"] = gamesChatLinkSpec{LoginPath, url.Values{"siteid": {v.SiteID}, "sid": {v.SID}, "backurl": {backurl}}}
			}
		}
	}
	if l := v.List; l != nil {
		toSiteID, adminPath := v.SiteID, "/games/gamesAdmin.html"
		if v.Page == GamesChatGlobalList {
			toSiteID, adminPath = l.ToSiteID, "/games/gamesAdmin00.html"
		}
		for key, state := range map[string]string{"check-all": "0", "uncheck-all": "1"} {
			s[key] = gamesChatLinkSpec{gamesChatPath(v.Page), gamesChatQuery(v, "action", "gocheckall", "state", state, "tositeid", toSiteID, "page", l.CurrentPage)}
		}
		s["clear"] = gamesChatLinkSpec{gamesChatPath(v.Page), gamesChatQuery(v, "action", "godelall", "tositeid", toSiteID, "page", l.CurrentPage)}
		s["parent"] = gamesChatLinkSpec{adminPath, url.Values{"sid": {v.SID}, "siteid": {v.SiteID}}}
		s["home"] = gamesChatLinkSpec{"/wapindex.html", gamesChatQuery(v, "classid", "0")}
	}
	if d := v.Deletion; d != nil {
		listPage := GamesChatLocalList
		q := gamesChatQuery(v, "page", d.CurrentPage)
		if v.Page == GamesChatGlobalDelete {
			listPage = GamesChatGlobalList
			q.Set("tositeid", d.ToSiteID)
		}
		s["return"] = gamesChatLinkSpec{gamesChatPath(listPage), q}
		if v.Info == "" {
			confirm := gamesChatQuery(v, "action", "godel", "id", d.ID, "page", d.CurrentPage)
			if v.Page == GamesChatGlobalDelete {
				confirm.Set("tositeid", d.ToSiteID)
			}
			s["confirm"] = gamesChatLinkSpec{gamesChatPath(v.Page), confirm}
		}
	}
	return s
}

func gamesChatRich(c *HomepageContent, p PageContext) (template.HTML, error) {
	if c == nil {
		return "", nil
	}
	return renderHomepageContent(c, p)
}

func ValidateGamesChatView(v GamesChatView) error {
	return validateGamesChatView(v, false)
}

// originalSource admits only the transient unconverted whole-source shape.
// It is not a renderable view or backend evidence of conversion completion.
func validateGamesChatView(v GamesChatView, originalSource bool) error {
	if _, err := newPageLayout(v.PageContext, v.Title); err != nil {
		return err
	}
	conversation := v.Page == GamesChatConversation
	versionOK := v.SourceVersion == "2" || conversation && gamesChatSourceVersion(v.SourceVersion)
	if !versionOK || !v.AdmissionConfirmed || !v.DisplayConfirmed || !v.InfoConfirmed || !v.PermissionConfirmed || v.Navigation == nil || !gamesChatID(v.SiteID) || !gamesChatID(v.ClassID) || !gamesChatText(v.Title, v.Info, v.WaitingSeconds, v.SID) || strings.TrimSpace(v.Title) == "" {
		return errors.New("games/chat actual source display/admission/permission context is not confirmed")
	}
	whole := v.ConvertedBody != nil
	if (whole || originalSource) && (!conversation || whole && originalSource || v.Error != nil || v.LinkTop != nil || v.Pagination != nil || v.GetVS != nil) {
		return errors.New("games/chat whole body and source fragments are mutually exclusive")
	}
	if whole {
		if _, err := gamesChatRich(v.ConvertedBody, v.PageContext); err != nil {
			return err
		}
	}
	list := v.Page == GamesChatLocalList || v.Page == GamesChatGlobalList
	deletion := v.Page == GamesChatLocalDelete || v.Page == GamesChatGlobalDelete
	if !conversation && !list && !deletion || conversation != (v.Conversation != nil) || list != (v.List != nil) || deletion != (v.Deletion != nil) {
		return errors.New("games/chat page must carry exactly its source payload")
	}
	if v.Info == "OK" && (conversation || deletion) && !v.MutationCommitted {
		return errors.New("games/chat original success requires an actual backend commit")
	}
	if v.MutationCommitted && !list && v.Info != "OK" {
		return errors.New("games/chat commit differs from original INFO")
	}
	if deletion && (v.Error != nil || v.LinkTop != nil || v.Pagination != nil) || conversation && (v.LinkTop != nil || v.SourceVersion != "1" && v.GetVS != nil) || v.Page == GamesChatLocalList && v.GetVS != nil || v.Page == GamesChatGlobalDelete && v.GetVS != nil {
		return errors.New("games/chat content supplied in a slot absent from this original page")
	}
	for _, c := range []*HomepageContent{v.Error, v.LinkTop, v.Pagination, v.GetVS} {
		if _, err := gamesChatRich(c, v.PageContext); err != nil {
			return err
		}
	}
	if c := v.Conversation; c != nil {
		if (c.GameID != "" && !gamesChatGameID(c.GameID)) || !gamesChatText(c.GameName, c.LPage) || c.ListNull && len(c.Rows) != 0 {
			return errors.New("invalid games/chat original conversation state")
		}
		if !gamesChatText(c.Position, c.Random, c.UserID) || v.SourceVersion == "1" && (c.Random == "" || !gamesChatID(c.UserID)) {
			return errors.New("games/chat Source1 actual display context is incomplete")
		}
		if err := gamesChatBackURLVersionCheck(c.EncodedBackURL, v.SiteID, v.ClassID, c.GameID, v.SourceVersion); err != nil {
			return err
		}
		if err := gamesChatControlCheck(c.Form, gamesChatPath(v.Page), nil); err != nil {
			return err
		}
		for _, row := range c.Rows {
			if !gamesChatID(row.ID) || !gamesChatID(row.UserID) || row.GameID != "" && !gamesChatGameID(row.GameID) || !gamesChatText(row.GameName, row.Time) ||
				(whole || originalSource) && (row.Nickname != nil || row.Content != nil) || !whole && !originalSource && (row.Nickname == nil || row.Content == nil) {
				return errors.New("games/chat conversation row differs from its complete-body or fragment mode")
			}
			gamePath := ""
			if row.GameID != "" {
				gamePath = "/games/" + row.GameID + "/index.html"
			}
			if err := gamesChatControlCheck(row.Game, gamePath, gamesChatQuery(v)); err != nil {
				return err
			}
			// Book_Re profile carries id and empty backurl, but no classid.
			if err := gamesChatControlCheck(row.User, "/bbs/userinfo.html", url.Values{"siteid": {v.SiteID}, "touserid": {row.UserID}, "id": {row.ID}, "backurl": {""}}); err != nil {
				return err
			}
			for _, rich := range []*HomepageContent{row.Nickname, row.Content} {
				if _, err := gamesChatRich(rich, v.PageContext); err != nil {
					return err
				}
			}
		}
	}
	if l := v.List; l != nil {
		if l.ClassName == nil || !gamesChatText(l.Key, l.GameName, l.ToSiteID, l.IsCheck, l.CurrentPage) || l.ListNull && len(l.Rows) != 0 {
			return errors.New("games/chat actual admin-list state is incomplete")
		}
		if v.Page == GamesChatLocalList && (l.ToSiteID != "" || l.IsCheck != "") {
			return errors.New("local games/chat search has no source tositeid/ischeck fields")
		}
		if _, err := gamesChatRich(l.ClassName, v.PageContext); err != nil {
			return err
		}
		if err := gamesChatControlCheck(l.Form, gamesChatPath(v.Page), nil); err != nil {
			return err
		}
		for _, row := range l.Rows {
			if !gamesChatID(row.ID) || !gamesChatID(row.UserID) || !gamesChatText(row.SiteID, row.GameName, row.Time, row.Ordinal, row.IsCheck) || row.Nickname == nil || row.Content == nil {
				return errors.New("games/chat actual admin row is incomplete")
			}
			toSiteID, deletePage, state := v.SiteID, GamesChatLocalDelete, "1"
			if v.Page == GamesChatGlobalList {
				toSiteID, deletePage = l.ToSiteID, GamesChatGlobalDelete
			}
			if row.IsCheck == "1" {
				state = "0"
			}
			if err := gamesChatControlCheck(row.Review, gamesChatPath(v.Page), gamesChatQuery(v, "action", "gocheck", "id", row.ID, "state", state, "tositeid", toSiteID, "page", l.CurrentPage)); err != nil {
				return err
			}
			// Both source row-delete links omit tositeid. The global confirmation
			// later uses a separately backend-resolved scope, never row.SiteID.
			if err := gamesChatControlCheck(row.Delete, gamesChatPath(deletePage), gamesChatQuery(v, "action", "go", "id", row.ID, "page", l.CurrentPage)); err != nil {
				return err
			}
			for _, rich := range []*HomepageContent{row.Nickname, row.Content} {
				if _, err := gamesChatRich(rich, v.PageContext); err != nil {
					return err
				}
			}
		}
	}
	if d := v.Deletion; d != nil {
		if !gamesChatText(d.ID, d.ToSiteID, d.CurrentPage) || v.Page == GamesChatLocalDelete && d.ToSiteID != "" {
			return errors.New("invalid games/chat original deletion context")
		}
		if d.InfoContent != nil && (v.Info == "" || v.Info == "OK") {
			return errors.New("games/chat non-OK INFO fragment supplied for another source branch")
		}
		if _, err := gamesChatRich(d.InfoContent, v.PageContext); err != nil {
			return err
		}
	}
	specs := gamesChatLinkSpecs(v)
	if len(v.Links) != len(specs) {
		return errors.New("games/chat original control set is incomplete or expanded")
	}
	for key, spec := range specs {
		c, ok := v.Links[key]
		if !ok {
			return fmt.Errorf("games/chat original control missing: %s", key)
		}
		if err := gamesChatControlCheck(c, spec.Path, spec.Query); err != nil {
			return err
		}
	}
	return nil
}

type gamesChatDisplayControl struct {
	Control      GamesChatControl
	Label, Class string
}

func gamesChatLink(links map[string]GamesChatControl, key, label string) (gamesChatDisplayControl, error) {
	c, ok := links[key]
	if !ok {
		return gamesChatDisplayControl{}, fmt.Errorf("games/chat original control missing: %s", key)
	}
	return gamesChatDisplayControl{Control: c, Label: label}, nil
}

func gamesChatLang(lang, simplified, traditional, english string) string {
	if lang == "0" {
		return simplified
	}
	if lang == "1" {
		return traditional
	}
	return english
}

var gamesChatTemplate = template.Must(template.New("games_chat_pages.html").Funcs(template.FuncMap{
	"gcLink": gamesChatLink,
}).ParseFS(files, "templates/layout.html", "templates/games_chat_pages.html"))

type gamesChatRenderedRow struct {
	GamesChatRow
	Class                                   string
	GameNameHTML, NicknameHTML, ContentHTML template.HTML
}

type gamesChatRenderedAdminRow struct {
	GamesChatAdminRow
	Class, Mark, ReviewLabel  string
	NicknameHTML, ContentHTML template.HTML
}

type gamesChatRenderData struct {
	GamesChatView
	Layout                                                                     pageLayout
	Global                                                                     bool
	Subtitle, Success, Null, Confirm, ReturnList, Search                       string
	ParentLabel                                                                string
	TextSource                                                                 bool
	InputName                                                                  string
	ParentGameNameHTML, ConvertedBodyHTML                                      template.HTML
	ErrorHTML, LinkTopHTML, PaginationHTML, GetVSHTML, ClassNameHTML, InfoHTML template.HTML
	Rows                                                                       []gamesChatRenderedRow
	AdminRows                                                                  []gamesChatRenderedAdminRow
}

func RenderGamesChatPage(w io.Writer, view GamesChatView) error {
	v := view
	v.PageContext = ClonePageContext(view.PageContext)
	if err := ValidateGamesChatView(v); err != nil {
		return err
	}
	layout, err := newPageLayout(v.PageContext, v.Title)
	if err != nil {
		return err
	}
	d := gamesChatRenderData{GamesChatView: v, Layout: layout, Global: v.Page == GamesChatGlobalList || v.Page == GamesChatGlobalDelete,
		Subtitle:   gamesChatLang(v.Lang, "\u5220\u9664\u64cd\u4f5c", "\u522a\u9664\u64cd\u4f5c", "delete"),
		Confirm:    gamesChatLang(v.Lang, "\u786e\u5b9a\u8981\u5220\u9664\u6b64\u6761\u8bb0\u5f55\u5417\uff1f\u662f\uff01", "\u78ba\u5b9a\u8981\u522a\u9664\u6b64\u689d\u8a18\u9304\u55ce\uff1f\u662f\uff01", "Are you sure? YES"),
		Success:    gamesChatLang(v.Lang, "\u5220\u9664\u6210\u529f\uff01", "\u522a\u9664\u6210\u529f\uff01", "Deleted successfully!"),
		ReturnList: gamesChatLang(v.Lang, "\u8fd4\u56de\u5217\u8868", "\u8fd4\u56de\u5217\u8868", "Back to list"),
		Search:     gamesChatLang(v.Lang, "\u641c\u7d22", "\u641c\u7d22", "Search")}
	if v.ConvertedBody != nil {
		d.ConvertedBodyHTML, err = gamesChatRich(v.ConvertedBody, v.PageContext)
		if err != nil {
			return err
		}
		return renderNativeLayout(w, gamesChatTemplate, "games_chat_pages.html", nil, nativeLayoutData{Layout: layout, Page: d})
	}
	for _, slot := range []struct {
		Source *HomepageContent
		Target *template.HTML
	}{{v.Error, &d.ErrorHTML}, {v.LinkTop, &d.LinkTopHTML}, {v.Pagination, &d.PaginationHTML}, {v.GetVS, &d.GetVSHTML}} {
		*slot.Target, err = gamesChatRich(slot.Source, v.PageContext)
		if err != nil {
			return err
		}
	}
	if c := v.Conversation; c != nil {
		gamesChatConversationLabels(&d)
		for i, row := range c.Rows {
			r := gamesChatRenderedRow{GamesChatRow: row, Class: "line1"}
			if i%2 != 0 {
				r.Class = "line2"
			}
			r.GameNameHTML = template.HTML(template.HTMLEscapeString(row.GameName))
			r.NicknameHTML, err = gamesChatRich(row.Nickname, v.PageContext)
			if err != nil {
				return err
			}
			r.ContentHTML, err = gamesChatRich(row.Content, v.PageContext)
			if err != nil {
				return err
			}
			d.Rows = append(d.Rows, r)
		}
	}
	if l := v.List; l != nil {
		d.ClassNameHTML, err = gamesChatRich(l.ClassName, v.PageContext)
		if err != nil {
			return err
		}
		for i, row := range l.Rows {
			r := gamesChatRenderedAdminRow{GamesChatAdminRow: row, Class: "line1", Mark: "\u221a", ReviewLabel: "\u53d6\u5ba1"}
			if i%2 != 0 {
				r.Class = "line2"
			}
			if row.IsCheck == "1" {
				r.Mark, r.ReviewLabel = "\u00d7", "\u5ba1\u6838"
			}
			r.NicknameHTML, err = gamesChatRich(row.Nickname, v.PageContext)
			if err != nil {
				return err
			}
			r.ContentHTML, err = gamesChatRich(row.Content, v.PageContext)
			if err != nil {
				return err
			}
			d.AdminRows = append(d.AdminRows, r)
		}
	}
	if v.Deletion != nil {
		d.InfoHTML, err = gamesChatRich(v.Deletion.InfoContent, v.PageContext)
		if err != nil {
			return err
		}
	}
	return renderNativeLayout(w, gamesChatTemplate, "games_chat_pages.html", nil, nativeLayoutData{Layout: layout, Page: d})
}

func gamesChatConversationLabels(d *gamesChatRenderData) {
	c := d.Conversation
	d.TextSource = d.SourceVersion == "1"
	d.InputName = "con" + c.Random + "tent"
	d.Subtitle = gamesChatLang(d.Lang, "\u67e5\u770b\u56de\u590d", "\u67e5\u770b\u56de\u8907", "View Reply")
	d.Success = gamesChatLang(d.Lang, "\u53d1\u8868\u6210\u529f\uff01", "\u53d1\u8868\u6210\u529f\uff01", "Successfully add")
	d.Null = gamesChatLang(d.Lang, "\u5185\u5bb9\u4e0d\u80fd\u4e3a\u7a7a\uff01", "\u5167\u5bb9\u4e0d\u80fd\u7232\u7a7a\uff01", "The content can not be empty!")
	d.ParentLabel = "\u8fd4\u56de" + c.GameName + "\u6e38\u620f"
	d.ParentGameNameHTML = template.HTML(template.HTMLEscapeString(c.GameName))
}
