package frontend

import (
	"bytes"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func bookViewAddTestView() BookViewAddView {
	view := BookViewAddView{
		PageContext: PageContext{SiteID: "1000", ClassID: "12", SID: "admitted-test-sid", SiteName: "Actual test site", Lang: "0"},
		Outcome:     BookViewAddForm,
		Form:        &BookViewAddFormData{ActionURL: BookViewAddPath, ClassID: "12", Page: "2", EntryAction: "class", Title: `one " & <title>`, Content: `literal </textarea><script>alert(1)</script>`, SendMoney: "0", ViewType: "0", ViewMoney: "0", UploadPendingReason: "Real upload service not installed", ImageUpload: BookListLink{Key: "image-upload", Label: "Original upload image", PendingReason: "Actual album upload not installed"}},
		ReturnLinks: []BookListLink{{Key: "return-list", Label: "Return list", URL: BookListPath + "?action=class&siteid=1000&classid=12&page=2"}, {Key: "home", Label: "Return home", URL: HomepagePath + "?siteid=1000&classid=0"}},
	}
	view.Form.HiddenFields = []NativeHiddenField{{Name: "action", Value: "gomod"}, {Name: "siteid", Value: "1000"}, {Name: "page", Value: "2"}, {Name: "sid", Value: view.SID}, {Name: "csrf", Value: "backend-issued-test-token"}}
	for i := 0; i < 8; i++ {
		view.Form.ViewTypeOptions = append(view.Form.ViewTypeOptions, BookViewAddOption{Value: strconv.Itoa(i), Label: "Actual condition " + strconv.Itoa(i)})
	}
	for _, key := range []string{"bet", "gift", "friends", "vote", "file", "ubb"} {
		view.Tools = append(view.Tools, BookListLink{Key: key, Label: "Original " + key, PendingReason: "This actual native capability is not installed"})
	}
	return view
}

func bookViewAddTestDOM(t *testing.T, source string) *html.Node {
	t.Helper()
	node, err := html.Parse(strings.NewReader(source))
	if err != nil {
		t.Fatal(err)
	}
	return node
}

func bookViewAddTestElements(root *html.Node, tag string) []*html.Node {
	var nodes []*html.Node
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == tag {
			nodes = append(nodes, n)
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(root)
	return nodes
}

func TestNativeBookViewAddOriginalFormControlsOrderAndEscaping(t *testing.T) {
	view := bookViewAddTestView()
	view.Form.ClassOptions = []BookViewAddOption{{Value: "12", Label: "Actual column"}, {Value: "13", Label: "Other admitted column"}}
	view.Form.FaceOptions = []BookViewAddOption{{Value: "smile.gif", Label: "Smile"}, {Value: "wink.gif", Label: "Wink"}}
	view.Form.SubTypeOptions = []BookViewAddOption{{Value: "Discussion", Label: "Discussion"}, {Value: "Question", Label: "Question"}}
	view.Form.ShowAdminReshow, view.Form.NeedPassword, view.Form.NeedSecret = true, true, true
	view.Form.Upload, view.Form.UploadPendingReason = &BookViewAddUpload{Accept: "image/png,image/jpeg", Hint: "Actual maximum supplied by service"}, ""
	before := *view.Form
	var output bytes.Buffer
	if err := RenderBookViewAdd(&output, view); err != nil {
		t.Fatal(err)
	}
	dom := bookViewAddTestDOM(t, output.String())
	forms := bookViewAddTestElements(dom, "form")
	var form *html.Node
	for _, n := range forms {
		if nodeAttr(n, "id") == "postForm" {
			form = n
		}
	}
	if form == nil || nodeAttr(form, "name") != "f" || nodeAttr(form, "action") != BookViewAddPath || nodeAttr(form, "method") != "post" || nodeAttr(form, "enctype") != "multipart/form-data" {
		t.Fatal("original native multipart form was lost")
	}
	var names []string
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if name := nodeAttr(n, "name"); n.Type == html.ElementNode && name != "" && n != form {
			names = append(names, name)
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(form)
	want := []string{"classid", "face", "stype", "book_title", "book_content", "book_content_fallback", "reshow", "sendmoney", "viewtype", "viewmoney", "book_file", "swidth", "sheight", "needpw", "secret", "action", "siteid", "page", "sid", "csrf", "g"}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("original control order: %v", names)
	}
	for _, n := range bookViewAddTestElements(form, "input") {
		if nodeAttr(n, "name") == "needpw" || nodeAttr(n, "name") == "secret" {
			if nodeAttr(n, "type") != "text" || nodeAttr(n, "value") != "" {
				t.Fatal("original challenge type changed or secret reflected")
			}
		}
		if nodeAttr(n, "name") == "book_title" && nodeAttr(n, "value") != view.Form.Title {
			t.Fatal("title escaped incorrectly")
		}
	}
	areas := bookViewAddTestElements(form, "textarea")
	if len(areas) != 2 || areas[0].FirstChild == nil || areas[0].FirstChild.Data != view.Form.Content || len(bookViewAddTestElements(dom, "script")) != 1 {
		t.Fatal("untrusted redisplay escaped out of its textarea")
	}
	if !reflect.DeepEqual(*view.Form, before) {
		t.Fatal("renderer mutated producer form")
	}
	if strings.Contains(output.String(), "kl-native-card") || strings.Contains(output.String(), ".aspx") {
		t.Fatal("new card or ASPX compatibility introduced")
	}
}

func TestNativeBookViewAddCapabilitiesAreExplicitAndValidationIsAtomic(t *testing.T) {
	view := bookViewAddTestView()
	var output bytes.Buffer
	if err := RenderBookViewAdd(&output, view); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(output.String(), `name="book_file"`) || !strings.Contains(output.String(), view.Form.UploadPendingReason) || strings.Contains(output.String(), `name="reshow"`) || strings.Contains(output.String(), `name="checkcode"`) {
		t.Fatal("missing optional capabilities became active controls")
	}
	for name, change := range map[string]func(*BookViewAddView){
		"wrong action": func(v *BookViewAddView) { v.Form.HiddenFields[0].Value = "add" },
		"wrong page":   func(v *BookViewAddView) { v.Form.HiddenFields[2].Value = "3" },
		"empty csrf":   func(v *BookViewAddView) { v.Form.HiddenFields[4].Value = "" },
		"hidden order": func(v *BookViewAddView) {
			v.Form.HiddenFields[0], v.Form.HiddenFields[1] = v.Form.HiddenFields[1], v.Form.HiddenFields[0]
		},
		"shadow title": func(v *BookViewAddView) {
			v.Form.HiddenFields = append(v.Form.HiddenFields, NativeHiddenField{Name: "book_title", Value: "forged"})
		},
		"duplicate sid": func(v *BookViewAddView) {
			v.Form.HiddenFields = append(v.Form.HiddenFields, NativeHiddenField{Name: "SID", Value: "other"})
		},
		"wrong site": func(v *BookViewAddView) { v.ReturnLinks[0].URL = BookListPath + "?siteid=99" },
		"legacy link": func(v *BookViewAddView) {
			v.Tools[5].PendingReason = ""
			v.Tools[5].URL = "/bbs/book_view_ubb.aspx?siteid=1000"
		},
		"active pending":        func(v *BookViewAddView) { v.Tools[2].URL = BookViewAddPath + "?action=friends&siteid=1000" },
		"incomplete tools":      func(v *BookViewAddView) { v.Tools = v.Tools[:5] },
		"missing upload reason": func(v *BookViewAddView) { v.Form.UploadPendingReason = "" },
		"unknown challenge": func(v *BookViewAddView) {
			v.Form.Challenge = &BookViewAddChallenge{FieldName: "secret", Label: "Invalid shadow", Text: "actual"}
		},
	} {
		t.Run(name, func(t *testing.T) {
			v := bookViewAddTestView()
			change(&v)
			var out bytes.Buffer
			if err := RenderBookViewAdd(&out, v); err == nil || out.Len() != 0 {
				t.Fatal("invalid producer produced partial page", err)
			}
		})
	}
	view = bookViewAddTestView()
	view.Form.Challenge = &BookViewAddChallenge{FieldName: "checkcode", Label: "Actual verification", Text: "actual challenge"}
	output.Reset()
	if err := RenderBookViewAdd(&output, view); err != nil || !strings.Contains(output.String(), `name="checkcode"`) {
		t.Fatal("actual typed challenge lost", err)
	}
}

func TestNativeBookViewAddCreatedAndDeniedUseActualBackendOutcomes(t *testing.T) {
	view := bookViewAddTestView()
	view.Outcome, view.Form = BookViewAddCreated, nil
	view.Receipt = &BookViewAddReceipt{PostID: "71", Message: "Actual published result", Details: []string{"Actual review required", "Actual reward: 3"}, Continue: BookListLink{Key: "created", Label: "Return actual post", URL: BookViewPath + "?siteid=1000&classid=12&id=71"}}
	var out bytes.Buffer
	if err := RenderBookViewAdd(&out, view); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), `id="postForm"`) || !strings.Contains(out.String(), "Actual reward: 3") || !strings.Contains(out.String(), `data-book-add-created`) {
		t.Fatal("receipt was replaced by a fake form or invented success")
	}
	view.Receipt.PostID = "72"
	out.Reset()
	if err := RenderBookViewAdd(&out, view); err == nil || out.Len() != 0 {
		t.Fatal("mismatched created destination admitted")
	}
	for _, outcome := range []BookViewAddOutcome{BookViewAddDenied, BookViewAddPending} {
		v := bookViewAddTestView()
		v.Outcome, v.Message = outcome, "Actual admission refusal"
		v.Form.Title, v.Form.Content = "private-title", "private-content"
		v.Receipt = &BookViewAddReceipt{Message: "private-success"}
		v.CustomLayout = &NativePageLayout{}
		out.Reset()
		if err := RenderBookViewAdd(&out, v); err != nil {
			t.Fatal(err)
		}
		for _, marker := range []string{"private-title", "private-content", "private-success", `id="postForm"`, BookViewAddScriptPath} {
			if strings.Contains(out.String(), marker) {
				t.Fatal("denied page leaked private producer state", marker)
			}
		}
		if v.Form.Title != "private-title" || v.Receipt.Message != "private-success" {
			t.Fatal("denied stripping mutated producer")
		}
	}
}

