package auth

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

type messageSnapshot struct {
	Text      map[string]legacy.Text `json:"text"`
	Numbers   map[string]int64       `json:"numbers"`
	SiteSame  bool                   `json:"site_same"`
	UserSame  bool                   `json:"user_same"`
	ClassSame bool                   `json:"class_same"`
	SiteNull  bool                   `json:"site_null"`
	UserNull  bool                   `json:"user_null"`
	ClassNull bool                   `json:"class_null"`
}

func snapshotWAPMessage(s *WAPMessageState) *messageSnapshot {
	if s.WML == nil {
		return nil
	}
	w := s.WML
	out := &messageSnapshot{Text: map[string]legacy.Text{}, Numbers: map[string]int64{}, SiteSame: w.Site == s.Site, UserSame: w.User == s.User, ClassSame: w.Class == s.Class, SiteNull: w.Site == nil, UserNull: w.User == nil, ClassNull: w.Class == nil}
	v := reflect.ValueOf(w).Elem()
	for i := 0; i < v.NumField(); i++ {
		name := v.Type().Field(i).Tag.Get("legacy")
		if v.Field(i).Type() == reflect.TypeOf(legacy.Text{}) {
			out.Text[name] = v.Field(i).Interface().(legacy.Text)
		} else if v.Field(i).Kind() == reflect.Int64 {
			out.Numbers[name] = v.Field(i).Int()
		}
	}
	return out
}

type messageOracleCase struct {
	Method, Failure, Result          string
	Ver, Lang, Error, Back, Template legacy.Text
	Site, Top, Down                  legacy.Text
	Reuse                            bool `json:"reuse"`
	WMLSame                          bool `json:"wml_same"`
	ObjectProfile                    int  `json:"object_profile"`
	EndReturns                       bool `json:"end_returns"`
	Exception                        *string
	Events                           []string
	Calls                            []struct {
		Name    string
		Text    legacy.Text
		Context json.RawMessage
	}
	Context *messageSnapshot
}

// Explicit callbacks model the intercepted response overloads, not Gin HTTP.
type messageTestResponse struct {
	write func(legacy.Text, string) error
	end   func() error
}

func (r messageTestResponse) WriteObject(b *WAPTextBuffer) error { return r.write(b.Text, "object") }
func (r messageTestResponse) WriteString(s legacy.Text) error    { return r.write(s, "string") }
func (r messageTestResponse) End() error                         { return r.end() }

