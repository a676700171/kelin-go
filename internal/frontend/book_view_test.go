package frontend

import (
	"bytes"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func fixtureBookViewRender() BookViewView {
	return BookViewView{
		PageContext: PageContext{SiteID: "1000", ClassID: "12", SiteName: "QA site", Lang: "0"},
		Outcome:     BookViewReady, ID: "101", Title: "QA <post>", Date: "QA date", Views: "17", ClassName: "QA board",
		Metadata:  []BookViewField{{Key: "reward", Label: "Reward", Text: "QA real reward"}},
		Body:      &BookViewContent{HTML: `<p>QA body <b>first</b></p><p>QA second</p>`},
		BodyLinks: []BookListLink{{Key: "body-next", Label: "QA next body", PendingReason: "Unimplemented body pagination"}},
		Author: &BookViewAuthor{ID: "42", Nickname: "QA <author>", Signature: "QA signature",
			Avatar: &BookViewImage{URL: "/NetImages/avatar.gif", Alt: "Avatar"},
			Icons:  []BookViewImage{{URL: "/NetImages/online.gif", Alt: "Online"}},
			Fields: []BookViewField{{Key: "level", Label: "Level", Text: "QA actual level"}},
			Links:  []BookListLink{{Key: "profile", Label: "QA profile", PendingReason: "Profile pending"}}},
		ReplyPendingReason: "QA native reply pending", ReplyState: BookViewRepliesRecords,
		Replies: []BookViewReply{{ID: "902", Floor: "9F", Date: "QA reply date",
			Author: BookViewAuthor{ID: "51", Nickname: "QA reply author"}, Content: &BookViewContent{HTML: `<p>QA reply text</p>`}}},
		ReturnLinks: []BookListLink{{Key: "list", Label: "QA real return", URL: "/bbs/book_list.html?siteid=1000&classid=12&action=search&type=title&key=original&page=3&getTotal=42"}},
		TopAd:       &BookListFragment{Template: `<p>{{index .Values "text"}}</p>`, Values: map[string]string{"text": "QA top ad"}},
		BottomAd:    &BookListFragment{Template: `<p>QA bottom ad</p>`}, FooterNote: &BookListFragment{Template: `<p>QA footer note</p>`},
	}
}

func fixtureBookViewRenderForm(view BookViewView) *BookViewForm {
	hidden := map[string]string{"action": "reply", "id": view.ID, "siteid": view.SiteID, "csrf": "QA-csrf", "lpage": "3"}
	if view.ClassID != "" {
		hidden["classid"] = view.ClassID
	}
	if view.SID != "" {
		hidden["sid"] = view.SID
	}
	return &BookViewForm{ActionURL: BookViewPath, SubmitLabel: "QA submit", Hidden: hidden,
		ContentLabel: "QA reply content", SecretLabel: "QA board secret", SendMessageLabel: "QA notify author"}
}

func TestBookViewRendererRealCompleteAndEmptyBody(t *testing.T) {
	for _, custom := range []bool{false, true} {
		v := fixtureBookViewRender()
		if custom {
			v.CustomLayout = &NativePageLayout{Template: fixtureMyFileLayout()}
		}
		var b bytes.Buffer
		if err := RenderBookView(&b, v); err != nil {
			t.Fatal(err)
		}
		output := b.String()
		mainStart := strings.Index(output, "<main ")
		if mainStart < 0 || strings.Count(output, "<main ") != 1 {
			t.Fatal("missing or duplicated native main")
		}
		mainEnd := strings.Index(output[mainStart:], "</main>")
		if mainEnd < 0 {
			t.Fatal("native main is not closed")
		}
		// The escaped title also occurs in head; compare only the real page body.
		main := output[mainStart : mainStart+mainEnd+len("</main>")]
		previous := -1
		for _, marker := range []string{"QA top ad", "QA &lt;post&gt;", "QA real reward", "QA body", "QA second", "QA next body", "QA &lt;author&gt;", "QA native reply pending", ">9F<", "QA reply text", "QA bottom ad", "QA real return", "QA footer note"} {
			index := strings.Index(main, marker)
			if index <= previous {
				t.Fatalf("missing or reordered %q, custom=%v", marker, custom)
			}
			previous = index
		}
		if strings.Count(b.String(), `data-native-slot="body"`) != 1 || strings.Count(b.String(), "QA footer note") != 1 || !strings.Contains(b.String(), "page=3") || !strings.Contains(b.String(), "getTotal=42") {
			t.Fatal("body/footer duplicated or true return query lost")
		}
		v.Body = &BookViewContent{}
		v.Author, v.AuthorPendingReason = nil, "QA author lookup pending"
		v.Replies, v.ReplyState, v.ReplyMessage = nil, BookViewRepliesEmpty, "QA repository confirmed no replies"
		if err := ValidateBookViewView(v); err != nil {
			t.Fatal("real empty body or explicit pending author rejected:", err)
		}
	}
}

func TestBookViewRendererRejectsIncompleteAndAmbiguousModelAtomically(t *testing.T) {
	cases := map[string]func(*BookViewView){
		"site": func(v *BookViewView) { v.SiteID = "" }, "id": func(v *BookViewView) { v.ID = "" },
		"title": func(v *BookViewView) { v.Title = " " }, "date": func(v *BookViewView) { v.Date = "" },
		"views": func(v *BookViewView) { v.Views = "" }, "class": func(v *BookViewView) { v.ClassID = "" },
		"class display": func(v *BookViewView) { v.ClassName = "" }, "missing body": func(v *BookViewView) { v.Body = nil },
		"missing author": func(v *BookViewView) { v.Author = nil }, "ambiguous author": func(v *BookViewView) { v.AuthorPendingReason = "pending" },
		"author identity": func(v *BookViewView) { v.Author.ID = "" }, "author color": func(v *BookViewView) { v.Author.Color = "red;display:none" },
		"author image":    func(v *BookViewView) { v.Author.Avatar.URL = "javascript:alert(1)" },
		"field empty":     func(v *BookViewView) { v.Metadata[0].Text = "" },
		"field duplicate": func(v *BookViewView) { v.Metadata = append(v.Metadata, v.Metadata[0]) },
		"field ambiguous": func(v *BookViewView) {
			v.Metadata[0].Link = &BookListLink{Key: "value", Label: "Value", URL: "/value.html"}
		},
		"author field duplicate":     func(v *BookViewView) { v.Author.Fields = append(v.Author.Fields, v.Author.Fields[0]) },
		"navigation duplicate":       func(v *BookViewView) { v.BodyLinks = append(v.BodyLinks, v.BodyLinks[0]) },
		"link key":                   func(v *BookViewView) { v.BodyLinks[0].Key = " " },
		"active pending":             func(v *BookViewView) { v.BodyLinks[0].URL = "/body.html" },
		"legacy link":                func(v *BookViewView) { v.ReturnLinks[0].URL = "/bbs/Book_List.aspx" },
		"script link":                func(v *BookViewView) { v.ReturnLinks[0].URL = "javascript:alert(1)" },
		"invalid query":              func(v *BookViewView) { v.ReturnLinks[0].URL = "/bbs/book_list.html?x=%zz" },
		"SID return":                 func(v *BookViewView) { v.ReturnLinks[0].URL += "&SiD=" },
		"pending return":             func(v *BookViewView) { v.ReturnLinks[0].URL = ""; v.ReturnLinks[0].PendingReason = "pending" },
		"missing return":             func(v *BookViewView) { v.ReturnLinks = nil },
		"duplicate down":             func(v *BookViewView) { v.DownNavigation = &BookListFragment{Template: "<p>down</p>"} },
		"reply source":               func(v *BookViewView) { v.ReplyState = "" },
		"empty records":              func(v *BookViewView) { v.Replies = nil },
		"false empty":                func(v *BookViewView) { v.ReplyState = BookViewRepliesEmpty; v.ReplyMessage = "empty" },
		"pending no evidence":        func(v *BookViewView) { v.Replies = nil; v.ReplyState = BookViewRepliesPending },
		"duplicate reply":            func(v *BookViewView) { v.Replies = append(v.Replies, v.Replies[0]) },
		"missing floor":              func(v *BookViewView) { v.Replies[0].Floor = "" },
		"missing reply body":         func(v *BookViewView) { v.Replies[0].Content = nil },
		"missing reply capability":   func(v *BookViewView) { v.ReplyPendingReason = "" },
		"ambiguous reply capability": func(v *BookViewView) { v.ReplyForm = fixtureBookViewRenderForm(*v) },
		"ready confirmation":         func(v *BookViewView) { v.Confirmation = fixtureBookViewRenderForm(*v) },
		"invalid custom":             func(v *BookViewView) { v.CustomLayout = &NativePageLayout{Template: "<html>broken</html>"} },
		"invalid UTF8":               func(v *BookViewView) { v.Title = string([]byte{255}) },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			v := fixtureBookViewRender()
			change(&v)
			var b bytes.Buffer
			if err := RenderBookView(&b, v); err == nil || b.Len() != 0 {
				t.Fatal("invalid model emitted partial page")
			}
		})
	}
}

