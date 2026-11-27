package auth

import (
	"encoding/xml"
	"errors"
	"io"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"golang.org/x/net/html"
	"kelin-go/internal/legacy"
)

type nativeRecordPasswordResponse struct {
	body string
	end  error
}

func (r *nativeRecordPasswordResponse) WriteObject(b *WAPTextBuffer) error {
	r.body += b.Text.String()
	return nil
}
func (r *nativeRecordPasswordResponse) WriteString(s legacy.Text) error {
	r.body += s.String()
	return nil
}
func (r *nativeRecordPasswordResponse) End() error { return r.end }

func nativeRecordPasswordPrompt(t *testing.T, targets *WAPNativePasswordTargets, ver, sid string) string {
	t.Helper()
	x := legacy.TextFromString
	response := &nativeRecordPasswordResponse{end: errors.New("password prompt ended")}
	state := &WAPMessageState{Ver: x(ver), SID: x(sid), ClassID: x("9")}
	err := ShowWAPNeedPassword(state, x("tip"), x("/ignored.html?gomod=delete&action=save&backurl=secret"), WAPMessageSteps{
		NativePasswordTargets: targets,
		URLtoWAP: func(legacy.Text) (legacy.Text, error) {
			t.Fatal("native prompt parsed untrusted back URL")
			return nil, nil
		},
		GetLang: func(legacy.Text) (legacy.Text, error) { return x("label"), nil },
		Top: func(legacy.Text, *WAPWMLContext) (*WAPTextBuffer, error) {
			return &WAPTextBuffer{}, nil
		},
		Down:     func(*WAPWMLContext) (*WAPTextBuffer, error) { return &WAPTextBuffer{}, nil },
		View:     func(legacy.Text) (legacy.Text, error) { return x(""), nil },
		Response: func() (WAPMessageResponse, error) { return response, nil },
	})
	if err != response.end {
		t.Fatal("prompt did not preserve terminal response", err)
	}
	return response.body
}

func TestWAPNativePasswordTargetsDefaultOutputUnchanged(t *testing.T) {
	targets, err := NewWAPNativePasswordTargets("/link/modify.html", "/", 1000, 9)
	if err != nil || targets.SubmitURL().String() != "/link/modify.html?siteid=1000&classid=9" {
		t.Fatal(targets, err)
	}
	for _, tc := range []struct{ ver, want string }{
		{"4", `<div class="title">label</div><div class="tip">tip</div><div class="subtitle"><form name="go" action="/link/modify.html" method="post">` +
			"\u8f93\u5165\u5bc6\u7801:<br/><input type=\"password\" name=\"needpassword\" value=\"\"/><br/>" +
			`<input type="hidden" name="siteid" value="1000" /><input type="hidden" name="classid" value="9" /><input type="hidden" name="sid" value="token" />` +
			"<input type=\"submit\" name=\"go\" value=\"\u786e\u5b9a\"/></form></div><div class=\"mylink\"><a href=\"/?siteid=1000&amp;classid=0\">label</a></div>"},
		{"1", "<p>tip\u8f93\u5165\u5bc6\u7801:<br/><input type=\"password\" name=\"needpassword\"/><br/>" +
			`<anchor><go href="/link/modify.html?siteid=1000&amp;classid=9" method="post" accept-charset="utf-8"><postfield name="needpassword" value="$(needpassword)" /><postfield name="sid" value="token" /></go>label</anchor><br/><a href="/?siteid=1000&amp;classid=0">label</a></p>`},
	} {
		t.Run(tc.ver, func(t *testing.T) {
			if got := nativeRecordPasswordPrompt(t, targets, tc.ver, "token"); got != tc.want {
				t.Fatalf("default native output changed\ngot: %s\nwant: %s", got, tc.want)
			}
		})
	}
}

