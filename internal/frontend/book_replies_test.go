package frontend

import (
	"bytes"
	stdhtml "html"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

func TestBookRepliesRendererAcceptsRealHighPagesAndTopOnlyRows(t *testing.T) {
	view := bookRepliesTemplateFixture()
	view.Size, view.Page, view.Pages, view.Total = 130, 5000, 5000, 650000
	view.StoredReplyCount, view.CountMessage, view.PageSummary = "650000", "", "Provider page 5000 / 5000"
	view.PageLinks = nil
	view.Rows[0].Pinned = false
	view.Rows[0].Floor = "0"
	view.Rows[1].Floor = "-2"
	output := renderBookRepliesTemplateFixture(t, view)
	if !strings.Contains(output, "Provider page 5000 / 5000") || !strings.Contains(output, ">-2</span>") {
		t.Fatal("provider high page or nonpositive floor was changed")
	}
	view = bookRepliesTemplateFixture()
	row := view.Rows[0]
	view.Rows = nil
	for i := 0; i < 150; i++ {
		copy := row
		copy.ID, copy.Floor, copy.Pinned = strconv.Itoa(10000+i), "Provider top", true
		view.Rows = append(view.Rows, copy)
	}
	view.Page, view.Pages, view.Total, view.StoredReplyCount = 1, 0, 0, "0"
	view.CountMessage, view.PageSummary = "", "Provider top-only result"
	view.PageLinks, view.PageJump = nil, nil
	output = renderBookRepliesTemplateFixture(t, view)
	if strings.Count(output, `data-reply-id="`) != 150 {
		t.Fatal("top-only rows were clipped to a detail, twelve-row, or repository limit")
	}
}

func TestBookRepliesRendererCountStateAndAnonymousFilter(t *testing.T) {
	view := bookRepliesTemplateFixture()
	view.FilterAuthorID, view.FilterAuthorLabel = "0", "Anonymous reply author"
	view.PageJump.Hidden["mainuserid"] = "0"
	view.PageLinks[0].URL += "&mainuserid=0"
	output := renderBookRepliesTemplateFixture(t, view)
	if !strings.Contains(output, `data-filter-author-id="0"`) {
		t.Fatal("real anonymous author filter was lost")
	}
	view.StoredReplyCount, view.CountMessage = "-1", "Provider stored count is invalid; using real COUNT"
	if err := ValidateBookRepliesView(view); err != nil {
		t.Fatal("explicit abnormal stored count must not be silently replaced:", err)
	}
	for _, change := range []func(*BookRepliesView){
		func(v *BookRepliesView) { v.CountMessage = "" },
		func(v *BookRepliesView) { v.Pages = 3 },
		func(v *BookRepliesView) { v.State, v.Rows, v.ReplyMessage = BookViewRepliesEmpty, nil, "No records" },
		func(v *BookRepliesView) { v.FilterAuthorLabel = "" },
		func(v *BookRepliesView) { v.Outcome, v.Message = BookViewConfirm, "Unsupported confirmation" },
		func(v *BookRepliesView) { v.OriginalQueryURL = "" },
		func(v *BookRepliesView) { v.OriginalQueryURL += "&siteid=1000" },
	} {
		invalid := CloneBookRepliesView(view)
		change(&invalid)
		var output bytes.Buffer
		if err := RenderBookReplies(&output, invalid); err == nil || output.Len() != 0 {
			t.Fatal("ambiguous count/filter/state was admitted or partially rendered")
		}
	}
	view = bookRepliesTemplateFixture()
	view.State, view.Rows, view.ReplyMessage = BookViewRepliesPending, nil, "Provider read is pending"
	if err := ValidateBookRepliesView(view); err != nil {
		t.Fatal("pending provider may retain known COUNT:", err)
	}
}

func TestBookRepliesRendererTypedReadAndReturnTargets(t *testing.T) {
	original := "/bbs/book_list.html?action=search&siteid=1000&classid=9&type=title&key=" + url.QueryEscape("search-key.aspx & topic#1") + "&page=3"
	read := BookRepliesPath + "?action=class&siteid=1000&classid=9&id=101&page=2&lpage=3&ot=0&mainuserid=0&return=" + url.QueryEscape(original)
	if !bookRepliesReadURL(read, "1000", "101") || !bookRepliesReturnURL(original, "1000", "101") {
		t.Fatal("literal search data was mistaken for a legacy target")
	}
	for _, value := range []string{
		read + "&sid=secret", read + "&SID=secret", read + "&csrf=x", read + "&reply=x", read + "&content=x", read + "&mainuserid=42",
		strings.Replace(read, "id=101", "id=102", 1), strings.Replace(read, "siteid=1000", "siteid=1001", 1),
		strings.Replace(read, "action=class", "action=add", 1), strings.Replace(read, "mainuserid=0", "mainuserid=-01", 1),
		strings.Replace(read, "page=2", "page=0", 1), strings.Replace(read, "ot=0", "ot=legacy.aspx", 1),
		"https://example.test" + read, "//example.test" + read, read + "#fragment",
		BookRepliesPath + "?siteid=1000&id=101&return=" + url.QueryEscape("/bbs/view.html?siteid=1000&id=101"),
	} {
		if bookRepliesReadURL(value, "1000", "101") {
			t.Fatalf("unsafe typed read target accepted: %s", value)
		}
	}
	for _, value := range []string{
		original + "&sid=secret", strings.Replace(original, "siteid=1000", "siteid=1001", 1),
		"/bbs/view.html?siteid=1000&id=102", "/bbs/view.html?siteid=1000&id=101&action=add", "/logout.html?siteid=1000",
	} {
		if bookRepliesReturnURL(value, "1000", "101") {
			t.Fatalf("unsafe typed return accepted: %s", value)
		}
	}
}

func TestBookRepliesRendererCanonicalSignedAuthorFilter(t *testing.T) {
	setFilter := func(value, filter string) string {
		u, _ := url.Parse(value)
		query, _ := url.ParseQuery(u.RawQuery)
		query.Set("mainuserid", filter)
		u.RawQuery = query.Encode()
		return u.String()
	}
	for _, filter := range []string{"-9223372036854775808", "-1", "0", "42", "9223372036854775807"} {
		if !bookRepliesAuthorFilter(filter) {
			t.Fatalf("canonical signed Int64 filter rejected: %q", filter)
		}
		view := bookRepliesTemplateFixture()
		view.FilterAuthorID, view.FilterAuthorLabel = filter, "Provider author filter"
		view.PageJump.Hidden["mainuserid"] = filter
		view.PageLinks[0].URL = setFilter(view.PageLinks[0].URL, filter)
		view.TopToolbar[1].URL = setFilter(view.TopToolbar[1].URL, filter)
		if !bookRepliesReadURL(view.PageLinks[0].URL, view.SiteID, view.PostID) {
			t.Fatal("canonical signed read query rejected")
		}
		output := renderBookRepliesTemplateFixture(t, view)
		if !strings.Contains(output, `data-filter-author-id="`+filter+`"`) || !strings.Contains(output, `name="mainuserid" value="`+filter+`"`) || view.Rows[0].Author.ID != "42" {
			t.Fatal("signed filter was lost, rewritten or treated as a reply actor")
		}
	}
	for _, filter := range []string{"", "+1", "-0", "01", "-01", "+-1", "-+1", "--1", " 1", "1 ", "1.0", "1e2", "9223372036854775808", "-9223372036854775809", "-1&sid=private", "-1&mainuserid=42"} {
		if bookRepliesAuthorFilter(filter) {
			t.Fatalf("noncanonical or injected author filter accepted: %q", filter)
		}
		for _, target := range []string{"view", "read", "hidden"} {
			view := bookRepliesTemplateFixture()
			switch target {
			case "view":
				view.FilterAuthorID, view.FilterAuthorLabel = filter, "Provider author filter"
			case "read":
				view.TopToolbar[1].URL = setFilter(view.TopToolbar[1].URL, filter)
			case "hidden":
				view.PageJump.Hidden["mainuserid"] = filter
			}
			var output bytes.Buffer
			if err := RenderBookReplies(&output, view); err == nil || output.Len() != 0 {
				t.Fatalf("invalid %s author filter %q admitted or partially rendered", target, filter)
			}
		}
	}
	view := bookRepliesTemplateFixture()
	read := setFilter(view.TopToolbar[1].URL, "-1")
	for _, value := range []string{read + "&mainuserid=42", read + "&sid=private", strings.Replace(read, "siteid=1000", "siteid=-1", 1), strings.Replace(read, "id=101", "id=-1", 1), strings.Replace(read, "classid=9", "classid=-1", 1), strings.Replace(read, "page=1", "page=-1", 1), read + "&getTotal=-1"} {
		if bookRepliesReadURL(value, view.SiteID, view.PostID) {
			t.Fatal("signed filter loosened another identity/count/page domain or query multiplicity")
		}
	}
}

func TestBookRepliesRendererPaginationAndGetJumpFailClosed(t *testing.T) {
	changeQuery := func(value, key, replacement string) string {
		u, _ := url.Parse(value)
		query, _ := url.ParseQuery(u.RawQuery)
		if replacement == "" {
			query.Del(key)
		} else {
			query.Set(key, replacement)
		}
		u.RawQuery = query.Encode()
		return u.String()
	}
	for name, change := range map[string]func(*BookRepliesView){
		"wrong next": func(v *BookRepliesView) {
			v.PageLinks[0].URL = strings.Replace(v.PageLinks[0].URL, "page=2", "page=1", 1)
		},
		"wrong sort":            func(v *BookRepliesView) { v.PageLinks[0].URL = strings.Replace(v.PageLinks[0].URL, "ot=0", "ot=1", 1) },
		"wrong filter":          func(v *BookRepliesView) { v.PageLinks[0].URL += "&mainuserid=0" },
		"offsite jump":          func(v *BookRepliesView) { v.PageJump.ActionURL = "https://example.test/bbs/book_re.html" },
		"query action jump":     func(v *BookRepliesView) { v.PageJump.ActionURL += "?siteid=1000" },
		"hidden page":           func(v *BookRepliesView) { v.PageJump.Hidden["page"] = "1" },
		"hidden SID":            func(v *BookRepliesView) { v.PageJump.Hidden["sid"] = "private" },
		"hidden write":          func(v *BookRepliesView) { v.PageJump.Hidden["content"] = "reply" },
		"hidden identity":       func(v *BookRepliesView) { v.PageJump.Hidden["id"] = "102" },
		"hidden duplicate case": func(v *BookRepliesView) { v.PageJump.Hidden["SiteID"] = "1000" },
		"read missing return": func(v *BookRepliesView) {
			v.TopToolbar[0].URL = changeQuery(v.TopToolbar[0].URL, "return", "")
		},
		"read different original": func(v *BookRepliesView) {
			v.TopToolbar[0].URL = changeQuery(v.TopToolbar[0].URL, "return", changeQuery(v.OriginalQueryURL, "key", "different query"))
		},
		"pagination missing return": func(v *BookRepliesView) {
			v.PageLinks[0].URL = changeQuery(v.PageLinks[0].URL, "return", "")
		},
		"pagination different original": func(v *BookRepliesView) {
			v.PageLinks[0].URL = changeQuery(v.PageLinks[0].URL, "return", changeQuery(v.OriginalQueryURL, "key", "different query"))
		},
		"pagination missing lpage": func(v *BookRepliesView) {
			v.PageLinks[0].URL = changeQuery(v.PageLinks[0].URL, "lpage", "")
		},
		"pagination wrong lpage": func(v *BookRepliesView) {
			v.PageLinks[0].URL = changeQuery(v.PageLinks[0].URL, "lpage", "2")
		},
		"hidden missing return": func(v *BookRepliesView) { delete(v.PageJump.Hidden, "return") },
		"hidden different original": func(v *BookRepliesView) {
			v.PageJump.Hidden["return"] = changeQuery(v.OriginalQueryURL, "key", "different query")
		},
		"hidden missing lpage": func(v *BookRepliesView) { delete(v.PageJump.Hidden, "lpage") },
		"hidden wrong lpage":   func(v *BookRepliesView) { v.PageJump.Hidden["lpage"] = "2" },
		"topic missing return": func(v *BookRepliesView) {
			v.ReturnLinks[0].URL = changeQuery(v.ReturnLinks[0].URL, "return", "")
		},
		"topic wrong lpage": func(v *BookRepliesView) {
			v.ReturnLinks[0].URL = changeQuery(v.ReturnLinks[0].URL, "lpage", "2")
		},
		"direct list different original": func(v *BookRepliesView) {
			v.ReturnLinks[1].URL = changeQuery(v.ReturnLinks[1].URL, "key", "different query")
		},
	} {
		t.Run(name, func(t *testing.T) {
			view := bookRepliesTemplateFixture()
			change(&view)
			var output bytes.Buffer
			if err := RenderBookReplies(&output, view); err == nil || output.Len() != 0 {
				t.Fatal("invalid read navigation emitted a partial page")
			}
		})
	}
}

func TestBookRepliesRendererDenialStripsPoisonWithoutMutatingSource(t *testing.T) {
	view := bookRepliesTemplateFixture()
	view.Outcome, view.Message, view.SID = BookViewDenied, "Safe common denial", "PRIVATE-SID"
	view.PostTitle, view.ClassName = "PRIVATE-TITLE", "PRIVATE-CLASS"
	view.Rows[0].Content.HTML = "<script>PRIVATE-CONTENT</script>"
	view.TopAd.Template = "<script>PRIVATE-FRAGMENT</script>"
	view.CustomLayout = &NativePageLayout{Template: "INVALID PRIVATE CUSTOM"}
	view.PageJump.Hidden["content"] = "PRIVATE-WRITE"
	view.Navigation = &NativeAccountNavigation{State: NativeAccountMember, LoginURL: "/waplogin.html?siteid=1000", MyFileURL: "/myfile.html?siteid=1000&sid=PRIVATE-SID", LogoutURL: LogoutPath + "?siteid=1000&sid=PRIVATE-SID", RegistrationPendingReason: "Registration pending"}
	output := renderBookRepliesTemplateFixture(t, view)
	if strings.Contains(output, "PRIVATE") || !strings.Contains(output, "Safe common denial") || !strings.Contains(output, `data-post-id=""`) {
		t.Fatal("denial reflected a private row, field, form or SID")
	}
	if view.SID != "PRIVATE-SID" || view.Rows[0].Content.HTML != "<script>PRIVATE-CONTENT</script>" || view.CustomLayout == nil || !strings.Contains(view.Navigation.LogoutURL, "PRIVATE-SID") {
		t.Fatal("rendering mutated the caller-owned snapshot")
	}
}

func TestBookRepliesRendererRowsAndFragmentsAreAtomic(t *testing.T) {
	for name, change := range map[string]func(*BookRepliesView){
		"duplicate row":         func(v *BookRepliesView) { v.Rows[1].ID = v.Rows[0].ID },
		"missing content":       func(v *BookRepliesView) { v.Rows[6].Content = nil },
		"unsafe final row":      func(v *BookRepliesView) { v.Rows[6].Content.HTML = "<p onclick=\"bad()\">bad</p>" },
		"protected row control": func(v *BookRepliesView) { v.Rows[6].Content.HTML = `<p id="book-replies-page">Bad</p>` },
		"later page pin":        func(v *BookRepliesView) { v.Page, v.PageLinks = 2, nil },
		"author write": func(v *BookRepliesView) {
			v.Rows[6].Author.Links = []BookListLink{{Key: "write", Label: "Bad", URL: "/bbs/book_re.html?siteid=1000&id=101&action=add"}}
		},
		"unsafe tail":    func(v *BookRepliesView) { v.FooterNote.Template = "<script>bad()</script>" },
		"protected slot": func(v *BookRepliesView) { v.TopAd.Template = `<p id="book-replies-title">Bad</p>` },
		"missing down return": func(v *BookRepliesView) {
			v.ReturnLinks = nil
			v.DownNavigation = &BookListFragment{Template: "<p>No real return</p>"}
		},
		"duplicate return": func(v *BookRepliesView) { v.DownNavigation = &BookListFragment{Template: "<p>Down</p>"} },
		"down changes original": func(v *BookRepliesView) {
			v.DownNavigation = &BookListFragment{
				Template: `<p><a href="{{index .Values "query"}}">Original</a> <a href="{{index .Values "other"}}">Different</a></p>`,
				Values: map[string]string{
					"query": v.OriginalQueryURL,
					"other": strings.Replace(v.OriginalQueryURL, "key=test", "key=other", 1),
				},
			}
			v.ReturnLinks = nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			view := bookRepliesTemplateFixture()
			change(&view)
			var output bytes.Buffer
			if err := RenderBookReplies(&output, view); err == nil || output.Len() != 0 {
				t.Fatal("unsafe final data or tail partially rendered")
			}
		})
	}
}