func TestOriginalWAPMessages(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_message.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "7FEF4C40283A5AAAD38676CEBE96F2376DEBDD703BFCBE11B292DD68B51B2714" {
		t.Fatal(err)
	}
	var fixture struct {
		Cases []messageOracleCase
	}
	if err = json.Unmarshal(raw, &fixture); err != nil || len(fixture.Cases) != 872 {
		t.Fatal("original message evidence incomplete", err)
	}
	probeError, endError := errors.New("probe failure"), errors.New("terminal response")
	for i, c := range fixture.Cases {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			text := legacy.TextFromString
			s := &WAPMessageState{Ver: c.Ver, Lang: c.Lang, CS: text("page:cs"), MyUA: text("page:myua"), Width: text("page:width"), SiteID: c.Site, ClassID: text("7"), Nickname: text("page:nickname"), UserID: text("page:userid"), SID: text("token-4-0-0-0-390"), SID1: text("token"), SID2: text("-4-0-0-0-390"), HTTPStart: text("http://site.test/"), IP: text("page:IP"), UA: text("page:UA"), GlobalTop: legacy.Text{}, GlobalDown: legacy.Text{}, CSS: &WAPCSSBuffer{Text: append(text("page-css"), 0xd800)}}
			// Opaque reference identities are preserved without a substitute user.
			type model struct{ Name, Level legacy.Text }
			if c.ObjectProfile != 1 {
				name := text("site[view][classname]<&")
				if c.ObjectProfile == 4 {
					name = nil
				}
				s.Site = &model{Name: name}
			}
			if c.ObjectProfile != 2 {
				level := text("00")
				if c.ObjectProfile == 5 {
					level = nil
				}
				s.User = &model{Level: level}
			}
			if c.ObjectProfile != 3 {
				s.Class = &model{}
			}
			if c.ObjectProfile == 6 {
				s.CSS = nil
			}
			if c.Reuse {
				s.WML = &WAPWMLContext{}
				v := reflect.ValueOf(s.WML).Elem()
				for i := 0; i < v.NumField(); i++ {
					field := v.Field(i)
					if field.Type() == reflect.TypeOf(legacy.Text{}) {
						field.Set(reflect.ValueOf(text("old:" + v.Type().Field(i).Tag.Get("legacy"))))
					} else if field.Kind() == reflect.Int64 {
						field.SetInt(987)
					}
				}
			}
			initial := s.WML
			events, call := []string{}, 0
			counts := map[string]int{}
			event := func(name string) error {
				events = append(events, name)
				if c.Failure == name {
					return probeError
				}
				return nil
			}
			number := func(name string) string {
				counts[name]++
				return name + ":" + strconv.Itoa(counts[name])
			}
			record := func(name string, value legacy.Text, context bool) json.RawMessage {
				if call >= len(c.Calls) {
					t.Fatalf("unobserved original call %s", name)
				}
				observed := c.Calls[call]
				call++
				if observed.Name != name || !reflect.DeepEqual(observed.Text, value) {
					t.Fatalf("call %d differs: %s / %s, input %v / %v", call, name, observed.Name, value, observed.Text)
				}
				if context {
					var expected *messageSnapshot
					if err := json.Unmarshal(observed.Context, &expected); err != nil {
						t.Fatal(err)
					}
					if got := snapshotWAPMessage(s); !reflect.DeepEqual(got, expected) {
						t.Fatalf("WML context at %s differs: got %#v, expected %#v", name, got, expected)
					}
				}
				return observed.Context
			}
			checkWML := func(w *WAPWMLContext) {
				if w != s.WML {
					t.Fatal("rendering dependency received a different WML object")
				}
			}
			p := WAPMessageSteps{
				ObserveContext: func(name string) { events = append(events, name) },
				URL: func() (legacy.Text, error) {
					record("url", nil, true)
					url := text("page-url?x=1&sid=old")
					if c.ObjectProfile == 7 {
						url = nil
					}
					return url, event("url")
				},
				GetLang: func(title legacy.Text) (legacy.Text, error) {
					name := number("lang")
					record(name, title, true)
					if err := event(name); err != nil {
						return nil, err
					}
					parts := splitUnits(title, '|')
					n, err := legacy.ParseInt64(s.Lang.String())
					if s.Lang != nil && err == nil && n >= 0 && n <= 2147483647 && n < int64(len(parts)) {
						return parts[n], nil
					}
					if len(parts) > 2 {
						return parts[2], nil
					}
					return parts[0], nil
				},
				URLtoWAP: func(value legacy.Text) (legacy.Text, error) {
					record("urlwap", value, false)
					return value.Replace("&amp;", "\uff3e").Replace("&", "\uff3e").Replace("\uff3e", "&amp;"), event("urlwap")
				},
				Top: func(title legacy.Text, w *WAPWMLContext) (*WAPTextBuffer, error) {
					checkWML(w)
					record("top", title, false)
					var buffer *WAPTextBuffer
					if c.Top != nil {
						buffer = &WAPTextBuffer{Text: c.Top}
					}
					return buffer, event("top")
				},
				Down: func(w *WAPWMLContext) (*WAPTextBuffer, error) {
					checkWML(w)
					var buffer *WAPTextBuffer
					if c.Down != nil {
						buffer = &WAPTextBuffer{Text: c.Down}
					}
					return buffer, event("down")
				},
				ToWML: func(value legacy.Text, w *WAPWMLContext) (legacy.Text, error) {
					checkWML(w)
					name := number("wml")
					record(name, value, false)
					return concatWAPGateText(text("[WML:"), value, text("]")), event(name)
				},
				List: func(column legacy.Text) (legacy.Text, error) {
					record("list", column, true)
					return c.Template, event("list")
				},
				View: func(column legacy.Text) (legacy.Text, error) {
					record("view", column, true)
					return c.Template, event("view")
				},
				IndexOf: func(source, value legacy.Text) (int, error) {
					record("index", source, false)
					if err := event("index"); err != nil {
						return 0, err
					}
					// Observe and validate the original CLR search operands/result.
					// This proves orchestration, not a general Go culture search.
					var index int
					if err := json.Unmarshal(record("index-result", value, false), &index); err != nil {
						t.Fatal(err)
					}
					return index, nil
				},
				Response: func() (WAPMessageResponse, error) {
					err := event(number("response"))
					return messageTestResponse{
						write: func(value legacy.Text, overload string) error {
							name := number("write")
							record(name+":"+overload, value, false)
							return event(name)
						},
						end: func() error {
							if err := event("end"); err != nil {
								return err
							}
							if !c.EndReturns {
								return endError
							}
							return nil
						},
					}, err
				},
				SiteName:     func(site any) (legacy.Text, error) { return site.(*model).Name, nil },
				ManagerLevel: func(user any) (legacy.Text, error) { return user.(*model).Level, nil },
				ExceptionText: func(err error) (legacy.Text, error) {
					if err == nil {
						t.Fatal("catch received no exception")
					}
					return text("[EXCEPTION]"), event("exception-text")
				},
				Diagnose: func(value legacy.Text) (legacy.Text, error) {
					record("diagnose", value, false)
					return text("[DIAGNOSTIC]"), event("diagnose")
				},
			}
			var err error
			if c.Method == "ShowTipInfo" {
				err = ShowWAPTipInfo(s, c.Error, c.Back, p)
			} else if c.Method == "ShowNeedPassword" {
				err = ShowWAPNeedPassword(s, c.Error, c.Back, p)
			} else {
				t.Fatal("unknown original method", c.Method)
			}
			result, exception := "returned", ""
			if errors.Is(err, endError) {
				result = "ended"
			} else if err != nil {
				result = "error"
				switch {
				case errors.Is(err, probeError):
					exception = "System.InvalidOperationException"
				case errors.Is(err, legacy.ErrCLRNullString), errors.Is(err, ErrWAPMessageModel):
					exception = "System.NullReferenceException"
				case errors.Is(err, ErrWAPMessageRange):
					exception = "System.ArgumentOutOfRangeException"
				case errors.Is(err, ErrWAPMessageQuery):
					exception = "System.IndexOutOfRangeException"
				default:
					t.Fatal("unclassified error", err)
				}
			}
			expectedException := ""
			if c.Exception != nil {
				expectedException = *c.Exception
			}
			if result != c.Result || exception != expectedException || !reflect.DeepEqual(events, c.Events) || call != len(c.Calls) {
				t.Fatalf("result %s/%s expected %s/%s; calls %d/%d; events %v / %v", result, exception, c.Result, expectedException, call, len(c.Calls), events, c.Events)
			}
			if !reflect.DeepEqual(snapshotWAPMessage(s), c.Context) || (initial == s.WML) != c.WMLSame {
				t.Fatalf("final WML state/identity differs: %#v / %#v", snapshotWAPMessage(s), c.Context)
			}
		})
	}
}

