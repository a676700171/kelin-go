package auth

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

type bbsAdminOriginalInput struct {
	Name, Entry                          string
	Requests                             map[string][]legacy.Text
	Instance, Site, Column, Key, Manager legacy.Text
	SiteMax                              string `json:"site_max"`
	SiteCheck                            string `json:"site_check"`
	ClassTotal                           string `json:"class_total"`
	Count, Page, Total                   string
	ClassNull                            bool        `json:"class_null"`
	SiteNull                             bool        `json:"site_null"`
	UserNull                             bool        `json:"user_null"`
	MainNull                             bool        `json:"main_null"`
	ListNull                             bool        `json:"list_null"`
	NewBLLNull                           bool        `json:"new_bll_null"`
	SwapClassName                        bool        `json:"swap_class_name"`
	SwapMainParse                        bool        `json:"swap_main_parse"`
	ManagerAction                        legacy.Text `json:"manager_action"`
	ParseSites                           []string    `json:"parse_sites"`
	PageAtLink                           *string     `json:"page_at_link"`
	TotalAtClassGetter                   *string     `json:"total_at_class_getter"`
	FailAt                               int         `json:"fail_at"`
}

type bbsAdminOriginalSnapshot struct {
	Texts         map[string]legacy.Text
	Numbers       map[string]string
	ClassRef      *string     `json:"class_ref"`
	MainRef       *string     `json:"main_ref"`
	ListRef       *string     `json:"list_ref"`
	ClassName     legacy.Text `json:"class_name"`
	ClassAName    legacy.Text `json:"class_a_name"`
	ClassBName    legacy.Text `json:"class_b_name"`
	ClassPosition legacy.Text `json:"class_position"`
	ClassImage    legacy.Text `json:"class_image"`
	ClassID       *string     `json:"class_id"`
	ClassTotal    *string     `json:"class_total"`
	HTML          legacy.Text
	HTMLNull      bool `json:"html_null"`
}

type bbsAdminOriginalEvent struct {
	Stage    string
	Owner    *string
	Values   []legacy.Text
	State    bbsAdminOriginalSnapshot
	Result   legacy.Text
	Returned bool
}

type bbsAdminOriginalCase struct {
	Input     bbsAdminOriginalInput
	Events    []bbsAdminOriginalEvent
	State     bbsAdminOriginalSnapshot
	Exception *string
}

type bbsAdminOriginalReceipt struct {
	Complete            bool
	Framework, Culture  string
	AuditSHA            string `json:"audit_sha256"`
	BaseProfiles        int    `json:"base_profiles"`
	NoDatabase          bool   `json:"no_database"`
	NoHTTP              bool   `json:"no_http"`
	BaseConstructor     bool   `json:"base_constructor_executed"`
	OldCapture          bool   `json:"old_capture_replayed"`
	Constructors, Pages []bbsAdminOriginalCase
}

type bbsAdminOriginalFailure struct{}

func (*bbsAdminOriginalFailure) Error() string   { return "controlled original admin list boundary" }
func (*bbsAdminOriginalFailure) CLRType() string { return "LegacyWAPBBSAdminListPage+BoundaryFailure" }

type bbsAdminOriginalObject struct{ Name string }

func bbsAdminReadOriginal(t *testing.T) bbsAdminOriginalReceipt {
	t.Helper()
	raw, err := os.ReadFile("testdata/csharp_wap_bbs_admin_list_page.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "61D6445AAF6215561531D6CA110744F65B1D5129349E295A65DE1CF1012A54F7" {
		t.Fatal("closed admin list original fixture changed", err)
	}
	var receipt bbsAdminOriginalReceipt
	if err := json.Unmarshal(raw, &receipt); err != nil {
		t.Fatal(err)
	}
	if !receipt.Complete || receipt.Framework != "4.0.30319.42000" || receipt.Culture != "zh-CN" || receipt.AuditSHA != "3462E166CFA10CA4E156E3AFB3379F5269E397A97DEA0C02C44013720452C416" || receipt.BaseProfiles != 40 || len(receipt.Constructors) != 18 || len(receipt.Pages) != 148 || !receipt.NoDatabase || !receipt.NoHTTP || receipt.BaseConstructor || receipt.OldCapture {
		t.Fatal("original admin list scope differs")
	}
	seen := map[string]bool{}
	for _, group := range [][]bbsAdminOriginalCase{receipt.Constructors, receipt.Pages} {
		for _, c := range group {
			if seen[c.Input.Name] {
				t.Fatal("duplicate original case", c.Input.Name)
			}
			seen[c.Input.Name] = true
		}
	}
	return receipt
}

