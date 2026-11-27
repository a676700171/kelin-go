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

	"kelin-go/internal/clrculture"
	"kelin-go/internal/legacy"
)

type checkViewInput struct {
	SiteRight              int64 `json:"site_right"`
	Timeout, Money, Days   int64
	UserID, Manager, Allow legacy.Text
	Password, NeedMoney    legacy.Text
	Request, Flag          legacy.Text
	RolePass               bool `json:"role_pass"`
	IsManager              bool `json:"is_manager"`
	End                    bool
	NullProfile            int `json:"null_profile"`
	Mutation               int
	FailAt                 int `json:"fail_at"`
}

func (i *checkViewInput) UnmarshalJSON(raw []byte) error {
	type plain checkViewInput
	var value struct {
		plain
		NeedMoney legacy.Text `json:"need_money"`
	}
	if err := json.Unmarshal(raw, &value); err != nil {
		return err
	}
	*i = checkViewInput(value.plain)
	i.NeedMoney = value.NeedMoney
	return nil
}

type checkViewOp struct {
	Name     string
	Text     legacy.Text
	Number   int64
	Texts    []legacy.Text
	Numbers  []int64
	Receiver string
}

type checkViewCase struct {
	Input          checkViewInput
	Exception      *string
	Events         []checkViewOp
	Mutated        bool
	ClassReference string `json:"class_reference"`
	UserReference  string `json:"user_reference"`
	UserID, SiteID legacy.Text
	ClassID, IP    legacy.Text
}

func loadCheckViewCases(t *testing.T) []checkViewCase {
	t.Helper()
	raw, err := os.ReadFile("testdata/csharp_wap_check_user_view_verified.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "178CDBF542235A48ADB257CAC8C848BA719CE7EBD48D490C5B42858F5A09B61A" {
		t.Fatal("fixed original CheckUserView UTF16 evidence missing or changed", err)
	}
	var fixture struct {
		Assembly     string `json:"assembly_sha256"`
		Numeric      string `json:"numeric_sha256"`
		Instructions int
		Handlers     int `json:"exception_handlers"`
		Cases        []checkViewCase
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || fixture.Assembly != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" || fixture.Numeric != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || fixture.Instructions != 1032 || fixture.Handlers != 0 || len(fixture.Cases) != 419 {
		t.Fatal("incomplete original CheckUserView matrix", err)
	}
	return fixture.Cases
}

func checkViewTicks(date time.Time) int64 {
	y, m, d := date.Date()
	wall := time.Date(y, m, d, date.Hour(), date.Minute(), date.Second(), date.Nanosecond(), time.UTC)
	return wall.Unix()*10000000 + 621355968000000000 + int64(wall.Nanosecond()/100)
}