func TestBookRepliesRendererDeepClone(t *testing.T) {
	view := bookRepliesTemplateFixture()
	view.Rows[0].Author.Fields[0].Text = ""
	view.Rows[0].Author.Fields[0].Link = &BookListLink{Key: "field", Label: "Field", PendingReason: "Pending"}
	view.TopAd.Values = map[string]string{"test": "original"}
	view.Stylesheets = []string{"/Template/default/main.css"}
	view.CustomLayout = &NativePageLayout{Template: "original"}
	clone := CloneBookRepliesView(view)
	clone.Rows[0].Author.Nickname = "changed"
	clone.Rows[0].Author.Avatar.URL = "/changed.gif"
	clone.Rows[0].Author.Icons[0].Alt = "changed"
	clone.Rows[0].Author.Fields[0].Link.Label = "changed"
	clone.Rows[0].Author.Links[0].Label = "changed"
	clone.Rows[0].Attachments.Label = "changed"
	clone.Rows[0].Actions[0].Label = "changed"
	clone.Rows[0].Content.HTML = "changed"
	clone.PageJump.Hidden["id"] = "changed"
	clone.TopToolbar[0].Label = "changed"
	clone.PageLinks[0].Label = "changed"
	clone.ReturnLinks[0].Label = "changed"
	clone.TopAd.Values["test"] = "changed"
	clone.Stylesheets[0] = "changed"
	clone.CustomLayout.Template = "changed"
	if view.Rows[0].Author.Nickname == "changed" || view.Rows[0].Author.Avatar.URL == "/changed.gif" || view.Rows[0].Author.Icons[0].Alt == "changed" || view.Rows[0].Author.Fields[0].Link.Label == "changed" || view.Rows[0].Author.Links[0].Label == "changed" || view.Rows[0].Attachments.Label == "changed" || view.Rows[0].Actions[0].Label == "changed" || view.Rows[0].Content.HTML == "changed" || view.PageJump.Hidden["id"] == "changed" || view.TopToolbar[0].Label == "changed" || view.PageLinks[0].Label == "changed" || view.ReturnLinks[0].Label == "changed" || view.TopAd.Values["test"] == "changed" || view.Stylesheets[0] == "changed" || view.CustomLayout.Template == "changed" {
		t.Fatal("clone retained a caller-owned mutable alias")
	}
}

