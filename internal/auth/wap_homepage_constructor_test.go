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

type wapConstructorEvidence struct {
	Page            map[string]json.RawMessage
	Distinct        bool `json:"distinct_objects"`
	ZeroSame        bool `json:"zero_literals_same"`
	UserProperties  int  `json:"user_properties"`
	ClassProperties int  `json:"class_properties"`
	WMLProperties   int  `json:"wml_properties"`
	Accessors       []struct {
		Property, Type       string
		Input, First, Second json.RawMessage
		SameInput            bool `json:"same_input"`
		SameReads            bool `json:"same_reads"`
	}
}

func constructorEvidence(t *testing.T) wapConstructorEvidence {
	t.Helper()
	raw, err := os.ReadFile("testdata/csharp_wap_constructor.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "1C77E1A93EE107D80CEE24DA02F0898426AF54D8A52D387931E1925977DA37B4" {
		t.Fatal("original constructor evidence missing or changed", err)
	}
	var e wapConstructorEvidence
	if err := json.Unmarshal(raw, &e); err != nil || e.UserProperties != 73 || e.ClassProperties != 30 || e.WMLProperties != 36 || len(e.Accessors) != 326 || !e.Distinct || !e.ZeroSame {
		t.Fatal("incomplete original constructor/accessor evidence", err)
	}
	return e
}

func constructorValue(v any) any {
	switch value := v.(type) {
	case int64:
		return strconv.FormatInt(value, 10)
	case legacy.Decimal:
		return value.String()
	case time.Time:
		y, m, d := value.Date()
		y--
		days := int64(y*365+y/4-y/100+y/400) + int64(d-1)
		for month := time.January; month < m; month++ {
			days += int64(time.Date(y+1, month+1, 0, 0, 0, 0, 0, time.UTC).Day())
		}
		return strconv.FormatInt((days*86400+int64(value.Hour()*3600+value.Minute()*60+value.Second()))*10000000+int64(value.Nanosecond()/100), 10)
	default:
		return v
	}
}

func constructorSnapshot(model any) map[string]any {
	v := reflect.ValueOf(model).Elem()
	result := map[string]any{}
	for n := range v.NumField() {
		result[v.Type().Field(n).Tag.Get("legacy")] = constructorValue(v.Field(n).Interface())
	}
	return result
}

func constructorJSONEqual(t *testing.T, name string, got any, want json.RawMessage) {
	t.Helper()
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var a, b any
	if err := json.Unmarshal(raw, &a); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(want, &b); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("constructor/property %s differs: %s / %s", name, raw, want)
	}
}

func TestWAPHomepageConstructorAgainstOriginal(t *testing.T) {
	e := constructorEvidence(t)
	s, other := NewWAPHomepageState(), NewWAPHomepageState()
	actual := map[string]any{}
	for name, field := range bodyFields(s) {
		actual[name] = *field
	}
	actual["fid"], actual["sidtemp"], actual["sid1Session"], actual["strShowHtml"] = s.FID, s.SIDTemp, s.SID1Session, s.Output
	actual["classid"] = s.ClassID
	actual["e"], actual["MainBll"], actual["siteVo"] = s.VersionValues, s.BLL, s.Site
	actual["classVo"], actual["userVo"], actual["wmlVo"] = constructorSnapshot(s.Class), constructorSnapshot(s.User), constructorSnapshot(s.WML)
	actual["myCss"] = map[string]any{"units": s.CSS.Text, "length": len(s.CSS.Text), "capacity": cap(s.CSS.Text)}
	actual["strHtml"] = map[string]any{"units": *s.Body, "length": len(*s.Body), "capacity": cap(*s.Body)}
	actual["classList"] = map[string]any{"count": len(s.Children.Rows), "capacity": cap(s.Children.Rows)}
	// Only the three explicitly retired vendor fields are not represented.
	if len(actual)+3 != len(e.Page) {
		t.Fatal("page instance field coverage is incomplete", len(actual), len(e.Page))
	}
	for name, value := range actual {
		constructorJSONEqual(t, name, value, e.Page[name])
	}
	if s.User == other.User || s.Class == other.Class || s.WML == other.WML || s.CSS == other.CSS || s.Children == other.Children || s.Body == other.Body {
		t.Fatal("constructor shared a mutable original model/list/builder between pages")
	}
	if s.Random != nil || s.BLL != nil || s.Site != nil || s.VersionValues != nil || &s.CS[0] != &s.MyUA[0] || &s.CS[0] != &s.UserID[0] {
		t.Fatal("constructor created Load-time dependencies or lost literal identity")
	}
}