func TestBookViewRendererReplyLimitAndSourceStates(t *testing.T) {
	for _, count := range []int{1, 5, 6} {
		v := fixtureBookViewRender()
		first := v.Replies[0]
		v.Replies = nil
		for i := 0; i < count; i++ {
			r := first
			r.ID, r.Floor = fmt.Sprint(100+i), fmt.Sprintf("provider-floor-%d", 20+i)
			v.Replies = append(v.Replies, r)
		}
		var b bytes.Buffer
		err := RenderBookView(&b, v)
		if count > 5 {
			if err == nil || b.Len() != 0 {
				t.Fatal("more than five latest replies admitted")
			}
		} else if err != nil || strings.Count(b.String(), `data-reply-id="`) != count || !strings.Contains(b.String(), "provider-floor-20") {
			t.Fatalf("real latest reply count or floor lost: %v", err)
		}
	}
	for _, state := range []BookViewReplyState{BookViewRepliesEmpty, BookViewRepliesPending} {
		v := fixtureBookViewRender()
		v.Replies, v.ReplyState, v.ReplyMessage = nil, state, "QA explicit real source result"
		if err := ValidateBookViewView(v); err != nil {
			t.Fatal(err)
		}
	}
}

func TestBookViewRendererNativeFormContextAndQuery(t *testing.T) {
	cases := map[string]func(*BookViewView){
		"legacy":                func(v *BookViewView) { v.ReplyForm.ActionURL = "/bbs/view.aspx" },
		"other page":            func(v *BookViewView) { v.ReplyForm.ActionURL = "/waplogin.html" },
		"fragment":              func(v *BookViewView) { v.ReplyForm.ActionURL += "#submit" },
		"external":              func(v *BookViewView) { v.ReplyForm.ActionURL = "https://example.test/bbs/view.html" },
		"missing action":        func(v *BookViewView) { delete(v.ReplyForm.Hidden, "action") },
		"blank action":          func(v *BookViewView) { v.ReplyForm.Hidden["action"] = " " },
		"missing id":            func(v *BookViewView) { delete(v.ReplyForm.Hidden, "id") },
		"wrong id":              func(v *BookViewView) { v.ReplyForm.Hidden["id"] = "102" },
		"missing siteid":        func(v *BookViewView) { delete(v.ReplyForm.Hidden, "siteid") },
		"missing classid":       func(v *BookViewView) { delete(v.ReplyForm.Hidden, "classid") },
		"missing SID":           func(v *BookViewView) { delete(v.ReplyForm.Hidden, "sid") },
		"wrong SID":             func(v *BookViewView) { v.ReplyForm.Hidden["sid"] = "unrelated" },
		"duplicate casing":      func(v *BookViewView) { v.ReplyForm.Hidden["ID"] = "101" },
		"case action":           func(v *BookViewView) { delete(v.ReplyForm.Hidden, "action"); v.ReplyForm.Hidden["Action"] = "reply" },
		"invalid field name":    func(v *BookViewView) { v.ReplyForm.Hidden["x\" onclick"] = "test" },
		"password reflection":   func(v *BookViewView) { v.ReplyForm.Hidden["password"] = "private" },
		"control shadow":        func(v *BookViewView) { v.ReplyForm.Hidden["Content"] = "private" },
		"blank CSRF":            func(v *BookViewView) { v.ReplyForm.Hidden["csrf"] = "" },
		"invalid backurl":       func(v *BookViewView) { v.ReplyForm.Hidden["backurl"] = "/old.aspx" },
		"query id":              func(v *BookViewView) { v.ReplyForm.ActionURL += "?id=102" },
		"query case":            func(v *BookViewView) { v.ReplyForm.ActionURL += "?ID=101" },
		"query duplicate":       func(v *BookViewView) { v.ReplyForm.ActionURL += "?id=101&id=101" },
		"query duplicate case":  func(v *BookViewView) { v.ReplyForm.ActionURL += "?lpage=3&LPAGE=3" },
		"query action conflict": func(v *BookViewView) { v.ReplyForm.ActionURL += "?action=pay" },
		"query CSRF conflict":   func(v *BookViewView) { v.ReplyForm.ActionURL += "?csrf=wrong" },
		"query hidden conflict": func(v *BookViewView) { v.ReplyForm.ActionURL += "?lpage=4" },
		"query password":        func(v *BookViewView) { v.ReplyForm.ActionURL += "?secret=private" },
		"query control":         func(v *BookViewView) { v.ReplyForm.ActionURL += "?content=private" },
		"query return legacy":   func(v *BookViewView) { v.ReplyForm.ActionURL += "?backurl=%2Fold.aspx" },
		"query malformed":       func(v *BookViewView) { v.ReplyForm.ActionURL += "?x=%zz" },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			v := fixtureBookViewRender()
			v.SID = "QA-canonical-SID"
			v.ReplyForm, v.ReplyPendingReason = fixtureBookViewRenderForm(v), ""
			change(&v)
			var b bytes.Buffer
			if err := RenderBookView(&b, v); err == nil || b.Len() != 0 {
				t.Fatal("unsafe or ambiguous native form emitted page")
			}
		})
	}
	v := fixtureBookViewRender()
	v.ReplyForm, v.ReplyPendingReason = fixtureBookViewRenderForm(v), ""
	v.ReplyForm.ActionURL += "?siteid=1000&classid=12&id=101&action=reply&csrf=QA-csrf&lpage=3"
	v.ReplyForm.Hidden["native-extra"] = `QA <escaped token>`
	var b bytes.Buffer
	if err := RenderBookView(&b, v); err != nil {
		t.Fatal(err)
	}
	if strings.Count(b.String(), "<form ") != 1 || !strings.Contains(b.String(), "QA &lt;escaped token&gt;") || !strings.Contains(b.String(), `name="secret"`) || !strings.Contains(b.String(), `name="sendmsg"`) {
		t.Fatal("real form controls or escaped provider value omitted")
	}
}