func TestWAPNativePasswordRecordTargetsRejectInvalidContext(t *testing.T) {
	for _, tc := range []struct {
		name, submit, home    string
		site, class, id, page int64
	}{
		{"zero-id", "/link/modify.html", "/", 1000, 9, 0, 1},
		{"negative-id", "/link/modify.html", "/", 1000, 9, -1, 1},
		{"zero-page", "/link/modify.html", "/", 1000, 9, 42, 0},
		{"negative-page", "/link/modify.html", "/", 1000, 9, 42, -1},
		{"zero-site", "/link/modify.html", "/", 0, 9, 42, 1},
		{"negative-class", "/link/modify.html", "/", 1000, -1, 42, 1},
		{"relative", "link/modify.html", "/", 1000, 9, 42, 1},
		{"external", "https://host/link/modify.html", "/", 1000, 9, 42, 1},
		{"scheme-relative", "//host/modify.html", "/", 1000, 9, 42, 1},
		{"old-extension", "/link/modify.aspx", "/", 1000, 9, 42, 1},
		{"query", "/link/modify.html?action=save", "/", 1000, 9, 42, 1},
		{"fragment", "/link/modify.html#save", "/", 1000, 9, 42, 1},
		{"traversal", "/link/../modify.html", "/", 1000, 9, 42, 1},
		{"encoded", "/link/%2fmodify.html", "/", 1000, 9, 42, 1},
		{"home-query", "/link/modify.html", "/?backurl=secret", 1000, 9, 42, 1},
		{"home-external", "/link/modify.html", "//host/home.html", 1000, 9, 42, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := NewWAPNativePasswordRecordTargets(tc.submit, tc.home, tc.site, tc.class, tc.id, tc.page)
			if got != nil || !errors.Is(err, ErrWAPMessageQuery) {
				t.Fatal("invalid read context accepted", got, err)
			}
		})
	}
}

func TestWAPNativePasswordRecordPromptPreservesOnlyReadContext(t *testing.T) {
	targets, err := NewWAPNativePasswordRecordTargets("/link/modify.html", "/home.html", 1000, 9, 42, 3)
	if err != nil {
		t.Fatal(err)
	}
	wantQuery := url.Values{"siteid": {"1000"}, "classid": {"9"}, "id": {"42"}, "page": {"3"}}
	submit, err := url.Parse(targets.SubmitURL().String())
	if err != nil || submit.Path != "/link/modify.html" || !reflect.DeepEqual(submit.Query(), wantQuery) {
		t.Fatal("record URL lost or widened read context", submit, err)
	}
	for _, ver := range []string{"4", "1"} {
		t.Run(ver, func(t *testing.T) {
			body := nativeRecordPasswordPrompt(t, targets, ver, `token&"<`)
			for _, denied := range []string{"gomod", "delete", "backurl", "secret", `name="action"`} {
				if strings.Contains(body, denied) {
					t.Fatal("prompt replayed arbitrary write context", denied)
				}
			}
			fields := url.Values{}
			var action, method, home string
			if ver == "1" {
				decoder := xml.NewDecoder(strings.NewReader(body))
				for {
					token, err := decoder.Token()
					if err == io.EOF {
						break
					}
					if err != nil {
						t.Fatal("invalid WML prompt", err)
					}
					if start, ok := token.(xml.StartElement); ok {
						attrs := map[string]string{}
						for _, attr := range start.Attr {
							attrs[attr.Name.Local] = attr.Value
						}
						switch start.Name.Local {
						case "go":
							action, method = attrs["href"], attrs["method"]
						case "postfield":
							fields.Add(attrs["name"], attrs["value"])
						case "a":
							home = attrs["href"]
						}
					}
				}
				parsed, err := url.Parse(action)
				if err != nil || parsed.Path != submit.Path || !reflect.DeepEqual(parsed.Query(), wantQuery) {
					t.Fatal("WML submit URL mismatch", action, err)
				}
				if !reflect.DeepEqual(fields, url.Values{"id": {"42"}, "page": {"3"}, "sid": {`token&"<`}, "needpassword": {"$(needpassword)"}}) {
					t.Fatal("WML postfield context mismatch", fields)
				}
			} else {
				doc, err := html.Parse(strings.NewReader(body))
				if err != nil {
					t.Fatal(err)
				}
				var walk func(*html.Node)
				walk = func(node *html.Node) {
					if node.Type == html.ElementNode {
						attrs := map[string]string{}
						for _, attr := range node.Attr {
							attrs[attr.Key] = attr.Val
						}
						switch node.Data {
						case "form":
							action, method = attrs["action"], attrs["method"]
						case "input":
							if attrs["type"] == "hidden" {
								fields.Add(attrs["name"], attrs["value"])
							}
						case "a":
							home = attrs["href"]
						}
					}
					for child := node.FirstChild; child != nil; child = child.NextSibling {
						walk(child)
					}
				}
				walk(doc)
				if action != submit.Path || !reflect.DeepEqual(fields, url.Values{"siteid": {"1000"}, "classid": {"9"}, "id": {"42"}, "page": {"3"}, "sid": {`token&"<`}}) {
					t.Fatal("HTML form context mismatch", action, fields)
				}
			}
			if method != "post" || home != "/home.html?siteid=1000&classid=0" {
				t.Fatal("prompt method/home changed", method, home)
			}
		})
	}
}
