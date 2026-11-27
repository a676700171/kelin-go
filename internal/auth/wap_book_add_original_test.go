package auth

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"kelin-go/internal/legacy"
	"os"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

type addOracleInput struct {
	Column, Path, Action, Page, Image, Version, Face, Type, UserID, Level, Admin, Wait, Friends, Ver, Failure, Info, ConfigA, ConfigCount *string
	Check, IsCheck, IsUser, ClassNull, UserNull, SiteNull                                                                                 bool
	Elapsed                                                                                                                               int64
}
type addOracleEvent struct {
	Name   string `json:"name"`
	Values []any  `json:"values"`
}
type addOracleCase struct {
	Input  addOracleInput   `json:"input"`
	Error  *string          `json:"error"`
	Events []addOracleEvent `json:"events"`
	State  map[string]any   `json:"state"`
}

func addText(p *string) legacy.Text {
	if p == nil {
		return nil
	}
	return legacy.TextFromString(*p)
}
func addOracleValue(v any) any {
	switch v := v.(type) {
	case nil:
		return nil
	case legacy.Text:
		if v == nil {
			return nil
		}
		a := make([]int, len(v))
		for i, c := range v {
			a[i] = int(c)
		}
		return a
	case []legacy.Text:
		if v == nil {
			return nil
		}
		a := make([]any, len(v))
		for i, c := range v {
			a[i] = addOracleValue(c)
		}
		return a
	case *legacy.Text:
		if v == nil {
			return nil
		}
		return addOracleValue(*v)
	case *WAPBBSModel:
		if v == nil {
			return nil
		}
		return "KeLin.ClassManager.Model.wap_bbs_Model"
	case bool:
		return v
	case int64:
		return strconv.FormatInt(v, 10)
	case string:
		return addOracleValue(legacy.TextFromString(v))
	default:
		panic(fmt.Sprintf("unbounded add oracle value %T", v))
	}
}
func addOracleState(s *WAPBookAddState) map[string]any {
	m := map[string]any{"a": s.InstanceName, "KL_CheckBBSCount": s.CheckBBSCount, "bbsVo": s.BBS, "action": s.Action, "page": s.Page, "INFO": s.INFO, "ERROR": s.ERROR, "book_title": s.BookTitle, "book_content": s.BookContent, "face": s.Face, "stype": s.SType, "viewtype": s.ViewType, "viewmoney": s.ViewMoney, "reshow": s.ReShow, "sendmoney": s.SendMoney, "facelist": s.Faces, "facelistImg": s.FaceImages, "stypelist": s.Types, "isadmin": s.IsAdmin, "getid": s.GetID, "getmoney": s.GetMoney, "getexpr": s.GetExpr, "needpwFlag": s.NeedPasswordFlag, "needpw": s.NeedPassword, "titlemax": s.TitleMax, "contentmax": s.ContentMax, "strhtml": s.HTML, "classFace": legacy.Text(nil), "classType": legacy.Text(nil)}
	if s.Class != nil {
		m["classFace"] = s.Class.BBSFace
		m["classType"] = s.Class.BBSType
	}
	for k, v := range m {
		m[k] = addOracleValue(v)
	}
	return m
}
func addOracleJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}
func addOracleRun(t *testing.T, c addOracleCase, ctor bool) {
	t.Helper()
	events := []addOracleEvent{}
	probe := errors.New("controlled original add probe")
	stop := errors.New("controlled original submit stop")
	failure := ""
	if c.Input.Failure != nil {
		failure = *c.Input.Failure
	}
	event := func(name string, args ...any) error {
		v := make([]any, len(args))
		for i, a := range args {
			v[i] = addOracleValue(a)
		}
		events = append(events, addOracleEvent{name, v})
		targeted := false
		if (name == "config" || name == "store") && len(args) != 0 {
			switch arg := args[0].(type) {
			case string:
				targeted = failure == name+":"+arg
			case legacy.Text:
				targeted = failure == name+":"+arg.String()
			}
		}
		if failure == name || targeted {
			return probe
		}
		return nil
	}
	s, err := newWAPBookAddState(func(name legacy.Text) (legacy.Text, error) {
		if e := event("config", name); e != nil {
			return nil, e
		}
		if name.String() == "InstanceName" {
			return addText(c.Input.ConfigA), nil
		}
		return addText(c.Input.ConfigCount), nil
	}, &wapBookAddConstructorHooks{
		Store: func(_ *WAPBookAddState, name string, value any) error { return event("store", name, value) },
		Base:  func(s *WAPBookAddState) (*WAPLoadBodyState, error) { return s.WAPLoadBodyState, event("base") },
	})
	if !ctor && err == nil {
		s.Class = NewWAPClassModel()
		s.Class.TypePath = addText(c.Input.Path)
		s.Class.SmallImg = addText(c.Input.Image)
		s.Class.Admin = addText(c.Input.Admin)
		s.Class.BBSFace = addText(c.Input.Face)
		s.Class.BBSType = addText(c.Input.Type)
		s.Class.ParentID = 19
		user := NewWAPUserModel()
		user.ManagerLevel = addText(c.Input.Level)
		user.UserID = 8
		user.SessionTimeout = 3
		user.IDName = legacy.TextFromString("ID-SEED")
		user.RegTime = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
		site := NewWAPUserModel()
		site.Version = addText(c.Input.Version)
		site.SiteID = 1000
		s.User, s.Site = user, site
		if c.Input.ClassNull {
			s.Class = nil
		}
		if c.Input.UserNull {
			s.User = (*WAPUserModel)(nil)
		}
		if c.Input.SiteNull {
			s.Site = (*WAPUserModel)(nil)
		}
		s.SiteID = legacy.TextFromString("1000")
		s.ClassID = addText(c.Input.Column)
		s.UserID = addText(c.Input.UserID)
		s.Lang = legacy.TextFromString("0")
		s.Ver = addText(c.Input.Ver)
		s.INFO = addText(c.Input.Info)
		events = []addOracleEvent{}
		p := WAPBookAddPageSteps{User: WAPUserModelAccessors(), Lower: legacy.CLRLowerZhCN, IndexOf: func(a, b legacy.Text) (int, error) {
			if a == nil || b == nil {
				return 0, legacy.ErrCLRNullString
			}
			for _, v := range []legacy.Text{a, b} {
				for _, u := range v {
					if u > 127 {
						t.Fatal("add fixture ASCII index domain escaped")
					}
				}
			}
			return strings.Index(a.String(), b.String()), nil
		},
			RequestValue: func(name legacy.Text) (legacy.Text, error) {
				if e := event("request", name); e != nil {
					return nil, e
				}
				if name.String() == "action" {
					return addText(c.Input.Action), nil
				}
				return addText(c.Input.Page), nil
			},
			ArrayPart: func(v legacy.Text, d uint16, i int) (legacy.Text, error) {
				if e := event("array", v, string(rune(d)), int64(i)); e != nil {
					return nil, e
				}
				return BasePageArrayPart(v, d, i), nil
			},
			CheckManager:   func(a, b legacy.Text) (bool, error) { return c.Input.Check, event("check", a, b) },
			IsCheckManager: func(a, b legacy.Text) (bool, error) { return c.Input.IsCheck, event("ischeck", a, b) },
			IsUserManager:  func(a, b, d legacy.Text) (bool, error) { return c.Input.IsUser, event("isuser", a, b, d) },
			ShowTip:        func(a, b legacy.Text) error { return event("tip", a, b) }, IsLogin: func(a, b legacy.Text) error { return event("login", a, b) },
			SiteDefault: func(v legacy.Text, n int32) (legacy.Text, error) {
				return addText(c.Input.Wait), event("default", v, int64(n))
			},
			IsNumeric: func(v legacy.Text) (bool, error) {
				return v != nil && regexp.MustCompile(`^\d+$`).MatchString(v.String()), event("numeric", v)
			},
			MyID: func(v, l legacy.Text) (legacy.Text, error) {
				return legacy.TextFromString("MY-ID"), event("myid", v, l)
			},
			CardIDNames: func(site, ids, l legacy.Text) (legacy.Text, error) {
				return legacy.TextFromString("CARD-NAMES"), event("cards", site, ids, l)
			},
			RegistrationMinutes: func(s *WAPBookAddState) (int64, error) {
				if e := event("clock"); e != nil {
					return 0, e
				}
				if wapNullModelReference(s.User) {
					return 0, legacy.ErrCLRNullString
				}
				return c.Input.Elapsed, event("diff", int64(639291312000000000), int64(630822816000000000), legacy.TextFromString("MM"))
			},
			Friends: func(s *WAPBookAddState, u, site int64) (legacy.Text, error) {
				return addText(c.Input.Friends), event("friends", u, site)
			},
			Submit: func(s *WAPBookAddState) error {
				if e := event("submit"); e != nil {
					return e
				}
				return stop
			},
			Visit: func(v legacy.Text) error { return event("visit", v) },
		}
		err = LoadWAPBookAddPage(s, p)
	}
	want := ""
	if c.Error != nil {
		want = *c.Error
	}
	got := ""
	if err != nil {
		switch {
		case errors.Is(err, probe):
			got = "LegacyWapBookAddPreludeOracle+Probe"
		case errors.Is(err, stop):
			got = "submit-boundary"
		case errors.Is(err, legacy.ErrCLRNullString):
			got = "System.NullReferenceException"
		case errors.Is(err, legacy.ErrCLROverflow):
			got = "System.OverflowException"
		default:
			var typed interface{ CLRType() string }
			if errors.As(err, &typed) {
				got = typed.CLRType()
			} else {
				got = err.Error()
			}
		}
	}
	if want != got || addOracleJSON(c.Events) != addOracleJSON(events) || addOracleJSON(c.State) != addOracleJSON(addOracleState(s)) {
		t.Fatalf("add original differs: error want=%s got=%s\nevents want=%s\ngot=%s\nstate want=%s\ngot=%s", want, got, addOracleJSON(c.Events), addOracleJSON(events), addOracleJSON(c.State), addOracleJSON(addOracleState(s)))
	}
}
func TestWAPBookAddOriginalCtorAndPrelude(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_book_add_prelude.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "46B1EB2A7A61B04A1A32FFB1FE3DACEBF70434FC97BF6FC307C83FC66CC777AD" {
		t.Fatal("original add evidence hash changed")
	}
	var data struct{ Constructors, Cases []addOracleCase }
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	if len(data.Constructors) != 36 || len(data.Cases) != 196 {
		t.Fatal("original add case accounting")
	}
	for i, c := range data.Constructors {
		t.Run(fmt.Sprintf("ctor-%d", i), func(t *testing.T) { addOracleRun(t, c, true) })
	}
	for i, c := range data.Cases {
		t.Run(fmt.Sprintf("page-%d", i), func(t *testing.T) { addOracleRun(t, c, false) })
	}
}

