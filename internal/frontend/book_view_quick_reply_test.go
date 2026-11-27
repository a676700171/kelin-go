package frontend

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func fixtureBookViewQuickReply() BookViewView {
	view := fixtureBookViewRender()
	view.SID = "QA-canonical-sid"
	view.ReplyPendingReason = ""
	view.PreviousNext = []BookListLink{{Key: "next", Label: "QA next post", PendingReason: "Native next pending"}}
	view.QuickReply = &BookViewQuickReply{Purpose: BookViewQuickReplySubmit,
		OriginalQueryURL: view.ReturnLinks[0].URL,
		Form: &BookRepliesForm{ActionURL: BookRepliesPath, Title: "QA publish reply", SubmitLabel: "QA quick reply",
			ContentLabel: "QA content", Content: "<script>draft</script>\nsecond line", SecretLabel: "QA board secret",
			FaceLabel: "QA face", Face: "smile.gif", SendMessageLabel: "QA notify author", SendMessage: true,
			Hidden: map[string]string{"action": "add", "id": view.ID, "siteid": view.SiteID, "lpage": "3",
				"classid": view.ClassID, "reply": "0", "replyid": "0", "touserid": "0", "sid": view.SID, "csrf": "QA-real-token"},
			FaceOptions: []BookRepliesFaceOption{{Value: "smile.gif", Label: "QA smile", ImageURL: "/bbs/face/smile.gif", InsertText: "/QA smile "}, {Value: "wave.gif", Label: "QA wave", ImageURL: "/bbs/face/wave.gif", InsertText: "/QA wave "}},
			Tools:       []BookListLink{{Key: "attachment", Label: "QA attachment", PendingReason: "Native attachment pending"}},
		}}
	return view
}

func bookViewQuickTestForm(t *testing.T, text string) *html.Node {
	t.Helper()
	root, err := html.Parse(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	var form *html.Node
	count := 0
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "form" && nodeAttr(n, "id") == "book-view-quick-form" {
			form = n
			count++
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(root)
	if count != 1 {
		t.Fatal("missing or duplicate quick form", count)
	}
	return form
}

func TestBookViewQuickReplyOriginalControlsAndPosition(t *testing.T) {
	for _, ajax := range []bool{false, true} {
		view := fixtureBookViewQuickReply()
		view.QuickReply.Form.ShowAjax = ajax
		for _, custom := range []bool{false, true} {
			if custom {
				view.CustomLayout = &NativePageLayout{Template: fixtureMyFileLayout()}
			}
			var body bytes.Buffer
			if err := RenderBookView(&body, view); err != nil {
				t.Fatal(err)
			}
			text := body.String()
			form := bookViewQuickTestForm(t, text)
			if nodeAttr(form, "action") != BookRepliesPath || nodeAttr(form, "method") != "post" ||
				nodeAttr(form, "name") != "f" || nodeAttr(form, "data-view-form-purpose") != "QUICK_REPLY" {
				t.Fatal("quick reply changed original target, method or purpose")
			}
			var fields []string
			var walk func(*html.Node)
			walk = func(n *html.Node) {
				if n.Type == html.ElementNode && nodeAttr(n, "name") != "" && (n.Data == "input" || n.Data == "textarea" || n.Data == "select" || n.Data == "button") {
					fields = append(fields, nodeAttr(n, "name"))
				}
				for child := n.FirstChild; child != nil; child = child.NextSibling {
					walk(child)
				}
			}
			walk(form)
			want := []string{"content", "secret", "action", "id", "siteid", "lpage", "classid", "reply", "replyid", "touserid", "sid", "csrf", "face", "sendmsg", "g"}
			if !reflect.DeepEqual(fields, want) {
				t.Fatal("original quick controls/hidden order changed", fields)
			}
			before, at, after := strings.Index(text, `data-view-slot="previous-next"`), strings.Index(text, `id="book-view-quick-form"`), strings.Index(text, `id="bbsrelist"`)
			if before < 0 || at <= before || after <= at {
				t.Fatal("quick reply moved away from its original entry position")
			}
			for _, marker := range []string{"&lt;script&gt;draft&lt;/script&gt;", `type="hidden" name="face" value="smile.gif"`, `data-face-insert="/QA smile "`, `src="/bbs/face/smile.gif"`, `name="sendmsg" value="1" checked`, `name="secret" value=""`, "QA attachment"} {
				if !strings.Contains(text, marker) {
					t.Fatal("actual draft/face/notification/secret/attachment presentation lost", marker)
				}
			}
			if strings.Contains(text, "<script>draft") || strings.Contains(text, "javascript:") || strings.Contains(text, "gosubmit(") {
				t.Fatal("quick reply ran old script or trusted dynamic content")
			}
		}
	}
}

func TestBookViewQuickReplyStrictPurposeContextAndAtomicity(t *testing.T) {
	cases := map[string]func(*BookViewView){
		"wrong-purpose":    func(v *BookViewView) { v.QuickReply.Purpose = "PASSWORD" },
		"missing-form":     func(v *BookViewView) { v.QuickReply.Form = nil },
		"old-detail-post":  func(v *BookViewView) { v.QuickReply.Form.ActionURL = BookViewPath },
		"legacy-post":      func(v *BookViewView) { v.QuickReply.Form.ActionURL = "/bbs/Book_Re.aspx" },
		"wrong-id":         func(v *BookViewView) { v.QuickReply.Form.Hidden["id"] = "102" },
		"wrong-sid":        func(v *BookViewView) { v.QuickReply.Form.Hidden["sid"] = "other" },
		"missing-csrf":     func(v *BookViewView) { delete(v.QuickReply.Form.Hidden, "csrf") },
		"wrong-list-page":  func(v *BookViewView) { v.QuickReply.Form.Hidden["lpage"] = "4" },
		"hidden-secret":    func(v *BookViewView) { v.QuickReply.Form.Hidden["secret"] = "private" },
		"unsupported-face": func(v *BookViewView) { v.QuickReply.Form.Face = "other.gif" },
		"duplicate-face": func(v *BookViewView) {
			v.QuickReply.Form.FaceOptions = append(v.QuickReply.Form.FaceOptions, v.QuickReply.Form.FaceOptions[0])
			v.QuickReply.Form.FaceOptions[len(v.QuickReply.Form.FaceOptions)-1].InsertText = "/not-the-original-name "
		},
		"query-shadow": func(v *BookViewView) { v.QuickReply.Form.ActionURL += "?id=102" },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			view := fixtureBookViewQuickReply()
			change(&view)
			var body bytes.Buffer
			if err := RenderBookView(&body, view); err == nil || body.Len() != 0 {
				t.Fatal("invalid quick form partially rendered", err, body.Len())
			}
		})
	}
}