func TestBookViewRendererNonReadyIgnoresPrivatePoisonAndPreservesTypedIdentity(t *testing.T) {
	for _, state := range []BookViewOutcome{BookViewDenied, BookViewLocked, BookViewConfirm, BookViewPending, BookViewNotFound} {
		v := fixtureBookViewRender()
		v.Outcome, v.Message, v.SID = state, "QA safe status", "PRIVATE-SID"
		v.Navigation = &NativeAccountNavigation{State: NativeAccountMember, LoginURL: "/waplogin.html?siteid=1000", MyFileURL: "/myfile.html?siteid=1000&sid=PRIVATE-SID", LogoutURL: LogoutPath + "?siteid=1000&sid=PRIVATE-SID", RegistrationPendingReason: "QA registration pending"}
		v.Title = "PRIVATE-TITLE"
		v.Body.HTML = `<script>PRIVATE-BODY</script>`
		v.Author.Nickname, v.Author.Color = "PRIVATE-AUTHOR", "invalid;display:none"
		v.Replies[0].Content.HTML = `<form>PRIVATE-REPLY</form>`
		v.Vote = &BookViewVote{Title: "PRIVATE-VOTE"}
		v.Actions = []BookListLink{{URL: "javascript:alert(1)"}}
		v.TopAd = &BookListFragment{Template: `<script>PRIVATE-TOP</script>`}
		v.BottomAd = &BookListFragment{Template: `<form>PRIVATE-BOTTOM</form>`}
		v.FooterNote = &BookListFragment{Template: `<html>PRIVATE-FOOTER</html>`}
		v.DownNavigation = &BookListFragment{Template: `<div data-native-slot="body">PRIVATE-DOWN</div>`}
		v.ReplyForm = &BookViewForm{ActionURL: "javascript:PRIVATE-FORM"}
		v.CustomLayout = &NativePageLayout{Template: `<html>{{.Page.Title}}{{.Page.SID}}</html>`}
		v.Confirmation = &BookViewForm{ActionURL: "javascript:PRIVATE-CONFIRM"}
		if state == BookViewConfirm {
			// An absent complete provider form is still an honest confirmation message.
			v.Confirmation = nil
		}
		if state == BookViewLocked {
			v.LockReason = "QA safe lock reason"
			v.LockMore = &BookListLink{Key: "history", Label: "QA history", URL: "/bbs/lock.html?siteid=1000&id=101"}
		}
		before := CloneBookViewView(v)
		var b bytes.Buffer
		if err := RenderBookView(&b, v); err != nil {
			t.Fatalf("state %s incorrectly validated private poison: %v", state, err)
		}
		for _, forbidden := range []string{"PRIVATE", `data-view-slot="content"`, `data-view-slot="author"`, `data-view-slot="replies"`, `data-view-slot="vote"`, "<form ", "<script"} {
			if strings.Contains(b.String(), forbidden) {
				t.Fatalf("state %s leaked %q", state, forbidden)
			}
		}
		if !strings.Contains(b.String(), "QA safe status") || !strings.Contains(b.String(), `/myfile.html?siteid=1000`) || !strings.Contains(b.String(), LogoutPath+"?siteid=1000") || !strings.Contains(b.String(), "page=3") {
			t.Fatal("safe message, member identity or true return was lost")
		}
		if !reflect.DeepEqual(v, before) {
			t.Fatal("privacy sanitization modified producer state")
		}
	}
}