func TestBookRepliesRendererAnonymousRowAndSignedFilterAreIndependent(t *testing.T) {
	view := bookRepliesTemplateFixture()
	view.FilterAuthorID, view.FilterAuthorLabel = "-1", "Provider signed lookup"
	view.PageJump.Hidden["mainuserid"] = "-1"
	u, _ := url.Parse(view.PageLinks[0].URL)
	query := u.Query()
	query.Set("mainuserid", "-1")
	u.RawQuery = query.Encode()
	view.PageLinks[0].URL = u.String()
	view.Rows[0].Author.ID, view.Rows[0].Author.Nickname = "0", "Provider anonymous author"
	view.Rows[0].Floor, view.Rows[1].Floor = "-2", "0"
	output := renderBookRepliesTemplateFixture(t, view)
	for _, marker := range []string{`data-author-id="0"`, `data-filter-author-id="-1"`, `name="mainuserid" value="-1"`, `>-2</span>`, `>0</span>`} {
		if !strings.Contains(output, marker) {
			t.Fatalf("provider anonymous row, signed lookup or floor lost at %q", marker)
		}
	}
	if strings.Contains(output, `data-author-id="-1"`) || view.Rows[0].Author.ID != "0" || view.Rows[0].Floor != "-2" || view.FilterAuthorID != "-1" {
		t.Fatal("signed filter became a row actor or changed the provider snapshot")
	}
}

