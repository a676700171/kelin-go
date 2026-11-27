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
	"time"

	"kelin-go/internal/legacy"
)

func TestOriginalWAPBootstrap(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_bootstrap.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "A70B41835A152E5EA0498D0F625C1FDF4FB36F4F9A06B9347A5A8528857E0FE4" {
		t.Fatal("fixed bootstrap evidence changed")
	}
	type operation struct {
		Name  string      `json:"name"`
		Value legacy.Text `json:"value"`
	}
	var evidence struct {
		Website string `json:"website_sha256"`
		Cases   []struct {
			Input struct {
				Tip, Instance, Host, UA, IP, Forwarded legacy.Text
				SecondTip                              legacy.Text `json:"second_tip"`
				ErrorResult                            legacy.Text `json:"error_result"`
				Failure                                string
				SecondFailure                          string `json:"second_failure"`
				NullRequest                            int    `json:"null_request"`
				NullVariables                          int    `json:"null_variables"`
				NullResponse                           int    `json:"null_response"`
				StopTip                                bool   `json:"stop_tip"`
				StopEnd                                bool   `json:"stop_end"`
			}
			Exception  *string
			Events     []string
			Operations []operation
			HTTPStart  legacy.Text `json:"http_start"`
			UA, IP     legacy.Text
			BLL        string
		}
	}
	if err := json.Unmarshal(raw, &evidence); err != nil || len(evidence.Cases) != 198 || evidence.Website != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" {
		t.Fatal("bootstrap evidence scope or assembly changed", err)
	}
	for n, c := range evidence.Cases {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			text := legacy.TextFromString
			previous, created := &struct{ ID int }{1}, &struct{ ID int }{2}
			member, site := &struct{ ID int }{3}, &struct{ ID int }{4}
			class, wml, css, random := NewWAPClassModel(), &WAPWMLContext{}, &WAPCSSBuffer{Text: text("css")}, legacy.NewFrameworkRandom(1)
			s := &WAPLoadBodyState{SIDReadState: &SIDReadState{SiteID: text("old-site"), SID1: text("token"), UserID: text("1001")},
				HTTPStart: text("old-http_start"), UA: text("old-UA"), IP: text("old-IP"),
				BLL: previous, User: member, Site: site, Class: class, WML: wml, CSS: css, Random: random}
			events, operations := []string{}, []operation{}
			probe, end := errors.New("probe"), errors.New("nonlocal end")
			event := func(name string) error {
				events = append(events, name)
				if c.Input.Failure == name || c.Input.SecondFailure == name {
					return probe
				}
				return nil
			}
			op := func(name string, value legacy.Text) {
				operations = append(operations, operation{Name: name, Value: value})
			}
			closes, requests, variables, responses := 0, 0, 0, 0
			p := WAPBootstrapSteps{
				CloseTip: func() (legacy.Text, error) {
					closes++
					if err := event("close:" + strconv.Itoa(closes)); err != nil {
						return nil, err
					}
					if closes == 1 {
						return c.Input.Tip, nil
					}
					return c.Input.SecondTip, nil
				},
				Config: func(key string) (legacy.Text, error) {
					if err := event("config"); err != nil {
						return nil, err
					}
					op("config", text(key))
					return c.Input.Instance, nil
				},
				NewBLL: func(instance legacy.Text) (any, error) {
					if err := event("new-bll"); err != nil {
						return nil, err
					}
					op("instance", instance)
					return created, nil
				},
				ExceptionText: func(err error) (legacy.Text, error) {
					if !errors.Is(err, probe) {
						t.Fatal("bootstrap catch received wrong error", err)
					}
					return text("error<&>"), event("exception-text")
				},
				FormatError: func(value legacy.Text) (legacy.Text, error) {
					if err := event("format-error"); err != nil {
						return nil, err
					}
					op("error", value)
					return c.Input.ErrorResult, nil
				},
				ShowTip: func(message, url legacy.Text) error {
					if err := event("tip"); err != nil {
						return err
					}
					op("tip", message)
					op("url", url)
					if c.Input.StopTip {
						return end
					}
					return nil
				},
				Request: func() (*WAPLoadInputRequest, error) {
					requests++
					if err := event("request:" + strconv.Itoa(requests)); err != nil {
						return nil, err
					}
					if requests == c.Input.NullRequest {
						return nil, nil
					}
					return &WAPLoadInputRequest{ServerVariables: func() (*WAPLoadInputVariables, error) {
						variables++
						if err := event("variables:" + strconv.Itoa(variables)); err != nil {
							return nil, err
						}
						if variables == c.Input.NullVariables {
							return nil, nil
						}
						return &WAPLoadInputVariables{Get: func(name legacy.Text) (legacy.Text, error) {
							if err := event("get:" + name.String()); err != nil {
								return nil, err
							}
							op("get", name)
							switch name.String() {
							case "HTTP_HOST":
								return c.Input.Host, nil
							case "HTTP_USER_AGENT":
								return c.Input.UA, nil
							case "REMOTE_ADDR":
								return c.Input.IP, nil
							case "HTTP_X_FORWARDED_FOR":
								return c.Input.Forwarded, nil
							default:
								t.Fatal("unexpected bootstrap variable", name)
								return nil, nil
							}
						}}, nil
					}}, nil
				},
				Response: func() (*WAPPageResponse, error) {
					responses++
					if err := event("response:" + strconv.Itoa(responses)); err != nil {
						return nil, err
					}
					if responses == c.Input.NullResponse {
						return nil, nil
					}
					return &WAPPageResponse{
						Set: func(property WAPResponseProperty) error {
							if property.Name != "ContentType" {
								t.Fatal("unexpected bootstrap response property", property)
							}
							if err := event("content-type"); err != nil {
								return err
							}
							op("content-type", property.Text)
							return nil
						},
						Write: func(value legacy.Text) error {
							if err := event("write"); err != nil {
								return err
							}
							op("write", value)
							return nil
						},
						End: func() error {
							if err := event("end"); err != nil {
								return err
							}
							if c.Input.StopEnd {
								return end
							}
							return nil
						},
					}, nil
				},
			}
			continued, err := LoadWAPBootstrap(s, p)
			var exception *string
			if err != nil {
				name := ""
				switch {
				case errors.Is(err, probe):
					name = "System.InvalidOperationException"
				case errors.Is(err, end):
					name = "System.OperationCanceledException"
				case errors.Is(err, legacy.ErrCLRNullString):
					name = "System.NullReferenceException"
				default:
					t.Fatal("unexpected bootstrap error", err)
				}
				exception = &name
			}
			bll := "other"
			if s.BLL == previous {
				bll = "previous"
			} else if s.BLL == created {
				bll = "created"
			}
			if !reflect.DeepEqual(exception, c.Exception) || !reflect.DeepEqual(events, c.Events) || !reflect.DeepEqual(operations, c.Operations) || !reflect.DeepEqual(s.HTTPStart, c.HTTPStart) || !reflect.DeepEqual(s.UA, c.UA) || !reflect.DeepEqual(s.IP, c.IP) || bll != c.BLL || continued != (err == nil && textEqual(c.Input.Tip, "")) {
				t.Fatalf("bootstrap differs: continued=%v err=%v events=%v ops=%v http=%v ua=%v ip=%v bll=%s; original error=%v events=%v ops=%v http=%v ua=%v ip=%v bll=%s", continued, err, events, operations, s.HTTPStart, s.UA, s.IP, bll, c.Exception, c.Events, c.Operations, c.HTTPStart, c.UA, c.IP, c.BLL)
			}
			if s.User != member || s.Site != site || s.Class != class || s.WML != wml || s.CSS != css || s.Random != random || !textEqual(s.SiteID, "old-site") || !textEqual(s.SID1, "token") || !textEqual(s.UserID, "1001") {
				t.Fatal("bootstrap replaced unrelated lifecycle/authentication state")
			}
		})
	}
}

