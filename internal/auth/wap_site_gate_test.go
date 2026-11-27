package auth

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

type siteGateOperation struct {
	Kind, Name  string
	Text, Value legacy.Text
	IsNull      bool `json:"is_null"`
	Result      bool
}

func TestOriginalWAPSiteGate(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "csharp_wap_site_gate.json"))
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "3A13FACE9659CABA4B25A06FDE80880B3D02489EBBE95FD91AD7842E4CEFA202" {
		t.Fatal("original site-gate fixture changed")
	}
	var fixture struct {
		WebsiteSHA256 string `json:"website_sha256"`
		ClassSHA256   string `json:"class_sha256"`
		Cases         []struct {
			Input struct {
				C, Open, Ver, Message, Host legacy.Text
				Versions                    []legacy.Text
				NullSite                    bool `json:"null_site"`
				NullHTTP                    int  `json:"null_http"`
				Failure                     string
			}
			Exception  *string
			Events     []string
			Operations []siteGateOperation
			Cookie     struct {
				Value    legacy.Text
				Path     string
				HTTPOnly bool `json:"http_only"`
			}
			SID, SID1 legacy.Text
			SiteSame  bool `json:"site_same"`
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Cases) != 278 || fixture.WebsiteSHA256 != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" || fixture.ClassSHA256 != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" {
		t.Fatal("incomplete original site-gate coverage")
	}
	for n, c := range fixture.Cases {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			text := legacy.TextFromString
			s := &WAPSiteGateState{SIDReadState: &SIDReadState{Ver: c.Input.Ver, SiteID: text("1000"), UserID: text("1000")},
				VersionValues: c.Input.Versions, OpenRedirect: c.Input.Open, IP: text("127.0.0.1"),
				HTTPStart: text("http://LOCAL.test/"), SID2: text("-2-8-0-Nokia-390")}
			// Go strings cannot encode an isolated UTF-16 surrogate.
			s.UA = append(text("agent"), 0xd800)
			s.SID1 = text("original-token")
			if !c.Input.NullSite {
				s.Site = &struct{}{}
			}
			originalSite := s.Site
			cookieValue := text("previous-cookie")
			events, operations := []string{}, []siteGateOperation{}
			failure := errors.New("probe:" + c.Input.Failure)
			event := func(name string) error {
				events = append(events, name)
				if name == c.Input.Failure {
					return failure
				}
				return nil
			}
			observe := func(kind, name string, value legacy.Text) {
				operations = append(operations, siteGateOperation{Kind: kind, Name: name, Text: value})
			}
			cookie := &WAPSiteGateCookie{SetValue: func(value legacy.Text) error {
				if err := event("cookie-value"); err != nil {
					return err
				}
				observe("cookie", "value", value)
				cookieValue = value
				return nil
			}}
			cookies := &WAPSiteGateCookies{Get: func(name legacy.Text) (*WAPSiteGateCookie, error) {
				if err := event("cookie"); err != nil {
					return nil, err
				}
				observe("cookie", "name", name)
				if c.Input.NullHTTP == 3 {
					return nil, nil
				}
				return cookie, nil
			}}
			response := &WAPSiteGateResponse{Cookies: func() (*WAPSiteGateCookies, error) {
				if err := event("cookies"); err != nil {
					return nil, err
				}
				if c.Input.NullHTTP == 2 {
					return nil, nil
				}
				return cookies, nil
			}, Redirect: func(target legacy.Text) error {
				if err := event("redirect"); err != nil {
					return err
				}
				observe("redirect", "target", target)
				return nil
			}}
			steps := WAPSiteGateSteps{
				RequestValue: func(name legacy.Text) (legacy.Text, error) {
					if !textEqual(name, "c") {
						t.Fatal("unexpected request input", name)
					}
					return c.Input.C, event("value:c")
				},
				CheckSite: func(site any, ipUA, userID legacy.Text) (legacy.Text, error) {
					if site != originalSite {
						t.Fatal("changed site-check receiver")
					}
					if err := event("site-check"); err != nil {
						return nil, err
					}
					observe("check", "ip_ua", ipUA)
					observe("check", "user_id", userID)
					operations = append(operations, siteGateOperation{Kind: "site", Name: "site", IsNull: site == nil})
					return c.Input.Message, nil
				},
				Response: func() (*WAPSiteGateResponse, error) {
					if err := event("response"); err != nil {
						return nil, err
					}
					if c.Input.NullHTTP == 1 {
						return nil, nil
					}
					return response, nil
				},
				ShowTip: func(message, url legacy.Text) error {
					if err := event("tip"); err != nil {
						return err
					}
					observe("tip", "message", message)
					observe("tip", "url", url)
					return nil
				},
				StartsWith: func(source, value legacy.Text) (bool, error) {
					if err := event("starts"); err != nil {
						return false, err
					}
					var expected *siteGateOperation
					for i := range c.Operations {
						if c.Operations[i].Kind == "starts" {
							expected = &c.Operations[i]
							break
						}
					}
					if expected == nil || !reflect.DeepEqual(source, expected.Text) || !reflect.DeepEqual(value, expected.Value) {
						t.Fatal("original culture call changed")
					}
					operations = append(operations, *expected)
					return expected.Result, nil
				},
			}
			err := ApplyWAPSiteGate(s, c.Input.Host, steps)
			var exception *string
			if err != nil {
				name := ""
				switch {
				case errors.Is(err, legacy.ErrCLRNullString):
					name = "System.NullReferenceException"
				case errors.Is(err, ErrWAPSiteGateRange):
					name = "System.IndexOutOfRangeException"
				case err == failure:
					name = "System.InvalidOperationException"
				default:
					t.Fatal("unexpected site-gate error", err)
				}
				exception = &name
			}
			if !reflect.DeepEqual(exception, c.Exception) || !reflect.DeepEqual(events, c.Events) || !reflect.DeepEqual(operations, c.Operations) {
				t.Fatalf("error %v/%v; events %v/%v; operations %v/%v", exception, c.Exception, events, c.Events, operations, c.Operations)
			}
			if !reflect.DeepEqual(cookieValue, c.Cookie.Value) || c.Cookie.Path != "/scope" || !c.Cookie.HTTPOnly || !c.SiteSame || s.Site != originalSite || !reflect.DeepEqual(s.SID1, c.SID1) || !textEqual(c.SID, "original-sid") {
				t.Fatal("cookie attributes, SID or site identity changed")
			}
		})
	}
}