func TestWAPMessageEmptyDoesNotPrepareOrEnd(t *testing.T) {
	for _, value := range []legacy.Text{nil, {}} {
		if err := ShowWAPTipInfo(nil, value, nil, WAPMessageSteps{}); err != nil {
			t.Fatal("empty original tip must return before context/dependencies", err)
		}
	}
	if err := ShowWAPTipInfo(&WAPMessageState{}, legacy.TextFromString("x"), nil, WAPMessageSteps{}); !errors.Is(err, ErrWAPMessagePending) {
		t.Fatal("missing rendering dependencies must not produce fake success", err)
	}
}

func TestWAPMessageReplacementUTF16(t *testing.T) {
	value := legacy.Text{'x', 0xd800, 0xdc00}
	got := replaceWAPMessageText(legacy.TextFromString("[view]|[view]|[classname]"), "[view]", value)
	want := concatWAPGateText(value, legacy.Text{'|'}, value, legacy.TextFromString("|[classname]"))
	if !reflect.DeepEqual(got, want) {
		t.Fatal("message replacement changed original UTF-16 units", got)
	}
	if got := replaceWAPMessageText(legacy.TextFromString("[classname]"), "[classname]", nil); got == nil || len(got) != 0 {
		t.Fatal("null replacement must become non-null empty")
	}
}