func TestBookRepliesRendererFragmentsRejectUnconsumedOrRepairedSource(t *testing.T) {
	for name, source := range map[string]string{
		"unfinished final token": `<p>Tail</p><img src="/unfinished`,
		"duplicate attributes":   `<p title="first" title="second">Tail</p>`,
		"implicit paragraph":     `<p>Tail<div>Relocated block</div></p>`,
		"nested anchors":         `<a href="/help.html">Outer<a href="/other.html">Inner</a></a>`,
	} {
		t.Run(name, func(t *testing.T) {
			view := bookRepliesTemplateFixture()
			view.FooterNote = &BookListFragment{Template: source}
			var output bytes.Buffer
			if err := RenderBookReplies(&output, view); err == nil || output.Len() != 0 {
				t.Fatal("raw invalid final fragment was repaired, dropped or partially rendered")
			}
			if view.FooterNote.Template != source {
				t.Fatal("fragment validation mutated the provider definition")
			}
		})
	}
}

func TestBookRepliesRendererFragmentWhitespaceAndTypedReturns(t *testing.T) {
	view := bookRepliesTemplateFixture()
	plain := " \n\t<p>Provider &amp; text</p>\n \t"
	value, err := renderBookRepliesFragment(&BookListFragment{Template: plain}, view, false)
	if err != nil || string(value) != plain {
		t.Fatal("safe leading/trailing whitespace or text was lost", err)
	}
	view.OriginalQueryURL = "/bbs/book_list.html?action=search&siteid=1000&classid=9&type=title&key=" + url.QueryEscape("literal.aspx & # + 50% / %26") + "&page=3&getTotal=20"
	view.SID = "PRIVATE-DOWN-SID"
	fragment := &BookListFragment{
		Template: " \n\t<p>{{.Context.SID}}<a href=\"{{index .Values \"query\"}}\">Provider typed return</a></p>\n \t",
		Values:   map[string]string{"query": view.OriginalQueryURL},
	}
	value, err = renderBookRepliesFragment(fragment, view, true)
	output := string(value)
	if err != nil || !strings.HasPrefix(output, " \n\t") || !strings.HasSuffix(output, "\n \t") ||
		!strings.Contains(stdhtml.UnescapeString(output), view.OriginalQueryURL) ||
		strings.Contains(output, "typed-fragment-slot=") || strings.Contains(output, "PRIVATE-DOWN-SID") {
		t.Fatal("typed original query, whitespace or public down context changed", err)
	}
}

