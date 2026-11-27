package auth

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type indexPageColumnEvidence struct {
	ID, Parent                                    int64
	Name, Position, Image, Intro, Down, Row, Path legacy.Text
	SiteList                                      int64
}

func indexPageColumn(image, intro, path legacy.Text, sitelist int64) *WAPIndexClass {
	return &WAPIndexClass{ID: 42, ParentID: 19, Name: legacy.TextFromString("column<&"), Position: legacy.TextFromString("right"), Image: image, UpTip: intro, DownTip: legacy.TextFromString("down-tip"), RowRemark: legacy.TextFromString("row-root"), SiteList: sitelist, TypePath: path}
}

func indexPageRows(profile int) []*WAPIndexClass {
	if profile < 0 {
		return nil
	}
	rows := make([]*WAPIndexClass, 0, 3)
	if profile == 0 {
		return rows
	}
	if profile == 3 {
		return append(rows, nil)
	}
	count := 1
	if profile == 4 {
		count = 3
	}
	for i := 0; i < count; i++ {
		row := indexPageColumn(legacy.TextFromString("unused"), legacy.TextFromString("unused"), legacy.TextFromString("bbs/index.aspx"), 0)
		row.ID, row.Name, row.RowRemark = int64(51+i), legacy.TextFromString("child"+strconv.Itoa(i)), legacy.TextFromString("[row"+strconv.Itoa(i)+"]")
		if profile == 2 || profile == 4 && i == 0 {
			row.Hidden = 1
		}
		if profile == 5 {
			row.Name, row.RowRemark, row.TypePath = nil, nil, nil
		}
		rows = append(rows, row)
	}
	return rows
}