type bbsAdminOriginalRun struct {
	t                 *testing.T
	input             bbsAdminOriginalInput
	s                 *WAPBBSAdminListState
	classA, classB    *WAPClassModel
	site, user        *WAPUserModel
	mainA, mainB, bbs *bbsAdminOriginalObject
	list              *WAPBBSList
	events            []bbsAdminOriginalEvent
	reads             map[string]int
	parses            int
}

func bbsAdminOriginalNumber(value string) int64 {
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		panic(err)
	}
	return n
}
func bbsAdminOriginalPointer(value string) *string { return &value }

func (r *bbsAdminOriginalRun) label(owner any) *string {
	if wapNullModelReference(owner) {
		return nil
	}
	for _, pair := range []struct {
		owner any
		name  string
	}{{r.classA, "class-a"}, {r.classB, "class-b"}, {r.site, "site"}, {r.user, "user"}, {r.mainA, "main-a"}, {r.mainB, "main-b"}, {r.bbs, "bbs"}, {r.list, "list"}} {
		if owner == pair.owner {
			return bbsAdminOriginalPointer(pair.name)
		}
	}
	return bbsAdminOriginalPointer("unknown")
}

func (r *bbsAdminOriginalRun) snapshot() bbsAdminOriginalSnapshot {
	s := r.s
	out := bbsAdminOriginalSnapshot{Texts: map[string]legacy.Text{"a": slices.Clone(s.InstanceName), "action": slices.Clone(s.Action), "linkURL": slices.Clone(s.LinkURL), "linkTOP": slices.Clone(s.LinkTOP), "condition": slices.Clone(s.Condition), "ERROR": slices.Clone(s.ERROR), "key": slices.Clone(s.Key), "siteid": nil, "classid": nil, "sid": nil, "http_start": nil}, Numbers: map[string]string{"kk": strconv.FormatInt(s.KK, 10), "index": strconv.FormatInt(s.Index, 10), "total": strconv.FormatInt(s.Total, 10), "pageSize": strconv.FormatInt(s.PageSize, 10), "CurrentPage": strconv.FormatInt(s.CurrentPage, 10)}, HTMLNull: s.HTML == nil, ListRef: r.label(s.List)}
	if s.HTML != nil {
		out.HTML = slices.Clone(*s.HTML)
	}
	if r.classA != nil {
		out.ClassAName = slices.Clone(r.classA.Name)
	}
	if r.classB != nil {
		out.ClassBName = slices.Clone(r.classB.Name)
	}
	if s.WAPLoadBodyState != nil {
		out.MainRef, out.ClassRef = r.label(s.BLL), r.label(s.Class)
		out.Texts["classid"], out.Texts["sid"], out.Texts["http_start"] = slices.Clone(s.ClassID), slices.Clone(s.SID), slices.Clone(s.HTTPStart)
		if s.SIDReadState != nil {
			out.Texts["siteid"] = slices.Clone(s.SiteID)
		}
		if s.Class != nil {
			out.ClassName = slices.Clone(s.Class.Name)
			out.ClassPosition = slices.Clone(s.Class.Position)
			out.ClassImage = slices.Clone(s.Class.SiteImg)
			out.ClassID = bbsAdminOriginalPointer(strconv.FormatInt(s.Class.ClassID, 10))
			out.ClassTotal = bbsAdminOriginalPointer(strconv.FormatInt(s.Class.Total, 10))
		}
	}
	return out
}

func (r *bbsAdminOriginalRun) record(stage string, owner any, values ...legacy.Text) (int, error) {
	if values == nil {
		values = []legacy.Text{}
	}
	copyValues := make([]legacy.Text, len(values))
	for i, v := range values {
		copyValues[i] = slices.Clone(v)
	}
	r.events = append(r.events, bbsAdminOriginalEvent{Stage: stage, Owner: r.label(owner), Values: copyValues, State: r.snapshot()})
	if len(r.events) == r.input.FailAt {
		return len(r.events) - 1, &bbsAdminOriginalFailure{}
	}
	return len(r.events) - 1, nil
}