func TestBookViewRendererNonReadySafeFormAndValidation(t *testing.T) {
	v := fixtureBookViewRender()
	v.Outcome, v.Message, v.SID = BookViewConfirm, "QA genuine confirmation", "QA-confirm-SID"
	v.Confirmation = fixtureBookViewRenderForm(v)
	v.Confirmation.Hidden["action"] = "confirm"
	v.Confirmation.ContentLabel, v.Confirmation.SecretLabel, v.Confirmation.SendMessageLabel = "", "", ""
	var b bytes.Buffer
	if err := RenderBookView(&b, v); err != nil {
		t.Fatal(err)
	}
	if strings.Count(b.String(), "QA-confirm-SID") != 1 || !strings.Contains(b.String(), `name="sid" value="QA-confirm-SID"`) || !strings.Contains(b.String(), `data-view-slot="confirmation"`) || strings.Contains(b.String(), "QA body") {
		t.Fatal("real confirmation form lost canonical context or leaked body")
	}
	for _, change := range []func(*BookViewView){
		func(v *BookViewView) { v.Outcome = "UNKNOWN" },
		func(v *BookViewView) { v.Message = "" },
		func(v *BookViewView) { v.ReturnLinks = nil },
		func(v *BookViewView) { v.Confirmation.Hidden["id"] = "wrong" },
		func(v *BookViewView) {
			v.Outcome = BookViewLocked
			v.LockReason = "lock"
			v.LockMore = &BookListLink{Key: "lock", Label: "Lock", URL: "/bbs/lock.html?SID=private"}
		},
		func(v *BookViewView) { v.Navigation = &NativeAccountNavigation{State: "unknown"} },
	} {
		bad := CloneBookViewView(v)
		change(&bad)
		var output bytes.Buffer
		if err := RenderBookView(&output, bad); err == nil || output.Len() != 0 {
			t.Fatal("unsafe non-ready public output admitted")
		}
	}
	t.Run("public stylesheet SID or malformed query", func(t *testing.T) {
		for _, stylesheet := range []string{"/assets/site.css?SiD=private", "/assets/site.css?sid=", "/assets/site.css?version=%zz"} {
			bad := CloneBookViewView(v)
			bad.Stylesheets = []string{stylesheet}
			var output bytes.Buffer
			if err := RenderBookView(&output, bad); err == nil || output.Len() != 0 {
				t.Fatalf("non-ready stylesheet leaked private or malformed query: %s", stylesheet)
			}
		}
	})
}