func TestWAPSiteGateTerminalTipAndPendingStop(t *testing.T) {
	s := &WAPSiteGateState{SIDReadState: &SIDReadState{Ver: legacy.TextFromString("3")}, OpenRedirect: legacy.TextFromString("1")}
	if err := ApplyWAPSiteGate(s, nil, WAPSiteGateSteps{}); !errors.Is(err, ErrWAPSiteGatePending) {
		t.Fatal("missing c read silently passed", err)
	}
	stop := errors.New("Response.End")
	starts := false
	err := ApplyWAPSiteGate(s, nil, WAPSiteGateSteps{
		RequestValue: func(legacy.Text) (legacy.Text, error) { return legacy.Text{}, nil },
		CheckSite:    func(any, legacy.Text, legacy.Text) (legacy.Text, error) { return legacy.TextFromString("blocked"), nil },
		Response: func() (*WAPSiteGateResponse, error) {
			return &WAPSiteGateResponse{Cookies: func() (*WAPSiteGateCookies, error) {
				return &WAPSiteGateCookies{Get: func(legacy.Text) (*WAPSiteGateCookie, error) {
					return &WAPSiteGateCookie{SetValue: func(legacy.Text) error { return nil }}, nil
				}}, nil
			}}, nil
		},
		ShowTip:    func(legacy.Text, legacy.Text) error { return stop },
		StartsWith: func(legacy.Text, legacy.Text) (bool, error) { starts = true; return true, nil },
	})
	if err != stop || starts {
		t.Fatal("tip termination continued into redirect/account flow", err)
	}
}

func TestWAPSiteGateAcquiresResponseBeforeSecondVersionRead(t *testing.T) {
	values := make([]legacy.Text, 22)
	values[20] = legacy.TextFromString("http://example.test")
	s := &WAPSiteGateState{SIDReadState: &SIDReadState{Ver: legacy.TextFromString("3")}, VersionValues: values, OpenRedirect: legacy.TextFromString("1")}
	reads := 0
	redirected := false
	err := ApplyWAPSiteGate(s, nil, WAPSiteGateSteps{
		RequestValue: func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("o"), nil },
		StartsWith:   func(legacy.Text, legacy.Text) (bool, error) { return true, nil },
		Response: func() (*WAPSiteGateResponse, error) {
			reads++
			s.VersionValues = nil
			return &WAPSiteGateResponse{Redirect: func(legacy.Text) error {
				redirected = true
				return nil
			}}, nil
		},
	})
	if !errors.Is(err, legacy.ErrCLRNullString) || reads != 1 || redirected {
		t.Fatal("redirect reused earlier e[index] value", err)
	}
}