func TestWAPBootstrapPendingAndCloseStopsCombinedSource(t *testing.T) {
	text := legacy.TextFromString
	s := &WAPLoadBodyState{SIDReadState: &SIDReadState{}, BLL: &struct{ ID int }{1}}
	before := s.BLL
	if _, err := LoadWAPBootstrap(s, WAPBootstrapSteps{}); !errors.Is(err, ErrWAPBootstrapPending) {
		t.Fatal("missing close configuration was ignored", err)
	}
	called := false
	p := WAPBootstrapSteps{CloseTip: func() (legacy.Text, error) { return text(""), nil }, ShowTip: func(legacy.Text, legacy.Text) error { called = true; return nil }}
	if _, err := LoadWAPBootstrap(s, p); !errors.Is(err, ErrWAPBootstrapPending) || called || s.BLL != before {
		t.Fatal("pending was swallowed as a database exception", err)
	}
	p.CloseTip = func() (legacy.Text, error) { return text("closed"), nil }
	body := WAPLoadBodySteps{Response: func() (*WAPPageResponse, error) {
		return &WAPPageResponse{Set: func(WAPResponseProperty) error { return nil }, Write: func(legacy.Text) error { return nil }, End: func() error { return nil }}, nil
	}}
	input := WAPLoadInputSteps{Source: WAPLoadSourceSteps{RequestValue: func(legacy.Text) (legacy.Text, error) { called = true; return nil, nil }}}
	if err := LoadWAPLifecycle(s, p, input, WAPLoadDefaultsSteps{}, body, WAPLoadClassSteps{}, WAPLoadCompletionSteps{}); err != nil || called || s.BLL != before {
		t.Fatal("closed lifecycle reached input/deployment/BLL", err)
	}
}

