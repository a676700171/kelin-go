package render

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"reflect"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type wapUpperOriginalInput struct {
	Mode, Action, Target                                           string
	Three, Builder, City, Why, Rule, Title, Content, Link, Ad, Web legacy.Text
	At                                                             int
	Fail                                                           bool
	BookNull                                                       bool `json:"book_null"`
	UserNull                                                       bool `json:"user_null"`
	SiteNull                                                       bool `json:"site_null"`
	ClassNull                                                      bool `json:"class_null"`
	AdNull                                                         bool `json:"ad_null"`
	BuilderNull                                                    bool `json:"builder_null"`
	Send, Paid, Free, Left, Topic, IsCheck, IsLock, Click          int64
	Texts                                                          map[string]legacy.Text
}

type wapUpperOriginalCall struct {
	Name string
	Args []any
}

func TestWAPBookViewUpperOriginalASPX(t *testing.T) {
	testWAPBookViewOriginalASPX(t, false)
}

func TestWAPBookViewWholeOriginalASPX(t *testing.T) {
	testWAPBookViewOriginalASPX(t, true)
}

func testWAPBookViewOriginalASPX(t *testing.T, whole bool) {
	path := os.Getenv("KELIN_TEST_BBS_UPPER_ORACLE")
	fixture := "testdata/csharp_wap_bbs_upper_render_v1.json.gz"
	expectedHash, expectedCount := "0cc4cb542de31b51249faa86cf029befd758e23f6fd38aa8fd0c14a827f5dbd7", 413
	if whole {
		path = os.Getenv("KELIN_TEST_BBS_WHOLE_ORACLE")
		fixture = "testdata/csharp_wap_bbs_whole_render_v1.json.gz"
		expectedHash, expectedCount = "01c026b439df662a468f6803123e18f374d6c33d47707fcfe040ef2ace9f429c", 84
	}
	var raw []byte
	var err error
	if path != "" {
		raw, err = os.ReadFile(path)
	} else {
		var compressed []byte
		compressed, err = os.ReadFile(fixture)
		if err == nil {
			var z *gzip.Reader
			z, err = gzip.NewReader(bytes.NewReader(compressed))
			if err == nil {
				raw, err = io.ReadAll(z)
				if closeErr := z.Close(); err == nil {
					err = closeErr
				}
			}
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(raw)
	if hex.EncodeToString(hash[:]) != expectedHash {
		t.Fatal("original upper ASPX evidence changed")
	}
	var receipt struct {
		Version      int
		TemplateHash string `json:"template_sha256"`
		CaseCount    int    `json:"case_count"`
		Cases        []struct {
			Name                                                   string
			WML                                                    bool
			Ended                                                  bool
			Input                                                  wapUpperOriginalInput
			Exception                                              *string
			Body, Response, Web, Why, City, Content, Three, SiteID legacy.Text
			Builders                                               []legacy.Text
			SameBuilder                                            bool `json:"same_builder"`
			SameBook                                               bool `json:"same_book"`
			SameUser                                               bool `json:"same_user"`
			Trace                                                  []wapUpperOriginalCall
		}
	}
	if err := json.Unmarshal(raw, &receipt); err != nil {
		t.Fatal(err)
	}
	if receipt.Version != 1 || receipt.CaseCount != expectedCount || len(receipt.Cases) != expectedCount || receipt.TemplateHash != "C19AEB01176B5D65864411CC3B6B651AA98CFC704C36E646DF4382364BD39893" {
		t.Fatal("original upper template/count changed", receipt.CaseCount)
	}
	for _, c := range receipt.Cases {
		t.Run(c.Name, func(t *testing.T) {
			in := c.Input
			text := legacy.TextFromString
			s := &auth.WAPBookViewState{WAPLoadBodyState: auth.NewWAPHomepageState()}
			s.WML = nil
			s.SiteID, s.ClassID, s.ID, s.LPage, s.SID, s.HTTPStart = in.Texts["siteid"], in.Texts["classid"], in.Texts["id"], in.Texts["lpage"], in.Texts["sid"], in.Texts["http_start"]
			s.Lang, s.Type, s.STypeLink = in.Texts["lang"], in.Texts["type"], in.Texts["stypelink"]
			s.ThreePageType, s.Content, s.LinkURL, s.CurrentPage = in.Three, in.Content, in.Link, 3
			if whole {
				s.Ver = text("2")
				if c.WML {
					s.Ver = text("1")
				}
				pre := text("<NAV>")
				s.PreNextTitle = &pre
				s.ReplyList = (*auth.WAPBBSReplyList)(nil)
				s.Faces, s.FaceImages = nil, nil
				s.ReplyShowInfo, s.R, s.ERROR, s.DownLink = text("<reply-tip>"), text("321"), text("<ERROR>"), text("")
			}
			if !in.BookNull {
				s.Book = &auth.WAPBBSModel{BookTitle: in.Title, BookAuthor: text("author<&>"), BookPub: text("999"), BookClick: in.Click, BookDate: legacy.CLRDateTimeValue{Ticks: 638448479990000000, Kind: 2}, SendMoney: in.Send, HasMoney: in.Paid, FreeMoney: in.Free, FreeLeftMoney: in.Left, FreeRule: in.Rule, Topic: in.Topic, WhyLock: in.Why, IsCheck: in.IsCheck, IsLock: in.IsLock, Suport: 8, Oppose: 9}
			}
			var user *auth.WAPUserModel
			if !in.UserNull {
				user = &auth.WAPUserModel{City: in.City, Expr: 23, Money: 45, MoneyName: text("medals"), IDName: text("role"), IsOnline: text("1"), Sex: 1, LoginTimes: 67, Remark: text("signature<&>")}
			}
			s.ToUser = user
			if !in.SiteNull {
				s.Site = &auth.WAPUserModel{LvlNumer: text("levels"), LvlTimeImg: text("time-images")}
			} else {
				s.Site = (*auth.WAPUserModel)(nil)
			}
			if !in.ClassNull {
				s.Class = &auth.WAPClassModel{Position: text("left"), Name: text("board<&>")}
			} else {
				s.Class = nil
			}
			if !in.AdNull {
				s.Ad = &auth.WAPAdShowModel{ThreeShowTop: in.Ad}
				if whole {
					s.Ad.ThreeShowDown = text("<ad-down>")
				}
			}
			if !in.BuilderNull {
				b := append(legacy.Text{}, in.Builder...)
				s.HTML = &b
			}
			builder, book := s.HTML, s.Book
			builders := []*legacy.Text{s.HTML}
			response := text("response:")
			trace := make([]wapUpperOriginalCall, 0)
			calls := 0
			hook := func(name string, args ...any) error {
				if args == nil {
					args = make([]any, 0)
				}
				trace = append(trace, wapUpperOriginalCall{Name: name, Args: args})
				if name == in.Target {
					calls++
					if calls == in.At {
						switch in.Action {
						case "builder":
							b := text("replacement:")
							builders = append(builders, &b)
							s.HTML = &b
						case "null-builder":
							s.HTML = nil
						case "layout":
							if reflect.DeepEqual(in.Three, text("1")) {
								s.ThreePageType = text("0")
							} else {
								s.ThreePageType = text("1")
							}
						case "siteid":
							s.SiteID = text("changed")
						case "null-book":
							s.Book = nil
						case "null-user":
							s.ToUser = (*auth.WAPUserModel)(nil)
						case "city":
							s.ToUser.(*auth.WAPUserModel).City = nil
						case "locked":
							s.Book.IsLock = 1
						}
						if in.Fail {
							return &WAPBookViewReplyRenderError{Kind: "System.InvalidOperationException"}
						}
					}
				}
				return nil
			}
			value := func(name string, args ...any) (legacy.Text, error) {
				if err := hook(name, args...); err != nil {
					return nil, err
				}
				return text("<" + name + ">"), nil
			}
			p := WAPBookViewUpperRenderSteps{
				ShowWEBView: func(v legacy.Text) (legacy.Text, error) {
					if err := hook("ShowWEB_view", v); err != nil {
						return nil, err
					}
					return in.Web, nil
				},
				GetLang: func(v legacy.Text) (legacy.Text, error) {
					if err := hook("GetLang", v); err != nil {
						return nil, err
					}
					return text("查看贴子"), nil
				},
				Query: func() (legacy.Text, error) {
					if err := hook("GetUrlQueryString"); err != nil {
						return nil, err
					}
					return append(text("bbs/book_view.aspx?siteid=1000&x=中"), 0xd800), nil
				},
				URLEncode: func(v legacy.Text) (legacy.Text, error) {
					if err := hook("UrlEncode", v); err != nil {
						return nil, err
					}
					return text(legacy.URLEncode(v)), nil
				},
				Handle: func(v legacy.Text, e, m int64, ty legacy.Text) (legacy.Text, error) {
					return value("GetHandle", v, e, m, ty)
				},
				Level: func(v legacy.Text, e, m int64, ty legacy.Text) (legacy.Text, error) {
					return value("GetLevl", v, e, m, ty)
				},
				Medal:     func(a, b legacy.Text) (legacy.Text, error) { return value("GetMedal", a, b) },
				Online:    func(a, b, c legacy.Text) (legacy.Text, error) { return value("GetOnline", a, b, c) },
				OLTime:    func(a, b legacy.Text, c int64) (legacy.Text, error) { return value("GetOLtimePic", a, b, c) },
				MyID:      func(a, b legacy.Text) (legacy.Text, error) { return value("GetMyID", a, b) },
				SmallType: func(a, b legacy.Text) (legacy.Text, error) { return value("getSmallTypeName", a, b) },
			}
			var web legacy.Text
			var err error
			begin := WAPBookViewBeginRenderSteps{
				Response: func() (func(legacy.Text) error, error) {
					if err := hook("Response"); err != nil {
						return nil, err
					}
					return func(v legacy.Text) error {
						if err := hook("Write", v); err != nil {
							return err
						}
						response = append(response, v...)
						return nil
					}, nil
				},
				Top: func(v legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) {
					if err := hook("showTop", v, nil); err != nil {
						return nil, err
					}
					return text("<TOP>"), nil
				},
			}
			ended := false
			if whole {
				writer := func(v legacy.Text) error {
					if err := hook("Write", v); err != nil {
						return err
					}
					response = append(response, v...)
					return nil
				}
				tail := WAPBookViewTailRenderSteps{
					Response: func() (func(legacy.Text) error, error) {
						if err := hook("Response"); err != nil {
							return nil, err
						}
						return writer, nil
					},
					Write: func(v legacy.Text) error {
						if err := hook("Literal", v); err != nil {
							return err
						}
						response = append(response, v...)
						return nil
					},
					Clear: func() error {
						if err := hook("Response"); err != nil {
							return err
						}
						if err := hook("Clear"); err != nil {
							return err
						}
						response = legacy.Text{}
						return nil
					},
					End: func() error {
						if err := hook("Response"); err != nil {
							return err
						}
						return hook("End")
					},
					Convert: func(v legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) {
						if err := hook("ToWML", v, nil); err != nil {
							return nil, err
						}
						return viewText(text("<converted>"), v), nil
					},
					Down: func(_ *auth.WAPWMLContext) (legacy.Text, error) {
						if err := hook("showDown", nil); err != nil {
							return nil, err
						}
						return text("<DOWN>"), nil
					},
					GetVS: func(_ *auth.WAPWMLContext) (legacy.Text, error) { return value("GetVS", nil) },
					IndexOf: func(v, needle legacy.Text) (int, error) {
						for i := 0; i+len(needle) <= len(v); i++ {
							if reflect.DeepEqual(v[i:i+len(needle)], needle) {
								return i, nil
							}
						}
						return -1, nil
					},
				}
				ended, err = RenderWAPBookView(s, WAPBookViewRenderSteps{Begin: begin, Upper: p, Replies: WAPBookViewReplyRenderSteps{GetLang: p.GetLang}, Tail: tail})
			} else if in.Mode == "begin" {
				err = BeginWAPBookViewRender(s, begin)
			} else {
				web, err = AppendWAPBookViewUpper(s, c.WML, p)
			}
			var exception string
			if err != nil {
				var kind interface{ CLRType() string }
				if !errors.As(err, &kind) {
					t.Fatal("non-CLR upper failure", err)
				}
				exception = kind.CLRType()
			}
			wantException := ""
			if c.Exception != nil {
				wantException = *c.Exception
			}
			var body, why, city legacy.Text
			if s.HTML != nil {
				body = *s.HTML
			}
			if s.Book != nil {
				why = s.Book.WhyLock
			}
			if u, ok := s.ToUser.(*auth.WAPUserModel); ok && u != nil {
				city = u.City
			}
			gotBuilders := make([]legacy.Text, 0, len(builders))
			for _, b := range builders {
				if b == nil {
					gotBuilders = append(gotBuilders, nil)
				} else {
					gotBuilders = append(gotBuilders, *b)
				}
			}
			normalize := func(v any) any {
				b, e := json.Marshal(v)
				if e != nil {
					t.Fatal(e)
				}
				var out any
				if e = json.Unmarshal(b, &out); e != nil {
					t.Fatal(e)
				}
				return out
			}
			if exception != wantException || !reflect.DeepEqual(body, c.Body) || !reflect.DeepEqual(gotBuilders, c.Builders) || !reflect.DeepEqual(response, c.Response) || !reflect.DeepEqual(why, c.Why) || !reflect.DeepEqual(city, c.City) || !reflect.DeepEqual(s.Content, c.Content) || !reflect.DeepEqual(s.ThreePageType, c.Three) || !reflect.DeepEqual(s.SiteID, c.SiteID) || (s.HTML == builder) != c.SameBuilder || (s.Book == book) != c.SameBook || (s.ToUser == user) != c.SameUser || !reflect.DeepEqual(normalize(trace), normalize(c.Trace)) || !whole && exception == "" && !reflect.DeepEqual(web, c.Web) || whole && ended != c.Ended {
				t.Fatalf("upper differs: exception=%q want=%q body=%v builders=%v response=%v why=%v city=%v trace=%v web=%v", exception, wantException, reflect.DeepEqual(body, c.Body), reflect.DeepEqual(gotBuilders, c.Builders), reflect.DeepEqual(response, c.Response), reflect.DeepEqual(why, c.Why), reflect.DeepEqual(city, c.City), reflect.DeepEqual(normalize(trace), normalize(c.Trace)), reflect.DeepEqual(web, c.Web))
			}
		})
	}
}