func replayCheckViewCase(t *testing.T, c checkViewCase, index WAPCultureIndexOf) {
	t.Helper()
	i := c.Input
	text := legacy.TextFromString
	site := &WAPUserModel{SiteRight: i.SiteRight}
	user := &WAPUserModel{ManagerLevel: i.Manager, SessionTimeout: i.Timeout, Money: i.Money, SiteID: 1000, UserID: 7, EndTime: time.Date(2026, 10, 31, 0, 0, 0, 0, legacy.Shanghai()), IDName: text("member")}
	class := &WAPClassModel{AllowUser: i.Allow, Password: i.Password, NeedMoney: i.NeedMoney, ParentID: 6, Admin: text("admin")}
	alternate := &WAPClassModel{AllowUser: text(""), Password: text("NEXT"), NeedMoney: text("3"), ParentID: 9, Admin: text("alternate-admin")}
	bll := &struct{ Number int }{1}
	s := NewWAPHomepageState()
	s.Site, s.User, s.Class, s.BLL = site, user, class, bll
	s.SiteID, s.UserID, s.ClassID, s.IP = text("1000"), i.UserID, text("12"), text("127.0.0.1")
	s.HTTPStart, s.SID, s.SID2, s.Lang = text("http://site.test/"), text("token-2"), text("-2"), text("0")
	switch i.NullProfile {
	case 1:
		s.Site = nil
	case 2:
		s.User = nil
	case 3:
		s.Class = nil
	case 4:
		s.BLL = nil
	}
	ref := func(v any) string {
		if wapNullModelReference(v) {
			return "null"
		}
		switch v {
		case site:
			return "site"
		case user:
			return "user"
		case class:
			return "class"
		case alternate:
			return "alternate"
		default:
			return "bll"
		}
	}
	events := []checkViewOp{}
	mutated := false
	probe, ended := errors.New("controlled CheckUserView boundary"), errors.New("controlled Response.End")
	record := func(op checkViewOp) error {
		events = append(events, op)
		trigger := i.Mutation == 1 && op.Name == "user:SessionTimeout" || i.Mutation == 2 && op.Name == "class:allowUser" || i.Mutation == 3 && op.Name == "days" || i.Mutation == 4 && op.Name == "lower" || i.Mutation == 5 && op.Name == "flag" || i.Mutation == 6 && op.Name == "user:money"
		if !mutated && trigger {
			mutated = true
			if i.Mutation == 1 || i.Mutation == 2 || i.Mutation == 6 {
				s.Class = alternate
			}
			if i.Mutation == 3 {
				s.User = nil
			}
			if i.Mutation == 4 || i.Mutation == 5 {
				s.ClassID, s.SiteID, s.UserID, s.IP = text("99"), text("2000"), text("8"), text("changed-ip")
			}
		}
		if len(events) == i.FailAt {
			return probe
		}
		return nil
	}
	access := WAPUserModelAccessors()
	p := WAPCheckUserViewSteps{
		User: WAPBodyUserSteps{
			UserText: func(model any, name string) (legacy.Text, error) {
				value, err := access.UserText(model, name)
				if err != nil {
					return nil, err
				}
				return value, record(checkViewOp{Name: "user:" + name, Text: value, Receiver: ref(model)})
			},
			UserNumber: func(model any, name string) (int64, error) {
				value, err := access.UserNumber(model, name)
				if err != nil {
					return 0, err
				}
				return value, record(checkViewOp{Name: "user:" + name, Number: value, Receiver: ref(model)})
			},
		},
		UserDate: func(model any, name string) (time.Time, error) {
			if name != "endTime" {
				t.Fatal("unexpected date property", name)
			}
			value := model.(*WAPUserModel).EndTime
			return value, record(checkViewOp{Name: "user:" + name, Number: checkViewTicks(value), Receiver: ref(model)})
		},
		ClassText: func(model *WAPClassModel, name string) (legacy.Text, error) {
			var value legacy.Text
			switch name {
			case "allowUser":
				value = model.AllowUser
			case "password":
				value = model.Password
			case "needMoney":
				value = model.NeedMoney
			case "adminusername":
				value = model.Admin
			default:
				t.Fatal("unexpected class property", name)
			}
			return value, record(checkViewOp{Name: "class:" + name, Text: value, Receiver: ref(model)})
		},
		ClassNumber: func(model *WAPClassModel, name string) (int64, error) {
			if name != "childid" {
				t.Fatal("unexpected class numeric property", name)
			}
			return model.ParentID, record(checkViewOp{Name: "class:" + name, Number: model.ParentID, Receiver: ref(model)})
		},
		RolePass: func(user, column legacy.Text) (bool, error) {
			var value int64
			if i.RolePass {
				value = 1
			}
			return i.RolePass, record(checkViewOp{Name: "role", Number: value, Texts: []legacy.Text{user, column}})
		},
		Manager: func(user, level, admin legacy.Text) (bool, error) {
			var value int64
			if i.IsManager {
				value = 1
			}
			return i.IsManager, record(checkViewOp{Name: "manager", Number: value, Texts: []legacy.Text{user, level, admin}})
		},
		Days: func(site, user int64, end time.Time) (int64, error) {
			return i.Days, record(checkViewOp{Name: "days", Number: i.Days, Numbers: []int64{site, user, checkViewTicks(end)}})
		},
		DayText: func(site, user int64, end time.Time, lang legacy.Text) (legacy.Text, error) {
			value := text("[DAY]")
			return value, record(checkViewOp{Name: "day-text", Text: value, Texts: []legacy.Text{lang}, Numbers: []int64{site, user, checkViewTicks(end)}})
		},
		Card: func(site, allow, lang legacy.Text) (legacy.Text, error) {
			value := text("[CARD]")
			return value, record(checkViewOp{Name: "card", Text: value, Texts: []legacy.Text{site, allow, lang}})
		},
		MyID: func(id, lang legacy.Text) (legacy.Text, error) {
			value := text("[ID]")
			return value, record(checkViewOp{Name: "my-id", Text: value, Texts: []legacy.Text{id, lang}})
		},
		Query: func() (legacy.Text, error) {
			value := text("view.aspx?x=a%20b&amp;sid=old")
			return value, record(checkViewOp{Name: "query", Text: value})
		},
		Request: func(name legacy.Text) (legacy.Text, error) {
			return i.Request, record(checkViewOp{Name: "request", Text: i.Request, Texts: []legacy.Text{name}})
		},
		Flag: func(site, user, ip legacy.Text) (legacy.Text, error) {
			return i.Flag, record(checkViewOp{Name: "flag", Text: i.Flag, Texts: []legacy.Text{site, user, ip}})
		},
		Visit: func(message legacy.Text) error { return record(checkViewOp{Name: "visit", Text: message}) },
		UpdateSQL: func(receiver any, sql legacy.Text) (int64, error) {
			return 0, record(checkViewOp{Name: "update", Text: sql, Receiver: ref(receiver)})
		},
		GetLang: func(source legacy.Text) (legacy.Text, error) {
			return source, record(checkViewOp{Name: "lang", Text: source})
		},
		ShowTip: func(message, back legacy.Text) error {
			if err := record(checkViewOp{Name: "tip", Texts: []legacy.Text{message, back}}); err != nil {
				return err
			}
			if i.End {
				return ended
			}
			return nil
		},
		ShowPassword: func(message, back legacy.Text) error {
			if err := record(checkViewOp{Name: "password", Texts: []legacy.Text{message, back}}); err != nil {
				return err
			}
			if i.End {
				return ended
			}
			return nil
		},
		Lower: func(source legacy.Text) (legacy.Text, error) {
			value, err := legacy.CLRLowerZhCN(source)
			if err != nil {
				return nil, err
			}
			return value, record(checkViewOp{Name: "lower", Text: value, Texts: []legacy.Text{source}})
		},
		IndexOf: func(source, value legacy.Text) (int, error) {
			result, err := index(source, value)
			if err != nil {
				return 0, err
			}
			return result, record(checkViewOp{Name: "index", Number: int64(result), Texts: []legacy.Text{source, value}})
		},
		Numeric: func(source legacy.Text) (bool, error) {
			value, err := WAPRequestNumeric(source)
			if err != nil {
				return false, err
			}
			var n int64
			if value {
				n = 1
			}
			return value, record(checkViewOp{Name: "numeric", Number: n, Texts: []legacy.Text{source}})
		},
		Parse: func(source legacy.Text) (int64, error) {
			value, err := legacy.ParseInt64(source.String())
			if err != nil {
				return 0, err
			}
			return value, record(checkViewOp{Name: "parse", Number: value, Texts: []legacy.Text{source}})
		},
	}
	err := CheckWAPUserView(s, p)
	if c.Exception == nil {
		if err != nil {
			t.Fatal("unexpected leaf error", err)
		}
	} else {
		valid := *c.Exception == "LegacyWapCheckUserViewOracle+ProbeException" && errors.Is(err, probe) || *c.Exception == "LegacyWapCheckUserViewOracle+EndException" && errors.Is(err, ended) || *c.Exception == "System.NullReferenceException" && errors.Is(err, legacy.ErrCLRNullString) || *c.Exception == "System.ArgumentNullException" && errors.Is(err, ErrWAPCultureValueNull) || *c.Exception == "System.FormatException" && errors.Is(err, legacy.ErrCLRFormat) || *c.Exception == "System.OverflowException" && errors.Is(err, legacy.ErrCLROverflow)
		if !valid {
			t.Fatal("original exception was lost or remapped", *c.Exception, err)
		}
	}
	if !reflect.DeepEqual(events, c.Events) {
		for n := 0; n < len(events) && n < len(c.Events); n++ {
			if !reflect.DeepEqual(events[n], c.Events[n]) {
				t.Fatalf("original operation %d differs\ngot: %#v\nwant:%#v", n, events[n], c.Events[n])
			}
		}
		t.Fatal("original operation count differs", len(events), len(c.Events))
	}
	if mutated != c.Mutated || ref(s.Class) != c.ClassReference || ref(s.User) != c.UserReference || !reflect.DeepEqual(s.UserID, c.UserID) || !reflect.DeepEqual(s.SiteID, c.SiteID) || !reflect.DeepEqual(s.ClassID, c.ClassID) || !reflect.DeepEqual(s.IP, c.IP) {
		t.Fatal("original live field/model mutations differ", mutated, c.Mutated, ref(s.Class), c.ClassReference, ref(s.User), c.UserReference)
	}
}