func TestWAPHomepageCompleteModelBindingPreservesIdentity(t *testing.T) {
	site, member := NewWAPUserModel(), NewWAPUserModel()
	member.Nickname = legacy.TextFromString("member&name")
	lookups, langs := 0, 0
	p := (WAPHomepageSteps{
		Defaults: WAPLoadDefaultsSteps{LookupSite: func(any, legacy.Text) (any, error) { lookups++; return site, nil }},
		Body: WAPLoadBodySteps{User: WAPBodyUserSteps{
			LookupUser: func(any, legacy.Text, legacy.Text) (any, error) { lookups++; return member, nil },
			GetLang:    func(v legacy.Text) (legacy.Text, error) { langs++; return v, nil },
		}},
	}).WithUserModelAccessors()
	if lookups != 0 || langs != 0 {
		t.Fatal("model binding eagerly called DAL/language")
	}
	m, err := p.Body.User.LookupUser(nil, nil, nil)
	if err != nil || m != member {
		t.Fatal("model binding replaced the original member lookup", err)
	}
	s, err := p.Defaults.LookupSite(nil, nil)
	if err != nil || s != site {
		t.Fatal("model binding replaced the original site lookup", err)
	}
	if err := p.Defaults.Model.SetText(site, "sitemoneyname", legacy.TextFromString("coin")); err != nil || !textEqual(site.SiteMoneyName, "coin") {
		t.Fatal(err)
	}
	nickname, err := p.Body.User.UserText(member, "nickname")
	if err != nil || !reflect.DeepEqual(nickname, legacy.TextFromString("member\uff06name")) || &nickname[0] != &member.Nickname[0] {
		t.Fatal("shared full-model getter mutation was projected away", err)
	}
	if _, err := p.Body.User.GetLang(nil); err != nil || langs != 1 || lookups != 2 {
		t.Fatal("lookup/language callback slots changed", err)
	}
	if p.Completion.Tail.CheckView != nil || p.Body.User.LookupUser == nil || p.Defaults.Model.UserText == nil || p.Page.Visit != nil {
		t.Fatal("model binding invented permission/visit or omitted accessors")
	}
}

func TestWAPUserModelAccessorsAgainstOriginal(t *testing.T) {
	e := constructorEvidence(t)
	seen := map[string]string{}
	for n, c := range e.Accessors {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			seen[c.Property] = c.Type
			var input any
			switch c.Type {
			case "System.String":
				var text legacy.Text
				if err := json.Unmarshal(c.Input, &text); err != nil {
					t.Fatal(err)
				}
				input = text
			case "System.Int64", "System.DateTime", "System.Decimal":
				var value string
				if err := json.Unmarshal(c.Input, &value); err != nil {
					t.Fatal(err)
				}
				if c.Type == "System.Decimal" {
					decimal, err := legacy.ParseDecimal(value)
					if err != nil {
						t.Fatal(err)
					}
					input = decimal
				} else {
					number, err := strconv.ParseInt(value, 10, 64)
					if err != nil {
						t.Fatal(err)
					}
					input = number
					if c.Type == "System.DateTime" {
						input = time.Date(1, 1, 1, 0, 0, 0, 0, legacy.Shanghai()).AddDate(0, 0, int(number/864000000000)).Add(time.Duration(number%864000000000) * 100)
					}
				}
			default:
				t.Fatal("unexpected original model property type", c.Type)
			}
			model := NewWAPUserModel()
			if err := model.Set(c.Property, input); err != nil {
				t.Fatal(err)
			}
			first, err := model.Get(c.Property)
			if err != nil {
				t.Fatal(err)
			}
			second, err := model.Get(c.Property)
			if err != nil {
				t.Fatal(err)
			}
			constructorJSONEqual(t, c.Property+"/first", constructorValue(first), c.First)
			constructorJSONEqual(t, c.Property+"/second", constructorValue(second), c.Second)
			if c.Type == "System.String" {
				a, b, v := first.(legacy.Text), second.(legacy.Text), input.(legacy.Text)
				same := func(a, b legacy.Text) bool {
					return (a == nil && b == nil) || (a != nil && b != nil && len(a) == 0 && len(b) == 0) || (len(a) > 0 && len(b) == len(a) && &a[0] == &b[0])
				}
				if same(a, v) != c.SameInput || same(a, b) != c.SameReads {
					t.Fatal("original string setter/getter identity differs", c.Property)
				}
			}
		})
	}
	if len(seen) != 73 || len(wapUserModelFields) != 73 {
		t.Fatal("complete original model property coverage lost")
	}
}

func TestWAPConstructorGuestUsesCompleteModel(t *testing.T) {
	s := NewWAPHomepageState()
	user := s.User.(*WAPUserModel)
	s.R = legacy.TextFromString("54321")
	u := WAPUserModelAccessors()
	u.GetLang = func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("Anonymous"), nil }
	next, err := applyWAPBodyUserGate(s, legacy.TextFromString("wap"), WAPLoadBodySteps{User: u})
	if err != nil || next != WAPUserGateGuestNext || s.User != user || user.UserID != 0 || !textEqual(user.Nickname, "Anonymous54321") || !textEqual(user.ManagerLevel, "02") || user.SessionTimeout != 0 || user.Password != nil || user.SiteVIP != nil {
		t.Fatal("guest branch did not mutate only the original complete constructor model", err)
	}
	if u.LookupUser != nil || u.GetLang == nil || user.Lang != nil || user.Width != nil || user.IDName != nil || user.IsValid != 0 {
		t.Fatal("guest constructor fabricated member/DAL/language defaults")
	}
	if _, err := u.UserText((*WAPUserModel)(nil), "nickname"); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("typed null model lost CLR null behavior")
	}
	if _, err := u.UserText(&UserInfo{}, "nickname"); !errors.Is(err, ErrWAPLoadBodyPending) {
		t.Fatal("short DAL projection substituted for the full model")
	}
	if err := user.Set("nickname", "Go string"); !errors.Is(err, ErrWAPLoadBodyPending) || !textEqual(user.Nickname, "Anonymous54321") {
		t.Fatal("mismatched setter changed prior model state")
	}
	if _, err := user.Get("unknown"); !errors.Is(err, ErrWAPLoadBodyPending) {
		t.Fatal("unknown property returned a fabricated zero")
	}
}
