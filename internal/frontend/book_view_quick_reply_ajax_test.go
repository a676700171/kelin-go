package frontend

import (
	"bytes"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func TestBookViewQuickReplyAjaxOriginalButtonAndNativeFallback(t *testing.T) {
	for _, ajax := range []bool{false, true} {
		for _, custom := range []bool{false, true} {
			view := fixtureBookViewQuickReply()
			view.QuickReply.Form.ShowAjax = ajax
			if custom {
				view.CustomLayout = &NativePageLayout{Template: fixtureMyFileLayout()}
			}
			before := CloneBookViewView(view)
			var out bytes.Buffer
			if err := RenderBookView(&out, view); err != nil {
				t.Fatal(err)
			}
			form := bookViewQuickTestForm(t, out.String())
			button := bookRepliesOriginalOne(t, form, "id", "submit")
			wantType := "submit"
			if ajax {
				wantType = "button"
			}
			if button.Data != "input" || nodeAttr(button, "type") != wantType ||
				nodeAttr(button, "value") != view.QuickReply.Form.SubmitLabel ||
				nodeAttr(form, "data-view-original-query") != view.QuickReply.OriginalQueryURL ||
				nodeAttr(form, "action") != BookRepliesPath || nodeAttr(form, "method") != "post" {
				t.Fatal("original Ajax button, ordinary native submit, label or real context changed")
			}
			doc, err := html.Parse(strings.NewReader(out.String()))
			if err != nil {
				t.Fatal(err)
			}
			main := bookRepliesOriginalOne(t, doc, "data-view-outcome", "READY")
			if nodeAttr(main, "data-view-site-id") != view.SiteID ||
				nodeAttr(main, "data-view-class-id") != view.ClassID || nodeAttr(main, "data-post-id") != view.ID {
				t.Fatal("quick page identity markers changed producer context")
			}
			css := BookRepliesStylesheetPath + "?v=" + BookRepliesStylesheetVersion
			if strings.Contains(out.String(), css) != ajax ||
				strings.Contains(out.String(), "data-view-quick-init-note") != ajax || !reflect.DeepEqual(view, before) {
				t.Fatal("Ajax record stylesheet leaked into ordinary branch or rendering mutated DTO")
			}
			for key, value := range view.QuickReply.Form.Hidden {
				field := bookRepliesOriginalOne(t, form, "name", key)
				if nodeAttr(field, "type") != "hidden" || nodeAttr(field, "value") != value {
					t.Fatal("Ajax presentation changed real hidden field", key)
				}
			}
		}
	}
}

func TestBookRepliesQuickAjaxResponseTypedContextAndPureMessage(t *testing.T) {
	for _, shown := range []bool{false, true} {
		for _, success := range []bool{false, true} {
			for _, custom := range []bool{false, true} {
				view := bookRepliesV4ShownFixture(success)
				if !shown {
					view.ListPresentation = BookRepliesListHidden
					view.ReplyForm, view.ReplyPendingReason = nil, ""
				}
				if custom {
					view.CustomLayout = &NativePageLayout{Template: fixtureMyFileLayout()}
				}
				before := CloneBookRepliesView(view)
				output := renderBookRepliesTemplateFixture(t, view)
				doc := bookRepliesOriginalDocument(t, output)
				main := doc.slots["body"]
				if nodeAttr(main, "data-replies-site-id") != view.SiteID ||
					nodeAttr(main, "data-replies-class-id") != view.ClassID ||
					nodeAttr(main, "data-post-id") != view.PostID ||
					nodeAttr(main, "data-replies-list-presentation") != string(view.ListPresentation) ||
					nodeAttr(main, "data-replies-original-query") != view.OriginalQueryURL {
					t.Fatal("response context cannot bind to its original admitted quick form")
				}
				forms := bookRepliesOriginalNodes(main, func(n *html.Node) bool { return nodeAttr(n, "id") == "book-replies-form" })
				records := bookRepliesOriginalNodes(main, func(n *html.Node) bool { return nodeAttr(n, "data-replies-slot") == "records" })
				if shown && (len(forms) != 1 || len(records) != 1) || !shown && (len(forms) != 0 || len(records) != 0) {
					t.Fatal("hidden response invented renewed form/list or shown response lost real form/list")
				}
				if shown {
					if nodeAttr(forms[0], "data-replies-form-purpose") != "REPLY_SUBMIT" ||
						nodeAttr(forms[0], "data-original-show-ajax") != "true" {
						t.Fatal("returned form has no explicit admitted native reply purpose")
					}
					csrf := bookRepliesOriginalOne(t, forms[0], "name", "csrf")
					if nodeAttr(csrf, "value") != view.ReplyForm.Hidden["csrf"] {
						t.Fatal("returned CSRF was fabricated or omitted")
					}
				}
				if success {
					message := bookRepliesOriginalOne(t, main, "data-replies-slot", "success-message")
					if len(bookRepliesOriginalNodes(message, func(n *html.Node) bool {
						return n.Data == "a" || n.Data == "meta" || n.Data == "script" || n.Data == "br"
					})) != 0 {
						t.Fatal("pure Ajax success message includes ordinary redirect tail or active content")
					}
				}
				if !reflect.DeepEqual(view, before) {
					t.Fatal("typed response rendering mutated producer state")
				}
			}
		}
	}
}

func TestBookRepliesQuickAjaxPasswordHasNoRenewedReplyForm(t *testing.T) {
	for _, state := range []BookRepliesPasswordState{BookRepliesPasswordRequired, BookRepliesPasswordRejected} {
		view := bookRepliesV4PasswordFixture(state)
		output := renderBookRepliesTemplateFixture(t, view)
		doc := bookRepliesOriginalDocument(t, output)
		main := doc.slots["body"]
		if nodeAttr(main, "data-replies-list-presentation") != "HIDDEN" ||
			strings.Contains(output, `id="book-replies-form"`) || strings.Contains(output, `data-replies-slot="records"`) ||
			strings.Contains(output, `data-replies-slot="success-message"`) {
			t.Fatal("password response became a reusable quick reply capability")
		}
		bookRepliesOriginalOne(t, main, "name", "needpassword")
		bookRepliesOriginalOne(t, main, "data-replies-slot", "password-message")
	}
}

func TestBookViewQuickReplyAjaxAssetKeepsNarrowResponseBoundary(t *testing.T) {
	asset, err := bookViewAssets.ReadFile("assets/book-view.js")
	if err != nil {
		t.Fatal(err)
	}
	source := string(asset)
	for _, marker := range []string{
		`button[data-view-toggle]`, `form[data-view-form-purpose='QUICK_REPLY']`,
		`getAttribute("data-original-show-ajax") !== "true"`, `input[type='button'][name='g']#submit`,
		`url.pathname !== "/bbs/book_re.html"`, `credentials: "same-origin"`, `redirect: "error"`,
		`contextKeys.some(key => next[key] !== context[key])`, `csrf.value = next.csrf`,
		`records.replaceChildren(replacement)`, `submit.disabled = false`, `submit.value = idleLabel`,
		`setTimeout(remove, 2000)`, `new DOMParser().parseFromString`,
	} {
		if !strings.Contains(source, marker) {
			t.Fatal("narrow native reply enhancement contract missing", marker)
		}
	}
	if strings.Count(source, "fetch(") != 1 {
		t.Fatal("reply enhancement introduced a retry or extra business request")
	}
	for _, forbidden := range []string{"myajax(", "XMLHttpRequest", "innerHTML", "eval(", "requestSubmit(", "location.href =", "location.assign(", "form.submit("} {
		if strings.Contains(source, forbidden) {
			t.Fatal("legacy transport, automatic navigation, POST replay, HTML sink or draft reset introduced", forbidden)
		}
	}
	if regexp.MustCompile(`content\.value\s*=([^=]|$)`).MatchString(source) {
		t.Fatal("reply enhancement resets the original draft")
	}
}