func TestWAPBookAddMissingSubmitNeverSucceeds(t *testing.T) {
	s, err := NewWAPBookAddState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString(""), nil })
	if err != nil {
		t.Fatal(err)
	}
	if s.BBS == nil || s.HTML == nil || s.Action == nil {
		t.Fatal("original ctor defaults missing")
	}
	if _, err := NewWAPBookAddState(nil); !errors.Is(err, ErrWAPBookAddPending) {
		t.Fatal("missing config defaulted", err)
	}
	var data struct{ Cases []addOracleCase }
	raw, _ := os.ReadFile("testdata/csharp_wap_book_add_prelude.json")
	json.Unmarshal(raw, &data)
	found := false
	for _, c := range data.Cases {
		if c.Error != nil && *c.Error == "submit-boundary" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("original earliest submit stop not witnessed")
	}
	if reflect.DeepEqual(s.Faces, []legacy.Text{}) {
		t.Fatal("constructor null array became empty")
	}
	s, p := addPageFixture(t, "gomod")
	p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
		if name.String() == "action" {
			return legacy.TextFromString("gomod"), nil
		}
		if name.String() != "page" {
			t.Fatal("submit input read without submit implementation", name.String())
		}
		return legacy.TextFromString("3"), nil
	}
	bbs := s.BBS
	if err := LoadWAPBookAddPage(s, p); !errors.Is(err, ErrWAPBookAddPending) {
		t.Fatal("missing submit became success", err)
	}
	if !textEqual(s.Action, "gomod") || !textEqual(s.Page, "3") || !textEqual(s.BookTitle, "") ||
		!textEqual(s.BookContent, "") || !textEqual(s.INFO, "") || s.GetID != 0 || s.BBS != bbs {
		t.Fatal("missing submit manufactured business state")
	}
}