func TestWAPBootstrapWriteReceiverRetainedDuringStaticTipRead(t *testing.T) {
	text := legacy.TextFromString
	s := &WAPLoadBodyState{SIDReadState: &SIDReadState{}}
	first, second := &WAPPageResponse{}, &WAPPageResponse{}
	current, reads := first, 0
	writes := []string{}
	first.Set = func(WAPResponseProperty) error { return nil }
	first.Write = func(legacy.Text) error { writes = append(writes, "first"); return nil }
	second.Write = func(legacy.Text) error { writes = append(writes, "second"); return nil }
	second.End = func() error { writes = append(writes, "end-second"); return nil }
	p := WAPBootstrapSteps{
		CloseTip: func() (legacy.Text, error) {
			reads++
			if reads == 2 {
				current = second
			}
			return text("closed"), nil
		},
		Response: func() (*WAPPageResponse, error) { return current, nil },
	}
	if continued, err := LoadWAPBootstrap(s, p); err != nil || continued || !reflect.DeepEqual(writes, []string{"first", "end-second"}) {
		t.Fatal("Write captured a substituted receiver or End used the old one", continued, err, writes)
	}
}

func TestWAPFullInputConstructsRandomAfterCacheAndBeforeTJ(t *testing.T) {
	text := legacy.TextFromString
	for _, failure := range []string{"", "clear", "constructor", "missing", "null"} {
		t.Run(failure, func(t *testing.T) {
			values, err := legacy.ParseRequestValues("siteid=1000&classid=0&sid=-2-0-0-0-240", nil, "utf-8")
			if err != nil {
				t.Fatal(err)
			}
			s := &WAPLoadBodyState{SIDReadState: &SIDReadState{FID: text("old-fid"), SID1: text(""), TJ: text("")}, R: text("old-r"), Random: legacy.NewFrameworkRandom(7)}
			previous := s.Random
			events := []string{}
			stop := errors.New("probe failure")
			cache := &SIDCacheState{Enabled: text("1"), Interval: text("1"), LastHour: 9}
			source := inputFixtureSource(values, legacy.InputFilter{}, text("wap.site.test"), nil)
			reader := source.RequestValue
			source.RequestValue = func(name legacy.Text) (legacy.Text, error) {
				if textEqual(name, "TJ") {
					events = append(events, "TJ")
				}
				return reader(name)
			}
			p := WAPLoadInputSteps{Source: source, randomRequired: true,
				SID: WAPSIDReadSteps{Session: func() (*WAPLoadTailSession, error) {
					return &WAPLoadTailSession{Get: func(legacy.Text) (*WAPLoadTailObject, error) { return nil, nil }}, nil
				}},
				Prelude: SIDPrelude{Cache: cache, Clock: func() (time.Time, error) {
					events = append(events, "clock")
					return time.Date(2026, 10, 30, 10, 0, 0, 0, legacy.Shanghai()), nil
				}, ClearCache: func(kind SIDCacheKind, site string) error {
					events = append(events, string(kind))
					if site != "0" {
						t.Fatal("cache clear scope changed")
					}
					if failure == "clear" && kind == SIDCacheBBS {
						return stop
					}
					return nil
				}},
				NewRandom: func() (WAPChromeRandom, error) {
					events = append(events, "constructor")
					if failure == "constructor" {
						return nil, stop
					}
					if failure == "null" {
						var random *legacy.FrameworkRandom
						return random, nil
					}
					return chromeTestRandom(func(min, max int) (int, error) {
						events = append(events, "next")
						if min != 5000 || max != 99999 {
							t.Fatal("Random bounds changed")
						}
						return 54321, nil
					}), nil
				},
			}
			if failure == "missing" {
				p.NewRandom = nil
			}
			err = LoadWAPInput(s, p)
			want := []string{"clock", "clock", "ClearDataTemp", "ClearDataArticle", "ClearDataBBS"}
			if failure != "clear" {
				want = append(want, "ClearDataBBSRe", "ClearDataClass")
				if failure != "missing" {
					want = append(want, "constructor")
				}
				if failure == "" {
					want = append(want, "next", "TJ")
				}
			}
			if !reflect.DeepEqual(events, want) || cache.LastHour != 10 {
				t.Fatal("Random construction moved across cache/TJ boundaries", err, events)
			}
			if failure == "" {
				if err != nil || !textEqual(s.R, "54321") || !textEqual(s.FID, "54321") {
					t.Fatal("new Random did not feed the original fields", err)
				}
			} else {
				if !textEqual(s.R, "old-r") || !textEqual(s.FID, "old-fid") || (failure != "null" && s.Random != previous) {
					t.Fatal("failed constructor/cache changed later page state", err)
				}
				if failure == "missing" && !errors.Is(err, ErrWAPLoadInputPending) || failure == "null" && !errors.Is(err, legacy.ErrCLRNullString) || (failure == "clear" || failure == "constructor") && !errors.Is(err, stop) {
					t.Fatal("wrong constructor boundary error", err)
				}
			}
		})
	}
}