// The typed BookReplies return branch in custom_layout.go is an integration
// prerequisite. This test deliberately fails until that single seam is wired.
func TestBookRepliesRendererLiteralSearchReturnDefaultAndCustom(t *testing.T) {
	for _, custom := range []bool{false, true} {
		view := bookRepliesTemplateFixture()
		key := "\u4e2d\u6587 search-key.aspx & topic#1 + 50% / %26"
		original := "/bbs/book_list.html?key=" + url.QueryEscape(key) + "&action=search&siteid=1000&classid=9&type=title&getTotal=20"
		if !custom {
			original += "&page=3"
		}
		_, listPage, valid := bookRepliesOriginalQuery(original, view.SiteID)
		if !valid {
			t.Fatal("typed original reserved search data rejected")
		}
		normalized, _, _ := bookRepliesOriginalQuery(original, view.SiteID)
		normalizedURL, _ := url.Parse(normalized)
		normalizedQuery, _ := url.ParseQuery(normalizedURL.RawQuery)
		if normalizedQuery.Get("key") != key || normalizedQuery.Get("action") != "search" || len(normalizedQuery["key"]) != 1 {
			t.Fatal("reserved characters became query fields or were decoded twice")
		}
		old := view.PageJump.Hidden["return"]
		for _, links := range []*[]BookListLink{&view.TopToolbar, &view.PageLinks, &view.ReturnLinks} {
			for i := range *links {
				(*links)[i].URL = strings.ReplaceAll((*links)[i].URL, url.QueryEscape(old), url.QueryEscape(original))
				(*links)[i].URL = strings.ReplaceAll((*links)[i].URL, "lpage=3", "lpage="+listPage)
				if (*links)[i].URL == old {
					(*links)[i].URL = original
				}
			}
		}
		for i := range view.Rows {
			for j := range view.Rows[i].Actions {
				view.Rows[i].Actions[j].URL = strings.ReplaceAll(view.Rows[i].Actions[j].URL, url.QueryEscape(old), url.QueryEscape(original))
				view.Rows[i].Actions[j].URL = strings.ReplaceAll(view.Rows[i].Actions[j].URL, "lpage=3", "lpage="+listPage)
			}
		}
		view.OriginalQueryURL = normalized
		view.PageJump.Hidden["return"], view.PageJump.Hidden["lpage"] = original, listPage
		view.ReturnLinks = nil
		view.DownNavigation = &BookListFragment{
			Template: `<p><a href="{{index .Values "topic"}}">Typed down topic</a> <a href="{{index .Values "query"}}">Typed down query</a></p>`,
			Values: map[string]string{
				"topic": BookViewPath + "?siteid=1000&classid=9&id=101&page=7&lpage=" + listPage + "&return=" + url.QueryEscape(original),
				"query": original,
			},
		}
		if custom {
			view.CustomLayout = &NativePageLayout{Template: `<!doctype html><html lang="{{.Layout.HTMLLang}}" data-kelin-unified="1"><head>{{template "native-page-head" .}}</head><body class="kl-native">{{template "native-header" .Layout}}{{template "native-page-body" .Page}}{{template "native-footer" .Layout}}</body></html>`}
		}
		output := renderBookRepliesTemplateFixture(t, view)
		if !strings.Contains(output, "search-key.aspx") || !strings.Contains(output, "Typed down topic") || !strings.Contains(output, "Typed down query") || !strings.Contains(output, "page=7") || strings.Contains(output, "href=\"/bbs/book_list.aspx") || strings.Contains(output, "typed-fragment-slot=") {
			t.Fatal("typed original search was lost or an internal placeholder leaked")
		}
		for _, links := range [][]BookListLink{view.TopToolbar, view.PageLinks} {
			for _, link := range links {
				u, _ := url.Parse(link.URL)
				if u.Path != BookRepliesPath {
					continue
				}
				query, _ := url.ParseQuery(u.RawQuery)
				actual, _, ok := bookRepliesOriginalQuery(query.Get("return"), view.SiteID)
				if !ok || actual != normalized || query.Get("lpage") != listPage {
					t.Fatal("reserved key/order/default page was changed during normalization")
				}
			}
		}
	}
}