func addPageFixture(t *testing.T, action string) (*WAPBookAddState, WAPBookAddPageSteps) {
	t.Helper()
	s, err := NewWAPBookAddState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString(""), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.Class = NewWAPClassModel()
	s.Class.TypePath = legacy.TextFromString("bbs/index.aspx")
	parts := make([]string, 28)
	parts[11] = "1"
	s.Class.SmallImg = legacy.TextFromString(strings.Join(parts, "|"))
	s.Class.BBSFace, s.Class.BBSType = legacy.TextFromString("_"), legacy.TextFromString("_")
	s.User, s.Site = NewWAPUserModel(), NewWAPUserModel()
	s.SiteID, s.ClassID, s.UserID = legacy.TextFromString("1000"), legacy.TextFromString("7"), legacy.TextFromString("8")
	p := WAPBookAddPageSteps{
		User: WAPUserModelAccessors(), Lower: legacy.CLRLowerZhCN,
		RequestValue: func(name legacy.Text) (legacy.Text, error) {
			if name.String() == "action" {
				return legacy.TextFromString(action), nil
			}
			return legacy.TextFromString("3"), nil
		},
		ArrayPart: func(v legacy.Text, delimiter uint16, index int) (legacy.Text, error) {
			return BasePageArrayPart(v, delimiter, index), nil
		},
		SiteDefault:   func(legacy.Text, int32) (legacy.Text, error) { return legacy.TextFromString("0"), nil },
		IsNumeric:     func(legacy.Text) (bool, error) { return true, nil },
		IsUserManager: func(legacy.Text, legacy.Text, legacy.Text) (bool, error) { return false, nil },
	}
	return s, p
}

