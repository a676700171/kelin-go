package render

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func loginRenderFrame(t *testing.T, p LoginPage) *auth.WAPLoginState {
	t.Helper()
	s, err := auth.NewWAPLoginState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("0"), nil })
	if err != nil {
		t.Fatal(err)
	}
	tx := legacy.TextFromString
	s.Ver, s.Lang, s.INFO = tx(p.Ver), tx(p.Lang), tx(p.Info)
	s.HTTPStart, s.SiteID, s.ClassID, s.SID = tx(p.HTTPStart), tx(p.SiteID), tx(p.ClassID), tx(p.SID)
	s.BackURL, s.LoginName, s.LoginPass, s.LoginTime = tx(p.BackURL), tx(p.LoginName), tx(p.Password), tx(p.LoginLimit)
	s.PD = p.PD
	s.WML = &auth.WAPWMLContext{Timer: tx("old"), URL: tx("old-url"), Ver: s.Ver, Lang: s.Lang}
	return s
}

func TestWAPLoginRenderFrozenBlank344(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_login_render.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Cases []struct {
			LoginPage
			HTML string `json:"html"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || len(fixture.Cases) != 344 {
		t.Fatal("unchanged original 344-case fixture", err, len(fixture.Cases))
	}
	for index, c := range fixture.Cases {
		t.Run(fmt.Sprint(index), func(t *testing.T) {
			s := loginRenderFrame(t, c.LoginPage)
			var result legacy.Text
			web, vs, down, top := 0, 0, 0, 0
			ended, err := RenderWAPLogin(s, WAPLoginRenderSteps{
				Top: func(title legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
					top++
					if w != s.WML {
						t.Fatal("shared WML lost")
					}
					if c.Info == "OK" && (w.Timer.String() != "2" || !slices.Equal(w.URL, s.BackURL)) {
						t.Fatal("OK timer/URL must precede Top")
					}
					return legacy.TextFromString(blankSiteTop(c.LoginPage)), nil
				},
				WEB: func(class legacy.Text) (legacy.Text, error) {
					web++
					if !slices.Equal(class, s.ClassID) {
						t.Fatal("WEB ClassID changed")
					}
					return legacy.Text{}, nil
				},
				GetVS: func(w *auth.WAPWMLContext) (legacy.Text, error) { vs++; return legacy.Text{}, nil },
				Down: func(w *auth.WAPWMLContext) (legacy.Text, error) {
					down++
					if c.Ver == "1" {
						return legacy.TextFromString("\n</card>\n</wml>"), nil
					}
					return legacy.TextFromString("\n</body>\n</html>"), nil
				},
				Write: func(value legacy.Text) error { result = append(result, value...); return nil },
			})
			if err != nil || ended || result.String() != c.HTML || result.String() != BlankSiteLogin(c.LoginPage) {
				t.Fatalf("full blank pipeline differs: ended=%t err=%v\ngot %q\nwant %q", ended, err, result.String(), c.HTML)
			}
			wantWEB, wantVS := 1, 1
			if c.Ver == "1" {
				wantWEB = 0
			}
			if c.Info == "OK" {
				wantVS = 0
			}
			if top != 1 || down != 1 || web != wantWEB || vs != wantVS {
				t.Fatal("original branch helper counts", top, down, web, vs)
			}
		})
	}
}

func TestWAPLoginRenderCustomOriginalOrderAndUTF16(t *testing.T) {
	p := LoginPage{Ver: "2", Lang: "0", HTTPStart: "/", SiteID: "1000", ClassID: "42", SID: "sid", BackURL: "back"}
	s := loginRenderFrame(t, p)
	s.LoginName = legacy.Text{'x', 0xd800, 'y'}
	var output legacy.Text
	var calls []string
	ended, err := RenderWAPLogin(s, WAPLoginRenderSteps{
		Response: func() (func(legacy.Text) error, error) {
			calls = append(calls, "response")
			return func(v legacy.Text) error { calls = append(calls, "write"); output = append(output, v...); return nil }, nil
		},
		Top: func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) {
			calls = append(calls, "top")
			return legacy.TextFromString("TOP"), nil
		},
		WEB: func(v legacy.Text) (legacy.Text, error) {
			calls = append(calls, "web")
			if v.String() != "42" {
				t.Fatal(v)
			}
			return legacy.TextFromString("RAW"), nil
		},
		Convert: func(v legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
			calls = append(calls, "convert")
			if v.String() != "RAW" || w != s.WML {
				t.Fatal("convert raw/shared context")
			}
			return legacy.Text{'<', '[', 'v', 'i', 'e', 'w', ']', '>', 0xdc00}, nil
		},
		Clear: func() error { calls = append(calls, "clear"); output = nil; return nil },
		End:   func() error { calls = append(calls, "end"); return nil },
		Down:  func(*auth.WAPWMLContext) (legacy.Text, error) { t.Fatal("custom must not call Down"); return nil, nil },
		GetVS: func(*auth.WAPWMLContext) (legacy.Text, error) { t.Fatal("custom must not call GetVS"); return nil, nil },
	})
	want := []string{"response", "top", "write", "web", "response", "clear", "response", "convert", "write", "response", "end"}
	if err != nil || !ended || !slices.Equal(calls, want) {
		t.Fatal("custom lifecycle", ended, err, calls)
	}
	if output[len(output)-1] != 0xdc00 || !slices.Contains(output, uint16(0xd800)) {
		t.Fatal("custom replacement lost unpaired UTF16", output)
	}
	if strings.Contains(output.String(), "WapRegSite.aspx") || strings.Contains(output.String(), "[view]") || strings.Contains(output.String(), "TOP") {
		t.Fatal("custom template suppression/replacement", output.String())
	}
}

func TestWAPLoginRenderOKStillCallsWEBAndNoVS(t *testing.T) {
	s := loginRenderFrame(t, LoginPage{Ver: "2", Lang: "0", Info: "OK", BackURL: "https://external.test/", HTTPStart: "/", SID: "s"})
	var calls []string
	ended, err := RenderWAPLogin(s, WAPLoginRenderSteps{
		Top: func(_ legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
			if w.Timer.String() != "2" || w.URL.String() != s.BackURL.String() {
				t.Fatal("timer not set before Top")
			}
			calls = append(calls, "top")
			return legacy.Text{}, nil
		},
		WEB:   func(legacy.Text) (legacy.Text, error) { calls = append(calls, "web"); return legacy.Text{}, nil },
		GetVS: func(*auth.WAPWMLContext) (legacy.Text, error) { t.Fatal("OK GetVS"); return nil, nil },
		Down: func(*auth.WAPWMLContext) (legacy.Text, error) {
			calls = append(calls, "down")
			return legacy.Text{}, nil
		},
		Write: func(legacy.Text) error { calls = append(calls, "write"); return nil },
	})
	if err != nil || ended || !slices.Equal(calls, []string{"top", "write", "web", "write", "down", "write"}) {
		t.Fatal(ended, err, calls)
	}
}

func TestWAPLoginRenderLazyAndErrorPrefix(t *testing.T) {
	sentinel := errors.New("renderer helper failure")
	s := loginRenderFrame(t, LoginPage{Ver: "2", Lang: "0"})
	writes, web, clear := 0, 0, 0
	_, err := RenderWAPLogin(s, WAPLoginRenderSteps{
		Top: func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return legacy.TextFromString("TOP"), nil },
		WEB: func(legacy.Text) (legacy.Text, error) { web++; return legacy.TextFromString("custom"), nil },
		GetLang: func(value legacy.Text) (legacy.Text, error) {
			if strings.HasPrefix(value.String(), "\u7528\u6237ID/") {
				return nil, sentinel
			}
			return legacy.TextFromString(getLang(value.String(), "0")), nil
		},
		Write: func(legacy.Text) error { writes++; return nil },
		Clear: func() error { clear++; return nil },
	})
	if !errors.Is(err, sentinel) || writes != 1 || web != 1 || clear != 0 {
		t.Fatal("independent builder must finish before custom Clear", err, writes, web, clear)
	}
	top := 0
	_, err = RenderWAPLogin(s, WAPLoginRenderSteps{Response: func() (func(legacy.Text) error, error) { return nil, nil }, Top: func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { top++; return legacy.Text{}, nil }})
	var native *WAPLoginRenderError
	if !errors.As(err, &native) || native.Kind != "System.NullReferenceException" || top != 1 {
		t.Fatal("Response receiver captured before evaluating Top, dereferenced afterward", err, top)
	}
}

func TestWAPLoginRenderMAXLOGINHTMLDoesNotTranslateMessage(t *testing.T) {
	s := loginRenderFrame(t, LoginPage{Ver: "2", Lang: "2", Info: "MAXLOGIN", LoginLimit: "3"})
	_, err := RenderWAPLogin(s, WAPLoginRenderSteps{
		GetLang: func(value legacy.Text) (legacy.Text, error) {
			if strings.HasPrefix(value.String(), "*\u767b\u5f55\u5931\u8d25") {
				t.Fatal("HTML MAXLOGIN does not call GetLang")
			}
			return legacy.TextFromString(getLang(value.String(), "2")), nil
		},
		Top:   func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return legacy.Text{}, nil },
		Down:  func(*auth.WAPWMLContext) (legacy.Text, error) { return legacy.Text{}, nil },
		WEB:   func(legacy.Text) (legacy.Text, error) { return legacy.Text{}, nil },
		GetVS: func(*auth.WAPWMLContext) (legacy.Text, error) { return legacy.Text{}, nil },
		Write: func(legacy.Text) error { return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
}