func TestBookViewRendererFragmentsFailClosed(t *testing.T) {
	for _, source := range []string{`<script src="/assets/ad.js"></script>`, `<form action="/bbs/view.html"></form>`, `<html>ad</html>`, `<img src="/images/a.gif" onerror="alert(1)">`, `<a href="/old.aspx">old</a>`, `<div data-view-slot="content">override</div>`, `<div id="book-view-title">override</div>`, `<div data-native-slot="body">override</div>`} {
		v := fixtureBookViewRender()
		v.TopAd = &BookListFragment{Template: source}
		var b bytes.Buffer
		if err := RenderBookView(&b, v); err == nil || b.Len() != 0 {
			t.Fatalf("unsafe inert fragment emitted partial page: %s", source)
		}
	}
	for _, source := range []string{`<p><a href="/wapindex.html?siteid={{.Context.SiteID}}">QA down home</a></p>`, `<p><a href="/wapindex.html?siteid=1000&sid={{.Context.SID}}">QA down home</a></p>`} {
		v := fixtureBookViewRender()
		v.SID = "PRIVATE-DOWN-SID"
		v.ReturnLinks, v.DownNavigation = nil, &BookListFragment{Template: source}
		var b bytes.Buffer
		err := RenderBookView(&b, v)
		if strings.Contains(source, "&sid=") {
			if err == nil || b.Len() != 0 {
				t.Fatal("public down retained a SID query")
			}
		} else if err != nil || !strings.Contains(b.String(), `href="/wapindex.html?siteid=1000"`) || !strings.Contains(b.String(), "QA down home") {
			t.Fatalf("safe real down failed: %v", err)
		}
	}
}