func TestOriginalWAPIndexPageLoad(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_index_page_utf16.json")
	if err != nil {
		t.Fatal(err)
	}
	var evidence struct {
		AssemblySHA256 string `json:"assembly_sha256"`
		Cases          []struct {
			Input struct {
				Ver, Site, Column, User, Open, Template, Image, Intro, Path legacy.Text
			}
			Rows, Cached, SiteList, Render int
			ClassNull                      bool `json:"class_null"`
			SiteNull                       bool `json:"site_null"`
			BuilderNull                    bool `json:"builder_null"`
			WMLNull                        bool `json:"wml_null"`
			Failure                        string
			Exception                      *string
			Events                         []string
			Operations                     []struct {
				Kind                  string
				Source, Result, Value legacy.Text
				Starts                bool
			}
			Conversions []struct {
				Text    legacy.Text
				WMLNull bool `json:"wml_null"`
			}
			Body, Output      legacy.Text
			ColumnAfter       *indexPageColumnEvidence `json:"column_after"`
			ChildrenFromFetch bool                     `json:"children_from_fetch"`
			CacheContains     bool                     `json:"cache_contains"`
			CacheFromFetch    bool                     `json:"cache_from_fetch"`
		}
	}
	if err = json.Unmarshal(raw, &evidence); err != nil || len(evidence.Cases) != 947 || evidence.AssemblySHA256 != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" {
		t.Fatal("original homepage page evidence incomplete or assembly changed", err)
	}
	probeError := errors.New("probe boundary failure")
	for _, live := range []bool{false, true} {
		for i, c := range evidence.Cases {
			t.Run("live="+strconv.FormatBool(live)+"/"+strconv.Itoa(i), func(t *testing.T) {
				text := legacy.TextFromString
				s := WAPIndexPageState{Version: c.Input.Ver, SiteID: c.Input.Site, ClassID: c.Input.Column, UserID: c.Input.User, SID: text("token-4-0-0-0-390"), Nickname: text("nick<&"), HTTPStart: text("http://site.test/"), Output: text("initial"), Children: indexPageRows(4)}
				column := indexPageColumn(c.Input.Image, c.Input.Intro, c.Input.Path, int64(c.SiteList))
				if !c.ClassNull {
					s.Class = column
				}
				if !c.SiteNull {
					s.Site = &WAPIndexSite{Name: text("site<&"), Position: text("left"), Image: c.Input.Image, UpTip: c.Input.Intro, DownTip: text("site-down"), RowRemark: text("site-row"), SiteList: int64(c.SiteList)}
				}
				if !c.BuilderNull {
					body := text("seed:")
					s.Body = &body
				}
				fetchRows, cacheRows := indexPageRows(c.Rows), indexPageRows(c.Cached)
				contains, key := c.Cached >= -1, concatWAPGateText(s.SiteID, s.ClassID)
				events, operation, conversions := []string{}, 0, 0
				event := func(value string) error {
					events = append(events, value)
					if strings.SplitN(value, ":", 2)[0] == c.Failure {
						return probeError
					}
					return nil
				}
				observe := func(kind string, source, value legacy.Text) (legacy.Text, bool, error) {
					if err := event(kind); err != nil {
						return nil, false, err
					}
					if operation >= len(c.Operations) {
						t.Fatal("unobserved homepage page culture operation")
					}
					o := c.Operations[operation]
					operation++
					if o.Kind != kind || !reflect.DeepEqual(source, o.Source) || !reflect.DeepEqual(value, o.Value) {
						t.Fatal("homepage page culture input differs", kind, source, value, o)
					}
					return o.Result, o.Starts, nil
				}
				cache := &WAPIndexCache{
					Get: func(k legacy.Text) ([]*WAPIndexClass, error) {
						if !reflect.DeepEqual(k, key) {
							t.Fatal("original raw site+column cache key changed", k, key)
						}
						if err := event("cache-get:" + k.String()); err != nil {
							return nil, err
						}
						if contains {
							return cacheRows, nil
						}
						return nil, nil
					},
					Add: func(k legacy.Text, rows []*WAPIndexClass) error {
						if !reflect.DeepEqual(k, key) {
							t.Fatal("original cache Add key changed", k, key)
						}
						if err := event("cache-add:" + k.String()); err != nil {
							return err
						}
						if contains {
							return errors.New("original duplicate cache key")
						}
						contains, cacheRows = true, rows
						return nil
					},
				}
				p := WAPIndexPageSteps{
					OpenCache: func() (legacy.Text, error) { return c.Input.Open, event("cache-open") },
					Cache: func() (*WAPIndexCache, error) {
						if err := event("cache-map"); err != nil {
							return nil, err
						}
						if c.Cached == -3 {
							return nil, nil
						}
						return cache, nil
					},
					Children: func(site, column int64) ([]*WAPIndexClass, error) {
						return fetchRows, event("children:" + strconv.FormatInt(site, 10) + ":" + strconv.FormatInt(column, 10))
					},
					Template: func() (legacy.Text, error) { return c.Input.Template, event("template") },
					Lower: func(source legacy.Text) (legacy.Text, error) {
						result, _, err := observe("lower", source, nil)
						return result, err
					},
					StartsWith: func(source, value legacy.Text) (bool, error) {
						_, starts, err := observe("starts", source, value)
						return starts, err
					},
					Query: func() (legacy.Text, error) { return text("wapindex.aspx?siteid=1000&classid=7"), event("query") },
					Charge: func(key, query, back legacy.Text) error {
						return event("charge:" + key.String() + ":" + query.String() + ":" + back.String())
					},
					Path:  func(path legacy.Text) error { return event("path:" + path.String()) },
					Visit: func(value legacy.Text) error { return event("visit:" + value.String()) },
					Lang: func(value legacy.Text) (legacy.Text, error) {
						return concatWAPGateText(text("lang("), value, text(")")), event("lang:" + value.String())
					},
					Top: func(title legacy.Text) (legacy.Text, error) {
						if err := event("top:" + title.String()); err != nil {
							return nil, err
						}
						if c.Render == 1 {
							return nil, nil
						}
						return concatWAPGateText(text("top("), title, text(")")), nil
					},
					Down: func() (legacy.Text, error) {
						if err := event("down"); err != nil {
							return nil, err
						}
						if c.Render == 2 {
							return nil, nil
						}
						return text("down"), nil
					},
					Convert: func(value legacy.Text) (legacy.Text, error) {
						if err := event("convert"); err != nil {
							return nil, err
						}
						if conversions >= len(c.Conversions) {
							t.Fatal("unobserved homepage ToWML input")
						}
						observed := c.Conversions[conversions]
						conversions++
						if !reflect.DeepEqual(value, observed.Text) || observed.WMLNull != c.WMLNull {
							t.Fatal("original ToWML input differs", value, observed)
						}
						if c.Render == 3 {
							return nil, nil
						}
						return concatWAPGateText(text("converted("), value, text(")")), nil
					},
				}
				var full *WAPLoadBodyState
				var fullColumn *WAPClassModel
				var fullFetch, fullCache *WAPClassList
				var err error
				if !live {
					err = LoadWAPIndex(&s, p)
				} else {
					fullColumn = indexFullFixtureColumn(s.Class)
					full = &WAPLoadBodyState{SIDReadState: &SIDReadState{Ver: s.Version, SiteID: s.SiteID, UserID: s.UserID},
						ClassID: s.ClassID, SID: s.SID, Nickname: s.Nickname, HTTPStart: s.HTTPStart,
						Class: fullColumn, Children: indexFullFixtureRows(s.Children), Body: s.Body, Output: s.Output}
					if !c.WMLNull {
						full.WML = &WAPWMLContext{}
					}
					if s.Site != nil {
						full.Site = &bodyTestModel{Text: map[string]legacy.Text{"sitename": s.Site.Name, "siteposition": s.Site.Position,
							"siteimg": s.Site.Image, "siteuptip": s.Site.UpTip, "sitedowntip": s.Site.DownTip, "siterowremark": s.Site.RowRemark}, Number: map[string]int64{"sitelistflag": s.Site.SiteList}}
					}
					fullFetch, fullCache = indexFullFixtureRows(fetchRows), indexFullFixtureRows(cacheRows)
					var before WAPClassModel
					if fullColumn != nil {
						before = *fullColumn
					}
					err = LoadWAPLiveIndex(full, WAPLiveIndexSteps{
						OpenCache: p.OpenCache, Model: defaultsModelSteps(),
						Children: func(site, column int64) (*WAPClassList, error) {
							_, err := p.Children(site, column)
							return fullFetch, err
						},
						Cache: func() (*WAPLiveIndexCache, error) {
							cache, err := p.Cache()
							if err != nil || cache == nil {
								return nil, err
							}
							return &WAPLiveIndexCache{
								Get: func(key legacy.Text, out **WAPClassList) error {
									rows, err := cache.Get(key)
									if err == nil {
										if rows == nil {
											*out = nil
										} else {
											*out = fullCache
										}
									}
									return err
								},
								Add: func(key legacy.Text, rows *WAPClassList) error {
									err := cache.Add(key, fetchRows)
									if err == nil {
										fullCache = rows
									}
									return err
								},
							}, nil
						},
						Template: p.Template, Lower: p.Lower, StartsWith: p.StartsWith, Query: p.Query,
						Charge: p.Charge, Path: p.Path, Lang: p.Lang, Visit: p.Visit,
						Top: func(title legacy.Text, wml *WAPWMLContext) (legacy.Text, error) {
							if (wml == nil) != c.WMLNull {
								t.Fatal("showTop lost actual WML")
							}
							return p.Top(title)
						},
						Down: func(wml *WAPWMLContext) (legacy.Text, error) {
							if (wml == nil) != c.WMLNull {
								t.Fatal("showDown lost actual WML")
							}
							return p.Down()
						},
						Convert: func(value legacy.Text, wml *WAPWMLContext) (legacy.Text, error) {
							if (wml == nil) != c.WMLNull {
								t.Fatal("ToWML lost actual WML")
							}
							return p.Convert(value)
						},
					})
					if full.Class != fullColumn {
						t.Fatal("Page_Load replaced its full class")
					}
					if fullColumn != nil {
						untouched := *fullColumn
						untouched.ParentID, untouched.Name, untouched.Position, untouched.SiteImg = before.ParentID, before.Name, before.Position, before.SiteImg
						untouched.Introduce, untouched.DownTip, untouched.RowRemark, untouched.SiteList = before.Introduce, before.DownTip, before.RowRemark, before.SiteList
						if !reflect.DeepEqual(untouched, before) {
							t.Fatal("Page_Load changed other full-model fields")
						}
					}
					s.Body, s.Output = full.Body, full.Output
				}
				var exception *string
				if err != nil {
					var name string
					switch {
					case errors.Is(err, probeError):
						name = "System.InvalidOperationException"
					case errors.Is(err, legacy.ErrCLRNullString):
						name = "System.NullReferenceException"
					case errors.Is(err, ErrWAPWebTemplateArgumentNull):
						name = "System.ArgumentNullException"
					case errors.Is(err, legacy.ErrCLRFormat):
						name = "System.FormatException"
					case errors.Is(err, legacy.ErrCLROverflow):
						name = "System.OverflowException"
					default:
						t.Fatal("unexpected homepage page error", err)
					}
					exception = &name
				}
				var body legacy.Text
				if s.Body != nil {
					body = *s.Body
				}
				var columnAfter *indexPageColumnEvidence
				if live && fullColumn != nil {
					v := fullColumn
					columnAfter = &indexPageColumnEvidence{ID: v.ClassID, Parent: v.ParentID, Name: v.Name, Position: v.Position, Image: v.SiteImg, Intro: v.Introduce, Down: v.DownTip, Row: v.RowRemark, SiteList: v.SiteList, Path: v.TypePath}
				} else if !live && s.Class != nil {
					if s.Class != column {
						t.Fatal("homepage replaced the original class instance")
					}
					v := s.Class
					columnAfter = &indexPageColumnEvidence{ID: v.ID, Parent: v.ParentID, Name: v.Name, Position: v.Position, Image: v.Image, Intro: v.UpTip, Down: v.DownTip, Row: v.RowRemark, SiteList: v.SiteList, Path: v.TypePath}
				}
				same := func(a, b []*WAPIndexClass) bool {
					return (a == nil) == (b == nil) && reflect.ValueOf(a).Pointer() == reflect.ValueOf(b).Pointer()
				}
				fromFetch, cachedFromFetch := same(fetchRows, s.Children), contains && same(fetchRows, cacheRows)
				if live {
					fromFetch = indexSameFullRows(fullFetch, full.Children)
					cachedFromFetch = contains && indexSameFullRows(fullFetch, fullCache)
				}
				if !reflect.DeepEqual(exception, c.Exception) || !reflect.DeepEqual(events, c.Events) || !reflect.DeepEqual(body, c.Body) || !reflect.DeepEqual(s.Output, c.Output) || !reflect.DeepEqual(columnAfter, c.ColumnAfter) || operation != len(c.Operations) || conversions != len(c.Conversions) || fromFetch != c.ChildrenFromFetch || contains != c.CacheContains || cachedFromFetch != c.CacheFromFetch {
					t.Fatalf("homepage page sequence/state differs: err=%v events=%v body=%v output=%v column=%v; want err=%v events=%v body=%v output=%v column=%v; cache=%v/%v/%v want=%v/%v/%v", err, events, body, s.Output, columnAfter, c.Exception, c.Events, c.Body, c.Output, c.ColumnAfter, fromFetch, contains, cachedFromFetch, c.ChildrenFromFetch, c.CacheContains, c.CacheFromFetch)
				}
			})
		}
	}
}

