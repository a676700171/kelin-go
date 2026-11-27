package httpapp

import (
	"net/url"
	"strings"
	"testing"

	"golang.org/x/net/html"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
)

func TestNativeHomepageControlledContextAttributes(t *testing.T) {
	page := nativeHomepageTestPage()
	page.context.SID = "sid&other=1\"<x>"
	page.user = &auth.UserInfo{Nickname: "<nick&name>"}
	source := "<a id=\"context-profile\" href=\"/myfile.aspx?siteid=[siteid]&classid=[classid]&sid=[sid]\">Profile</a><form id=\"context-login\" action=\"/waplogin.aspx?siteid=[siteid]&sid=[sid]\" method=\"post\"><input name=\"sid\" value=\"[sid]\"></form><img id=\"context-image\" src=\"/Template/[siteid]/badge.png?v=[classid]&name=[nickname]\" alt=\"Badge\"><div id=\"context-literal\" class=\"[siteid]\" data-custom=\"[sid]\" style=\"--x:[classid]\">Text</div>"
	content, err := (NativeHomepageService{HTTPStart: "/"}).content(page, auth.ClassInfo{UserID: 1000, Name: "Actual", Introduce: source}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := frontend.RenderHomepage(&out, frontend.HomepageView{PageContext: page.context, Title: "Actual", Outcome: frontend.HomepageReady, Content: content}); err != nil {
		t.Fatal(err)
	}
	root, err := html.Parse(strings.NewReader(out.String()))
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]*html.Node{}
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if id := nativeLayoutAttribute(n, "id"); id != "" {
			found[id] = n
		}
		if n.Data == "input" && nativeLayoutAttribute(n, "name") == "sid" {
			found["hidden-sid"] = n
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(root)
	for _, id := range []string{"context-profile", "context-login", "context-image", "context-literal", "hidden-sid"} {
		if found[id] == nil {
			t.Fatalf("native context element %s missing", id)
		}
	}
	for _, item := range []struct{ id, attribute, path string }{{"context-profile", "href", "/myfile.html"}, {"context-login", "action", "/waplogin.html"}} {
		u, err := url.Parse(nativeLayoutAttribute(found[item.id], item.attribute))
		if err != nil || u.Path != item.path || u.Query().Get("siteid") != "1000" || len(u.Query()["sid"]) != 1 || u.Query().Get("sid") != page.context.SID || u.Query().Has("other") {
			t.Fatalf("context navigation parameters changed: %s %v", item.id, err)
		}
	}
	if nativeLayoutAttribute(found["hidden-sid"], "value") != page.context.SID {
		t.Fatal("hidden SID value was not safely escaped")
	}
	image, err := url.Parse(nativeLayoutAttribute(found["context-image"], "src"))
	if err != nil || image.Path != "/Template/1000/badge.png" || image.Query().Get("v") != "0" || image.Query().Get("name") != page.user.Nickname {
		t.Fatal("native resource context parameters changed")
	}
	literal := found["context-literal"]
	if nativeLayoutAttribute(literal, "class") != "[siteid]" || nativeLayoutAttribute(literal, "data-custom") != "[sid]" || nativeLayoutAttribute(literal, "style") != "--x:[classid]" {
		t.Fatal("non-context style/custom attributes were interpreted as UBB")
	}
	if strings.Contains(out.String(), "<x>") || strings.Contains(out.String(), "<nick&name>") || strings.Contains(out.String(), ".aspx") {
		t.Fatal("unescaped context or legacy target leaked")
	}
}