func TestNativeBookViewAddRichInitialContentIsBoundedAndPreservesSource(t *testing.T) {
	view := bookViewAddTestView()
	view.Form.Content = `<p>Actual <strong>rich</strong> &amp; body</p>`
	view.Form.EditorHTML = &BookViewContent{HTML: view.Form.Content}
	var out bytes.Buffer
	if err := RenderBookViewAdd(&out, view); err != nil || !strings.Contains(out.String(), `<p>Actual <strong>rich</strong> &amp; body</p>`) || !strings.Contains(out.String(), `&lt;p&gt;Actual`) {
		t.Fatal("safe rich content or escaped submit source lost", err)
	}
	for _, bad := range []string{`<script>alert(1)</script>`, `<div id="editor-content">collision</div>`, `<img src="/bbs/view.html?id=71">`, `<img src="javascript:alert(1)">`} {
		v := bookViewAddTestView()
		v.Form.Content = bad
		v.Form.EditorHTML = &BookViewContent{HTML: bad}
		out.Reset()
		if err := RenderBookViewAdd(&out, v); err == nil || out.Len() != 0 || v.Form.Content != bad {
			t.Fatal("unsafe initial editor HTML passed or mutated")
		}
	}
	view.Form.EditorHTML.HTML = "different"
	out.Reset()
	if err := RenderBookViewAdd(&out, view); err == nil || out.Len() != 0 {
		t.Fatal("editor changed initial submitted source")
	}
	view = bookViewAddTestView()
	view.Form.HiddenFields = append(view.Form.HiddenFields, NativeHiddenField{Name: "backurl", Value: BookListPath + "?" + url.Values{"siteid": {"1000"}, "classid": {"12"}, "page": {"2"}}.Encode()})
	out.Reset()
	if err := RenderBookViewAdd(&out, view); err != nil {
		t.Fatal("actual return context rejected", err)
	}
}