func TestBookViewQuickReplyKeepsLegacyAndPendingExclusive(t *testing.T) {
	view := fixtureBookViewQuickReply()
	for _, legacy := range []bool{false, true} {
		if legacy {
			view.ReplyForm = fixtureBookViewRenderForm(view)
		} else {
			view.ReplyPendingReason = "still pending"
		}
		var body bytes.Buffer
		if err := RenderBookView(&body, view); err == nil || body.Len() != 0 {
			t.Fatal("ambiguous reply capabilities rendered")
		}
		view.ReplyForm, view.ReplyPendingReason = nil, ""
	}
	view.QuickReply = nil
	view.ReplyForm = fixtureBookViewRenderForm(view)
	if err := ValidateBookViewView(view); err != nil {
		t.Fatal("old admitted BookView POST was removed", err)
	}
}

func TestBookViewQuickReplyDoesNotWidenConfirmationOrLeakDeniedData(t *testing.T) {
	view := fixtureBookViewQuickReply()
	confirmation := fixtureBookViewRenderForm(view)
	confirmation.ActionURL = BookRepliesPath
	if err := validateBookViewForm(confirmation, view); err == nil {
		t.Fatal("confirmation acquired quick-reply target")
	}
	if err := ValidateBookViewQuickReply(view.QuickReply, BookViewView{Outcome: BookViewConfirm}); err == nil {
		t.Fatal("quick purpose accepted confirmation outcome")
	}
	for _, outcome := range []BookViewOutcome{BookViewDenied, BookViewLocked, BookViewPending, BookViewNotFound} {
		view.Outcome, view.Message = outcome, "real outcome"
		var body bytes.Buffer
		if err := RenderBookView(&body, view); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(body.String(), "book-view-quick-form") || strings.Contains(body.String(), "QA-real-token") ||
			strings.Contains(body.String(), "draft") || strings.Contains(body.String(), "QA-canonical-sid") {
			t.Fatal("nonready result leaked quick form/context")
		}
	}
}

func TestBookViewQuickReplyClonePreservesCallerOwnership(t *testing.T) {
	view := fixtureBookViewQuickReply()
	before := CloneBookViewView(view)
	var body bytes.Buffer
	if err := RenderBookView(&body, view); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(view, before) {
		t.Fatal("render mutated admitted quick source")
	}
	copy := CloneBookViewView(view)
	copy.QuickReply.Form.Hidden["csrf"] = "changed"
	copy.QuickReply.Form.FaceOptions[0].Label = "changed"
	copy.QuickReply.Form.Tools[0].Label = "changed"
	if view.QuickReply.Form.Hidden["csrf"] != "QA-real-token" || view.QuickReply.Form.FaceOptions[0].Label != "QA smile" || view.QuickReply.Form.Tools[0].Label != "QA attachment" {
		t.Fatal("quick clone retained caller-owned maps or slices")
	}
}

func TestBookViewQuickReplyAnonymousAndDirectedKeepV4Contract(t *testing.T) {
	view := fixtureBookViewQuickReply()
	view.SID, view.QuickReply.Form.Hidden["sid"], view.QuickReply.Form.Anonymous = "", "", true
	view.Navigation = &NativeAccountNavigation{State: NativeAccountGuest, LoginURL: LoginPath + "?siteid=1000", RegistrationPendingReason: "No registration capability"}
	if err := ValidateBookViewView(view); err != nil {
		t.Fatal("actual guest quick form rejected", err)
	}
	view.Navigation = nil
	if err := ValidateBookViewView(view); err == nil {
		t.Fatal("guest form fabricated admission without explicit context")
	}
	view = fixtureBookViewQuickReply()
	view.QuickReply.Form.Hidden["reply"], view.QuickReply.Form.Hidden["replyid"], view.QuickReply.Form.Hidden["touserid"] = "9", "902", "51"
	view.QuickReply.Form.ReplyLabel, view.QuickReply.Form.SendMessage2Label, view.QuickReply.Form.SendMessage2 = "Reply floor 9", "Notify user at floor 9", true
	var body bytes.Buffer
	if err := RenderBookView(&body, view); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body.String(), `name="sendmsg2" value="1" checked`) || !strings.Contains(body.String(), "Reply floor 9") {
		t.Fatal("directed quick context/notification lost")
	}
}