func TestWAPCheckUserViewOriginalCompleteLeaf(t *testing.T) {
	cases := loadCheckViewCases(t)
	path := os.Getenv("KELIN_TEST_NLS_TABLE")
	if path == "" {
		t.Skip("requires explicit private NLS table; no ordinal/culture fallback")
	}
	engine, err := clrculture.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	index := NewWAPCultureSteps(engine).IndexOf
	for n, c := range cases {
		t.Run(strconv.Itoa(n), func(t *testing.T) { replayCheckViewCase(t, c, index) })
	}
}

func TestWAPCheckUserViewPendingIsNotPermissionPass(t *testing.T) {
	s := NewWAPHomepageState()
	if err := CheckWAPUserView(s, WAPCheckUserViewSteps{}); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("null site became a permission pass", err)
	}
	s.Site = &WAPUserModel{}
	if err := CheckWAPUserView(s, WAPCheckUserViewSteps{}); !errors.Is(err, ErrWAPCheckUserViewPending) {
		t.Fatal("missing accessor became a permission pass", err)
	}
	access := WAPUserModelAccessors()
	p := WAPCheckUserViewSteps{User: access}
	if err := CheckWAPUserView(s, p); !errors.Is(err, ErrWAPCheckUserViewPending) {
		t.Fatal("missing class getter became a permission pass", err)
	}
}