func TestBookViewRendererDeepCloneAndConcurrentReadOnly(t *testing.T) {
	t.Run("nil and nonnil empty maps keep their semantics", func(t *testing.T) {
		for _, fields := range []map[string]string{nil, {}} {
			form := &BookViewForm{Hidden: fields}
			fragment := &BookListFragment{Values: fields}
			formCopy, fragmentCopy := cloneBookViewForm(form), cloneBookViewFragment(fragment)
			if !reflect.DeepEqual(form, formCopy) || !reflect.DeepEqual(fragment, fragmentCopy) {
				t.Fatal("clone changed nil or nonnil empty map semantics")
			}
			if fields != nil {
				formCopy.Hidden["qa"] = "changed"
				fragmentCopy.Values["qa"] = "changed"
				if len(fields) != 0 {
					t.Fatal("cloned nonnil empty map aliases its source")
				}
			}
		}
	})
	v := fixtureBookViewRender()
	v.Navigation = &NativeAccountNavigation{State: NativeAccountGuest, LoginURL: "/waplogin.html?siteid=1000", RegistrationPendingReason: "registration pending"}
	v.ClassLink = &BookListLink{Key: "class", Label: "Board", URL: "/bbs/book_list.html?siteid=1000&classid=12"}
	v.Metadata[0].Text = ""
	v.Metadata[0].Link = &BookListLink{Key: "reward", Label: "Reward", PendingReason: "reward pending"}
	v.Author.Fields[0].Text = ""
	v.Author.Fields[0].Link = &BookListLink{Key: "level", Label: "Level", PendingReason: "level pending"}
	v.Vote = &BookViewVote{Title: "Poll", Options: []BookViewVoteOption{{ID: "1", Sequence: "1", Title: "One", Count: "7", Action: BookListLink{Key: "vote", Label: "Vote", PendingReason: "vote pending"}}}}
	v.ReplyForm, v.ReplyPendingReason = fixtureBookViewRenderForm(v), ""
	v.Confirmation = fixtureBookViewRenderForm(v)
	v.Replies[0].Attachments = &BookListLink{Key: "attachment", Label: "Attachment", PendingReason: "attachment pending"}
	v.Replies[0].Actions = []BookListLink{{Key: "quote", Label: "Quote", PendingReason: "quote pending"}}
	v.CustomLayout = &NativePageLayout{Template: fixtureMyFileLayout()}
	before := CloneBookViewView(v)
	copy := CloneBookViewView(v)
	copy.Navigation.RegistrationPendingReason = "changed"
	copy.ClassLink.Label, copy.Metadata[0].Link.Label = "changed", "changed"
	copy.Body.HTML = "changed"
	copy.Author.Avatar.Alt, copy.Author.Icons[0].Alt, copy.Author.Fields[0].Link.Label, copy.Author.Links[0].Label = "changed", "changed", "changed", "changed"
	copy.Vote.Options[0].Title = "changed"
	copy.ReplyForm.Hidden["csrf"], copy.Confirmation.Hidden["csrf"] = "changed", "changed"
	copy.Replies[0].Content.HTML, copy.Replies[0].Attachments.Label, copy.Replies[0].Actions[0].Label = "changed", "changed", "changed"
	copy.ReturnLinks[0].Label, copy.TopAd.Values["text"], copy.BottomAd.Template, copy.FooterNote.Template = "changed", "changed", "changed", "changed"
	copy.CustomLayout.Template = "changed"
	if !reflect.DeepEqual(v, before) {
		t.Fatal("deep clone retained caller-owned aliases")
	}
	v.Confirmation = nil
	wanted := CloneBookViewView(v)
	var wg sync.WaitGroup
	failures := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); var b bytes.Buffer; failures <- RenderBookView(&b, v) }()
	}
	wg.Wait()
	close(failures)
	for err := range failures {
		if err != nil {
			t.Fatal(err)
		}
	}
	if !reflect.DeepEqual(v, wanted) {
		t.Fatal("concurrent render changed caller view")
	}
}