// Fixture initialization only; production Page_Load consumes full models.
func indexFullFixtureColumn(c *WAPIndexClass) *WAPClassModel {
	if c == nil {
		return nil
	}
	m := NewWAPClassModel()
	m.ClassID, m.ParentID, m.Name, m.Position = c.ID, c.ParentID, c.Name, c.Position
	m.SiteImg, m.Introduce, m.DownTip, m.RowRemark = c.Image, c.UpTip, c.DownTip, c.RowRemark
	m.SiteList, m.TypePath, m.IsHidden = c.SiteList, c.TypePath, c.Hidden
	return m
}

func indexFullFixtureRows(rows []*WAPIndexClass) *WAPClassList {
	if rows == nil {
		return nil
	}
	full := make([]*WAPClassModel, len(rows))
	for i, row := range rows {
		full[i] = indexFullFixtureColumn(row)
	}
	return &WAPClassList{Rows: full}
}

func indexSameFullRows(a, b *WAPClassList) bool { return a == b }

func TestWAPIndexTemplateReplacementPreservesUnits(t *testing.T) {
	body := legacy.Text{0xd800, 'x', 0xdc00}
	got := replaceWAPIndexView(legacy.TextFromString("[view]A[view]"), body)
	want := concatWAPGateText(body, legacy.TextFromString("A"), body)
	if !reflect.DeepEqual(got, want) {
		t.Fatal("homepage template replacement lost UTF-16 units", got, want)
	}
}