func TestWAPBookAddFaceLiveReadAndPending(t *testing.T) {
	s, p := addPageFixture(t, "")
	faceReads := 0
	p.ClassText = func(c *WAPClassModel, name string) (legacy.Text, error) {
		switch name {
		case "typePath":
			return c.TypePath, nil
		case "smallimg":
			return c.SmallImg, nil
		case "adminusername":
			return c.Admin, nil
		case "bbsFace":
			faceReads++
			if faceReads < 3 {
				return legacy.TextFromString("A_I1"), nil
			}
			return legacy.TextFromString("B_I2"), nil
		default:
			return c.BBSType, nil
		}
	}
	if err := LoadWAPBookAddPage(s, p); err != nil {
		t.Fatal(err)
	}
	if faceReads != 3 || len(s.Faces) != 1 || !textEqual(s.Faces[0], "A") || len(s.FaceImages) != 1 || !textEqual(s.FaceImages[0], "I2") {
		t.Fatal("face/image Split reused stale receiver state", faceReads, s.Faces, s.FaceImages)
	}
	ownerPending := errors.New("caller-owned pending")
	for _, pending := range []error{ErrWAPBookAddPending, ErrWAPRequestValuePending, ErrWAPLoadClassPending, ownerPending} {
		s, p := addPageFixture(t, "")
		p.ClassSetText = func(*WAPClassModel, string, legacy.Text) error { return pending }
		p.IsPending = func(err error) bool { return errors.Is(err, ownerPending) }
		s.Class.BBSFace = legacy.TextFromString("needs separator")
		if err := LoadWAPBookAddPage(s, p); !errors.Is(err, pending) {
			t.Fatal("face catch hid migration dependency", pending, err)
		}
		if s.Faces != nil || s.Types != nil {
			t.Fatal("pending face continued array stores")
		}
	}
}

func TestWAPBookAddTipReturnAndEnd(t *testing.T) {
	end := errors.New("Response.End")
	for _, tipError := range []error{nil, end} {
		s, p := addPageFixture(t, "")
		s.Class.TypePath = legacy.TextFromString("not-bbs.aspx")
		calls := 0
		p.ShowTip = func(legacy.Text, legacy.Text) error { calls++; return tipError }
		err := LoadWAPBookAddPage(s, p)
		if err != tipError || calls != 1 {
			t.Fatal("tip terminal mismatch", calls, err)
		}
		if tipError == nil && !textEqual(s.Page, "3") || tipError != nil && !textEqual(s.Page, "") {
			t.Fatal("tip return must continue, Response.End must stop", s.Page)
		}
	}
}