func (r *bbsAdminOriginalRun) result(index int, value legacy.Text) legacy.Text {
	r.events[index].Returned = true
	r.events[index].Result = slices.Clone(value)
	return value
}

func (r *bbsAdminOriginalRun) compare(c bbsAdminOriginalCase, err error) {
	r.t.Helper()
	wantException := ""
	if c.Exception != nil {
		wantException = *c.Exception
	}
	if got := viewContentErrorType(err); got != wantException {
		r.t.Errorf("exception Go=%s CLR=%s: %v", got, wantException, err)
	}
	if !reflect.DeepEqual(r.events, c.Events) {
		r.t.Errorf("event count Go=%d CLR=%d", len(r.events), len(c.Events))
		for i, event := range r.events {
			if i >= len(c.Events) || !reflect.DeepEqual(event, c.Events[i]) {
				got, _ := json.Marshal(event)
				var expected any
				if i < len(c.Events) {
					expected = c.Events[i]
				}
				want, _ := json.Marshal(expected)
				r.t.Errorf("event %d\nGo: %s\nCLR: %s", i, got, want)
				break
			}
		}
	}
	if got := r.snapshot(); !reflect.DeepEqual(got, c.State) {
		actual, _ := json.Marshal(got)
		want, _ := json.Marshal(c.State)
		r.t.Errorf("final state\nGo: %s\nCLR: %s", actual, want)
	}
}

func TestWAPBBSAdminListConstructorOriginalIL(t *testing.T) {
	for _, c := range bbsAdminReadOriginal(t).Constructors {
		t.Run(c.Input.Name, func(t *testing.T) {
			r := &bbsAdminOriginalRun{t: t, input: c.Input, s: &WAPBBSAdminListState{}}
			s, err := newWAPBBSAdminListState(&wapBBSAdminListConstructorHooks{
				Config: func(name legacy.Text) (legacy.Text, error) {
					i, err := r.record("config", nil, name)
					if err != nil {
						return nil, err
					}
					return r.result(i, c.Input.Instance), nil
				},
				Store: func(s *WAPBBSAdminListState, name string, _ any) error {
					r.s = s
					_, err := r.record("store", s, legacy.TextFromString(name))
					return err
				},
				NewBuilder: func(s *WAPBBSAdminListState) (*legacy.Text, error) {
					r.s = s
					if _, err := r.record("builder", nil); err != nil {
						return nil, err
					}
					value := legacy.Text{}
					return &value, nil
				},
				Base: func(s *WAPBBSAdminListState) (*WAPLoadBodyState, error) {
					r.s = s
					if _, err := r.record("base", s); err != nil {
						return nil, err
					}
					return &WAPLoadBodyState{SIDReadState: &SIDReadState{}}, nil
				},
			})
			r.s = s
			r.compare(c, err)
		})
	}
}

func (r *bbsAdminOriginalRun) seed() {
	x := legacy.TextFromString
	s, err := NewWAPBBSAdminListState(func(legacy.Text) (legacy.Text, error) { return r.input.Instance, nil })
	if err != nil {
		r.t.Fatal(err)
	}
	r.s = s
	r.classA = &WAPClassModel{ClassID: 18, Name: x("forum"), Admin: x("admin&raw"), Total: bbsAdminOriginalNumber(r.input.ClassTotal)}
	r.classB = &WAPClassModel{ClassID: 18, Name: x("next-forum"), Admin: x("admin&raw"), Total: bbsAdminOriginalNumber(r.input.ClassTotal)}
	r.site = &WAPUserModel{MaxPerPageDefault: bbsAdminOriginalNumber(r.input.SiteMax), IsCheckSite: bbsAdminOriginalNumber(r.input.SiteCheck)}
	r.user = &WAPUserModel{ManagerLevel: r.input.Manager}
	r.mainA = &bbsAdminOriginalObject{"main-a"}
	r.mainB = &bbsAdminOriginalObject{"main-b"}
	r.bbs = &bbsAdminOriginalObject{"bbs"}
	r.list = &WAPBBSList{Rows: []*WAPBBSModel{}}
	s.Class, s.Site, s.User, s.BLL = r.classA, r.site, r.user, r.mainA
	if r.input.ClassNull {
		s.Class = nil
	}
	if r.input.SiteNull {
		s.Site = nil
	}
	if r.input.UserNull {
		s.User = nil
	}
	if r.input.MainNull {
		s.BLL = nil
	}
	s.SiteID, s.ClassID, s.SID, s.HTTPStart, s.Ver, s.Lang = r.input.Site, r.input.Column, x("raw&sid"), x("/"), x("1"), x("0")
	s.Total, s.CurrentPage = bbsAdminOriginalNumber(r.input.Total), bbsAdminOriginalNumber(r.input.Page)
	r.reads = map[string]int{}
}

func (r *bbsAdminOriginalRun) steps() WAPBBSAdminListPageSteps {
	x := legacy.TextFromString
	n := func(value int64) legacy.Text { return x(strconv.FormatInt(value, 10)) }
	p := WAPBBSAdminListPageSteps{
		RequestValue: func(key legacy.Text) (legacy.Text, error) {
			i, err := r.record("request", r.s, key)
			if err != nil {
				return nil, err
			}
			name := key.String()
			at := r.reads[name]
			r.reads[name]++
			values, present := r.input.Requests[name]
			value := legacy.Text{}
			if !present {
				if name == "key" {
					value = r.input.Key
				}
			} else if len(values) > 0 {
				if at >= len(values) {
					at = len(values) - 1
				}
				value = values[at]
			}
			return r.result(i, value), nil
		},
		Query: func() (legacy.Text, error) {
			i, err := r.record("query", r.s)
			if err != nil {
				return nil, err
			}
			return r.result(i, x("raw?gocheckall=x&gocheck=y")), nil
		},
		CheckManager: func(allow, admin, back legacy.Text) error {
			if _, err := r.record("manager", r.s, allow, admin, back); err != nil {
				return err
			}
			if allow.String() == "03" && r.input.ManagerAction != nil {
				r.s.Action = r.input.ManagerAction
			}
			return nil
		},
		ClassText: func(model *WAPClassModel, name string) (legacy.Text, error) {
			i, err := r.record("class-text", model, x(name))
			if err != nil {
				return nil, err
			}
			if name == "classname" {
				if r.input.SwapClassName {
					r.s.Class = r.classB
				}
				return r.result(i, model.Name), nil
			}
			return r.result(i, model.Admin), nil
		},
		ClassNumber: func(model *WAPClassModel, name string) (int64, error) {
			if _, err := r.record("class-number", model, x(name)); err != nil {
				return 0, err
			}
			if r.input.TotalAtClassGetter != nil {
				r.s.Total = bbsAdminOriginalNumber(*r.input.TotalAtClassGetter)
			}
			return model.Total, nil
		},
		SetClassText: func(model *WAPClassModel, name string, value legacy.Text) error {
			if _, err := r.record("class-set-text", model, x(name), value); err != nil {
				return err
			}
			switch name {
			case "classname":
				model.Name = value
			case "position":
				model.Position = value
			case "siteimg":
				model.SiteImg = value
			default:
				r.t.Fatal(name)
			}
			return nil
		},
		SetClassNumber: func(model *WAPClassModel, name string, value int64) error {
			if _, err := r.record("class-set-number", model, x(name), n(value)); err != nil {
				return err
			}
			model.ClassID = value
			return nil
		},
		SiteNumber: func(owner any, name string) (int64, error) {
			if wapNullModelReference(owner) {
				return 0, legacy.ErrCLRNullString
			}
			if _, err := r.record("site-number", owner, x(name)); err != nil {
				return 0, err
			}
			if name == "isCheckSite" {
				return owner.(*WAPUserModel).IsCheckSite, nil
			}
			return owner.(*WAPUserModel).MaxPerPageDefault, nil
		},
		UserText: func(owner any, name string) (legacy.Text, error) {
			if wapNullModelReference(owner) {
				return nil, legacy.ErrCLRNullString
			}
			i, err := r.record("user-text", owner, x(name))
			if err != nil {
				return nil, err
			}
			return r.result(i, owner.(*WAPUserModel).ManagerLevel), nil
		},
		ConvertInt32: func(value int64) (int32, error) {
			if _, err := r.record("convert-int32", nil, n(value)); err != nil {
				return 0, err
			}
			if value < math.MinInt32 || value > math.MaxInt32 {
				return 0, legacy.ErrCLROverflow
			}
			return int32(value), nil
		},
		ParseInt64: func(value legacy.Text) (int64, error) {
			if _, err := r.record("parse", nil, value); err != nil {
				return 0, err
			}
			if r.input.SwapMainParse {
				r.s.BLL = r.mainB
			}
			if r.parses < len(r.input.ParseSites) {
				r.s.SiteID = x(r.input.ParseSites[r.parses])
			}
			r.parses++
			return legacy.ParseCLRInt64ZhCN(value)
		},
		NewBLL: func(instance legacy.Text) (any, error) {
			if _, err := r.record("new-bbs", nil, instance); err != nil {
				return nil, err
			}
			if r.input.NewBLLNull {
				return nil, nil
			}
			return r.bbs, nil
		},
		GetListCount: func(owner any, where legacy.Text) (int32, error) {
			if _, err := r.record("count", owner, where); err != nil {
				return 0, err
			}
			return int32(bbsAdminOriginalNumber(r.input.Count)), nil
		},
		GetListVo: func(owner any, size, page int64, where, fields, order legacy.Text, total int64, direction int32) (*WAPBBSList, error) {
			if _, err := r.record("list", owner, n(size), n(page), where, fields, order, n(total), n(int64(direction))); err != nil {
				return nil, err
			}
			if r.input.ListNull {
				return nil, nil
			}
			return r.list, nil
		},
		CheckFunction: func(name legacy.Text, page int64) error {
			_, err := r.record("function", r.s, name, n(page))
			return err
		},
		CheckCurrentPage: func(total, size, page int64) (int64, error) {
			if _, err := r.record("check-page", nil, n(total), n(size), n(page)); err != nil {
				return 0, err
			}
			return page, nil
		},
		URLEncode: func(value legacy.Text) (legacy.Text, error) {
			i, err := r.record("url-encode", nil, value)
			if err != nil {
				return nil, err
			}
			return r.result(i, x(legacy.URLEncode(value))), nil
		},
		LinkTOP: func(ver, lang legacy.Text, total, size, page int64, url legacy.Text) (legacy.Text, error) {
			i, err := r.record("link-top", nil, ver, lang, n(total), n(size), n(page), url)
			if err != nil {
				return nil, err
			}
			return r.result(i, concatWAPGateText(x("TOP:"), url)), nil
		},
		Link: func(ver, lang legacy.Text, total, size, page int64, url legacy.Text) (legacy.Text, error) {
			i, err := r.record("link", nil, ver, lang, n(total), n(size), n(page), url)
			if err != nil {
				return nil, err
			}
			if r.input.PageAtLink != nil {
				r.s.CurrentPage = bbsAdminOriginalNumber(*r.input.PageAtLink)
			}
			return r.result(i, concatWAPGateText(x("LINK:"), url)), nil
		},
		SetTotal: func(site, column legacy.Text, total int64) error {
			_, err := r.record("set-total", nil, site, column, n(total))
			return err
		},
		UpdateSQL: func(owner any, sql legacy.Text) error { _, err := r.record("update-sql", owner, sql); return err },
		ExceptionText: func(cause error) (legacy.Text, error) {
			name := viewContentErrorType(cause)
			i, err := r.record("exception-text", nil, x(name))
			if err != nil {
				return nil, err
			}
			return r.result(i, x("EX:"+name)), nil
		},
		ErrorToString: func(value legacy.Text) (legacy.Text, error) {
			i, err := r.record("error-text", nil, value)
			if err != nil {
				return nil, err
			}
			return r.result(i, concatWAPGateText(x("SAFE:"), value)), nil
		},
		ShowTip: func(message, back legacy.Text) error { _, err := r.record("tip", r.s, message, back); return err },
	}
	return p
}

// ExceptionText/ErrorText are controlled call boundaries, not real CLR stack
// text or a production HTTP exception-text acceptance claim.
func TestWAPBBSAdminListPageOriginalIL(t *testing.T) {
	for _, c := range bbsAdminReadOriginal(t).Pages {
		t.Run(c.Input.Name, func(t *testing.T) {
			r := &bbsAdminOriginalRun{t: t, input: c.Input}
			r.seed()
			p := r.steps()
			var err error
			switch c.Input.Entry {
			case "Page_Load":
				err = LoadWAPBBSAdminListPage(r.s, p)
			case "showclass":
				err = ShowWAPBBSAdminList(r.s, p)
			default:
				err = (wapBBSAdminListRun{r.s, p}).update(c.Input.Entry)
			}
			r.compare(c, err)
		})
	}
}
