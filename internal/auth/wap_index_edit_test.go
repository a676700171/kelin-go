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

type wapIndexEditInput struct {
	Method, Failure                                                           string
	Action, ClassID, ChildID, MoveID, Position, CSS, Introduce, Query, SiteID legacy.Text
	CSSValue                                                                  legacy.Text `json:"css_value"`
	ListMode                                                                  int         `json:"list_mode"`
	SiteNull                                                                  bool        `json:"site_null"`
	ClassNull                                                                 bool        `json:"class_null"`
	CSSNull                                                                   bool        `json:"css_null"`
	WMLNull                                                                   bool        `json:"wml_null"`
	HTMLNull                                                                  bool        `json:"html_null"`
	MutateSite                                                                bool        `json:"mutate_site"`
	MutateClass                                                               bool        `json:"mutate_class"`
	MutateWML                                                                 bool        `json:"mutate_wml"`
	FailureOccurrence                                                         int         `json:"failure_occurrence"`
}
type wapIndexEditOracle struct {
	Website string `json:"website_sha256"`
	Classes string `json:"class_sha256"`
	UBB     string `json:"ubb_sha256"`
	Audit   []struct {
		Name                   string
		Instructions, Handlers int
		IL                     []string
	}
	Init []struct {
		Failure   string
		Exception *string
		Events    []string
		State     map[string]any
	} `json:"init_cases"`
	Cases []struct {
		Input      wapIndexEditInput
		Exception  *string
		Events     []string
		Operations []map[string]any
		State      map[string]any
	}
}

func readWapIndexEditOracle(t *testing.T) wapIndexEditOracle {
	t.Helper()
	raw, err := os.ReadFile("testdata/csharp_wap_index_edit_v4.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "029A1AEA384A321A3B348AD70B4D94257C9900EA12F6F58AE7A983537FADE93B" {
		t.Fatal("original WapIndexEdit fixture missing/changed", err)
	}
	var f wapIndexEditOracle
	if err = json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if f.Website != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" || f.Classes != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || f.UBB != "FE9FB1A16493722938588BFFECF24F00A95E1010363E89CB8D740A021235FDDD" || len(f.Audit) != 5 || len(f.Init) != 7 || len(f.Cases) != 156 {
		t.Fatal("original proof scope changed")
	}
	for i, n := range []int{1204, 20, 18, 108, 28} {
		if f.Audit[i].Instructions != n || len(f.Audit[i].IL) != n || f.Audit[i].Handlers != 0 {
			t.Fatal("original complete IL changed")
		}
	}
	return f
}
func wapIndexEditSnapshotValue(value any) any {
	if value == nil {
		return nil
	}
	switch v := value.(type) {
	case legacy.Text:
		return v
	case int64:
		return strconv.FormatInt(v, 10)
	case legacy.Decimal:
		return v.String()
	case time.Time:
		return v.Format("2006-01-02 15:04:05")
	case *WAPTextBuffer:
		if v == nil {
			return nil
		}
		return v.Text
	case *WAPClassList:
		if v == nil {
			return nil
		}
		out := []any{}
		for _, r := range v.Rows {
			out = append(out, wapIndexEditSnapshotValue(r))
		}
		return out
	case *WAPClassModel:
		if v == nil {
			return nil
		}
	case *WAPUserModel:
		if v == nil {
			return nil
		}
	case *WAPWMLContext:
		if v == nil {
			return nil
		}
	default:
		panic(fmt.Sprintf("unknown snapshot type %T", value))
	}
	out := map[string]any{}
	v, typ := reflect.ValueOf(value).Elem(), reflect.TypeOf(value).Elem()
	for i := 0; i < typ.NumField(); i++ {
		name := typ.Field(i).Tag.Get("legacy")
		item := v.Field(i).Interface()
		if u, ok := value.(*WAPUserModel); ok {
			item = wapIndexEditMust(u.Get(name))
		}
		out[name] = wapIndexEditSnapshotValue(item)
	}
	return out
}
func wapIndexEditSnapshot(s *WapIndexEditState) map[string]any {
	return map[string]any{"classid": s.ClassID, "childid": s.ChildID, "strShowHtml": s.ShowHTML, "siteVo": wapIndexEditSnapshotValue(s.Site), "classVo": wapIndexEditSnapshotValue(s.Class), "classList": wapIndexEditSnapshotValue(s.Children), "strHtml": wapIndexEditSnapshotValue(s.HTML), "myCss": wapIndexEditSnapshotValue(s.CSS), "wmlVo": wapIndexEditSnapshotValue(s.Base.WML), "_ConnStr": s.Base.Connection, "http_start": s.Base.HTTPStart}
}
func wapIndexEditPopulate[T any](model *T, prefix string) *T {
	v, typ := reflect.ValueOf(model).Elem(), reflect.TypeOf(*model)
	for i := 0; i < typ.NumField(); i++ {
		if v.Field(i).Type() == reflect.TypeFor[legacy.Text]() {
			v.Field(i).Set(reflect.ValueOf(legacy.TextFromString(prefix + ":" + typ.Field(i).Tag.Get("legacy"))))
		} else if v.Field(i).Kind() == reflect.Int64 {
			v.Field(i).SetInt(0)
		}
	}
	return model
}
func wapIndexEditSetModel(owner any, name string, value any) error {
	v := reflect.ValueOf(owner)
	if v.IsNil() {
		return legacy.ErrCLRNullString
	}
	v, typ := v.Elem(), v.Type().Elem()
	for i := 0; i < typ.NumField(); i++ {
		if typ.Field(i).Tag.Get("legacy") == name {
			if v.Field(i).Kind() == reflect.Interface {
				v.Field(i).Set(reflect.ValueOf(&value).Elem())
			} else {
				v.Field(i).Set(reflect.ValueOf(value))
			}
			return nil
		}
	}
	return wapIndexEditPending("unknown model property " + name)
}
func wapIndexEditGetModel(owner any, name string) any {
	v, typ := reflect.ValueOf(owner).Elem(), reflect.TypeOf(owner).Elem()
	for i := 0; i < typ.NumField(); i++ {
		if typ.Field(i).Tag.Get("legacy") == name {
			return v.Field(i).Interface()
		}
	}
	panic("unknown model property " + name)
}
func wapIndexEditException(err, probe error) *string {
	if err == nil {
		return nil
	}
	name := "unmapped:" + err.Error()
	switch {
	case errors.Is(err, probe):
		name = "LegacyWapIndexEditOracle+ProbeException"
	case errors.Is(err, legacy.ErrCLRNullString):
		name = "System.NullReferenceException"
	case errors.Is(err, legacy.ErrCLRFormat):
		name = "System.FormatException"
	case errors.Is(err, legacy.ErrCLROverflow):
		name = "System.OverflowException"
	case errors.Is(err, ErrWapIndexEditIndex):
		name = "System.IndexOutOfRangeException"
	case errors.Is(err, legacy.ErrCLRInt64ArgumentNull):
		name = "System.ArgumentNullException"
	}
	return &name
}
func TestWapIndexEditOriginalConstructor(t *testing.T) {
	f := readWapIndexEditOracle(t)
	for i, c := range f.Init {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			s := &WapIndexEditState{}
			events := []string{}
			probe := errors.New("probe")
			builders := 0
			event := func(name string) error {
				events = append(events, name)
				if name == c.Failure {
					return probe
				}
				return nil
			}
			err := InitWapIndexEdit(s, WapIndexEditInitSteps{
				NewUser: func() (*WAPUserModel, error) {
					if err := event("new:user"); err != nil {
						return nil, err
					}
					return NewWAPUserModel(), nil
				},
				NewClass: func() (*WAPClassModel, error) {
					if err := event("new:class"); err != nil {
						return nil, err
					}
					return NewWAPClassModel(), nil
				},
				NewList: func() (*WAPClassList, error) {
					if err := event("new:list"); err != nil {
						return nil, err
					}
					return &WAPClassList{Rows: []*WAPClassModel{}}, nil
				},
				NewBuilder: func() (*WAPTextBuffer, error) {
					builders++
					if err := event("new:builder:" + strconv.Itoa(builders)); err != nil {
						return nil, err
					}
					return &WAPTextBuffer{Text: legacy.Text{}}, nil
				},
				BaseConstructor: func(s *WapIndexEditState) error {
					if err := event("base:ctor"); err != nil {
						return err
					}
					s.Base.WML = &WAPWMLContext{}
					s.Base.Connection = legacy.TextFromString("probe-connection")
					s.Base.HTTPStart = legacy.TextFromString("http://127.0.0.1:8080/")
					return nil
				},
			})
			if !reflect.DeepEqual(wapIndexEditException(err, probe), c.Exception) || !reflect.DeepEqual(events, c.Events) || !reflect.DeepEqual(basePageCanonical(t, wapIndexEditSnapshot(s)), c.State) {
				t.Fatalf("original ctor differs: err=%v events=%v want=%v state=%v want=%v", err, events, c.Events, wapIndexEditSnapshot(s), c.State)
			}
		})
	}
}
func TestWapIndexEditOriginalCompletePageAndMutationIL(t *testing.T) {
	f := readWapIndexEditOracle(t)
	for i, c := range f.Cases {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			in := c.Input
			s := &WapIndexEditState{ClassID: legacy.Text{}, ChildID: legacy.Text{}, ShowHTML: legacy.Text{}, Site: NewWAPUserModel(), Class: NewWAPClassModel(), Children: &WAPClassList{Rows: []*WAPClassModel{}}, HTML: &WAPTextBuffer{Text: legacy.Text{}}, CSS: &WAPTextBuffer{Text: legacy.Text{}}, Base: BasePageState{Connection: legacy.TextFromString("probe-connection"), HTTPStart: legacy.TextFromString("http://127.0.0.1:8080/"), WML: &WAPWMLContext{}}}
			if in.WMLNull {
				s.Base.WML = nil
			}
			if in.HTMLNull {
				s.HTML = nil
			}
			if in.Method != "Page_Load" {
				s.ClassID = in.ClassID
			}
			events, ops := []string{}, []map[string]any{}
			probe := errors.New("probe")
			sites := 0
			failureHits := 0
			event := func(name string) error {
				events = append(events, name)
				if name == in.Failure {
					failureHits++
					if failureHits == in.FailureOccurrence {
						return probe
					}
				}
				return nil
			}
			op := func(name string, values ...any) {
				v := []any{}
				for _, x := range values {
					v = append(v, wapIndexEditSnapshotValue(x))
				}
				ops = append(ops, map[string]any{"name": name, "values": v})
			}
			get := func(owner any, kind, name string) (any, error) {
				if err := event(kind + ":get:" + name); err != nil {
					return nil, err
				}
				value := wapIndexEditGetModel(owner, name)
				if in.MutateClass && kind == "class" && name == "position" {
					next := wapIndexEditPopulate(NewWAPClassModel(), "late")
					next.ParentID = 31
					next.SiteList = 0
					next.Introduce = legacy.TextFromString("late-intro")
					s.Class = next
				}
				if in.MutateWML && kind == "wml" && name == "strUrl" {
					s.Base.WML = &WAPWMLContext{}
				}
				return value, nil
			}
			p := WapIndexEditSteps{
				CheckManager: func(level legacy.Text) error {
					if err := event("manager"); err != nil {
						return err
					}
					op("manager", level)
					return nil
				},
				GetRequestValue: func(name legacy.Text) (legacy.Text, error) {
					if err := event("value:" + name.String()); err != nil {
						return nil, err
					}
					switch name.String() {
					case "classid":
						return in.ClassID, nil
					case "childid":
						return in.ChildID, nil
					case "action":
						return in.Action, nil
					case "moveid":
						return in.MoveID, nil
					case "siteposition":
						return in.Position, nil
					case "css":
						return in.CSSValue, nil
					}
					return nil, errors.New("unknown input")
				},
				Numeric: func(value legacy.Text) (bool, error) {
					if err := event("numeric"); err != nil {
						return false, err
					}
					return legacy.CLRIsNumericZhCN(value)
				},
				SiteID: func() (legacy.Text, error) {
					if err := event("site"); err != nil {
						return nil, err
					}
					sites++
					if in.MutateSite {
						return legacy.TextFromString(strconv.Itoa(1000 + sites)), nil
					}
					return in.SiteID, nil
				},
				Username: func() (legacy.Text, error) { return legacy.TextFromString("admin"), event("username") },
				Nickname: func() (legacy.Text, error) { return legacy.TextFromString("nick"), event("nickname") },
				UserID:   func() (legacy.Text, error) { return legacy.TextFromString("7"), event("userid") },
				ClearTemp: func(v legacy.Text) error {
					if err := event("clear:temp"); err != nil {
						return err
					}
					op("clear:temp", v)
					return nil
				},
				ClearClass: func(v legacy.Text) error {
					if err := event("clear:class"); err != nil {
						return err
					}
					op("clear:class", v)
					return nil
				},
				SiteCSS: func(site, suffix legacy.Text) (*WAPTextBuffer, error) {
					if err := event("css"); err != nil {
						return nil, err
					}
					op("css", site, suffix)
					if in.CSSNull {
						return nil, nil
					}
					return &WAPTextBuffer{Text: append(legacy.Text{}, in.CSS...)}, nil
				},
				SiteInfo: func(site legacy.Text) (*WAPUserModel, error) {
					if err := event("siteinfo"); err != nil {
						return nil, err
					}
					op("siteinfo", site)
					if in.SiteNull {
						return nil, nil
					}
					u := wapIndexEditPopulate(NewWAPUserModel(), "site")
					u.SiteUpTip = in.Introduce
					u.SiteListFlag = 1
					return u, nil
				},
				ClassInfo: func(site, id legacy.Text) (*WAPClassModel, error) {
					if err := event("classinfo"); err != nil {
						return nil, err
					}
					op("classinfo", site, id)
					if in.ClassNull {
						return nil, nil
					}
					cl := wapIndexEditPopulate(NewWAPClassModel(), "class")
					cl.ParentID = 3
					cl.SiteList = 1
					cl.Introduce = in.Introduce
					return cl, nil
				},
				ChildList: func(site, id int64) (*WAPClassList, error) {
					if err := event("children"); err != nil {
						return nil, err
					}
					op("children", site, id)
					if in.ListMode == 0 {
						return nil, nil
					}
					if in.ListMode == 1 {
						return &WAPClassList{Rows: []*WAPClassModel{}}, nil
					}
					a, b := wapIndexEditPopulate(NewWAPClassModel(), "a"), wapIndexEditPopulate(NewWAPClassModel(), "b")
					a.ClassID = 7
					a.Rank = 10
					a.TypePath = legacy.TextFromString("null/index.")
					a.IsHidden = 1
					b.ClassID = 8
					b.Rank = 20
					b.TypePath = legacy.TextFromString("news/index.")
					return &WAPClassList{Rows: []*WAPClassModel{a, b}}, nil
				},
				UpdatePosition: func(site, id int64, value legacy.Text) error {
					if err := event("position"); err != nil {
						return err
					}
					op("position", site, id, value)
					return nil
				},
				SetDefault: func(css, site int64) error {
					if err := event("default"); err != nil {
						return err
					}
					op("default", css, site)
					return nil
				},
				Execute: func(connection legacy.Text, kind int64, sql legacy.Text) (int64, error) {
					if err := event("execute"); err != nil {
						return 0, err
					}
					op("execute", connection, kind, sql)
					return 1, nil
				},
				UserText: func(u *WAPUserModel, name string) (legacy.Text, error) {
					v, err := get(u, "user", name)
					if err != nil {
						return nil, err
					}
					return v.(legacy.Text), nil
				},
				UserNumber: func(u *WAPUserModel, name string) (int64, error) {
					v, err := get(u, "user", name)
					if err != nil {
						return 0, err
					}
					return v.(int64), nil
				},
				ClassText: func(cl *WAPClassModel, name string) (legacy.Text, error) {
					v, err := get(cl, "class", name)
					if err != nil {
						return nil, err
					}
					return v.(legacy.Text), nil
				},
				ClassNumber: func(cl *WAPClassModel, name string) (int64, error) {
					v, err := get(cl, "class", name)
					if err != nil {
						return 0, err
					}
					return v.(int64), nil
				},
				SetClass: func(cl *WAPClassModel, name string, value any) error {
					if err := event("class:set:" + name); err != nil {
						return err
					}
					if err := SetWapIndexEditClass(cl, name, value); err != nil {
						return err
					}
					op("class:set:"+name, value)
					return nil
				},
				SetWML: func(w *WAPWMLContext, name string, value any) error {
					if err := event("wml:set:" + name); err != nil {
						return err
					}
					if err := SetWapIndexEditWML(w, name, value); err != nil {
						return err
					}
					op("wml:set:"+name, value)
					return nil
				},
				GetWML:    func(w *WAPWMLContext, name string) (any, error) { return get(w, "wml", name) },
				ListCount: func(list *WAPClassList) (int, error) { return len(list.Rows), event("list:count") },
				ListItem: func(list *WAPClassList, index int) (*WAPClassModel, error) {
					if err := event("list:item:" + strconv.Itoa(index)); err != nil {
						return nil, err
					}
					return list.Rows[index], nil
				},
				Append: func(b *WAPTextBuffer, value legacy.Text) error {
					if err := event("append"); err != nil {
						return err
					}
					op("append", value)
					b.Text = append(b.Text, value...)
					return nil
				},
				BuilderText: func(b *WAPTextBuffer) (legacy.Text, error) {
					return append(legacy.Text{}, b.Text...), event("builder:text")
				},
				ServerURL: func() (legacy.Text, error) {
					for _, e := range []string{"request", "variables", "variable:URL"} {
						if err := event(e); err != nil {
							return nil, err
						}
					}
					return legacy.TextFromString("/Admin/WapIndexEdit.aspx"), nil
				},
				QueryIsNull: func() (bool, error) {
					for _, e := range []string{"request", "query"} {
						if err := event(e); err != nil {
							return false, err
						}
					}
					return in.Query == nil, nil
				},
				QueryText: func() (legacy.Text, error) {
					for _, e := range []string{"request", "query", "query:text"} {
						if err := event(e); err != nil {
							return nil, err
						}
					}
					return in.Query, nil
				},
				ToWML: func(value legacy.Text, w *WAPWMLContext) (legacy.Text, error) {
					if err := event("convert"); err != nil {
						return nil, err
					}
					op("convert", value)
					return concatWAPGateText(legacy.TextFromString("converted:"), value), nil
				},
			}
			var err error
			if in.Method == "Page_Load" {
				err = LoadWapIndexEdit(s, p)
			} else {
				err = func() (err error) {
					defer func() {
						if v := recover(); v != nil {
							if e, ok := v.(wapIndexEditFailure); ok {
								err = e.err
							} else {
								panic(v)
							}
						}
					}()
					r := &wapIndexEditRun{s, p}
					r.mutation(legacy.TextFromString(map[string]string{"a": "order", "b": "updIsModel", "c": "updpostion"}[in.Method]))
					return nil
				}()
			}
			if !reflect.DeepEqual(wapIndexEditException(err, probe), c.Exception) || !reflect.DeepEqual(events, c.Events) {
				t.Fatalf("original trace/exception differs: err=%v got=%v want=%v", err, events, c.Events)
			}
			gotOps := basePageCanonical(t, ops)
			wantOps := basePageCanonical(t, c.Operations)
			if !reflect.DeepEqual(gotOps, wantOps) {
				t.Fatalf("original operations differ: got=%v want=%v", gotOps, wantOps)
			}
			gotState := basePageCanonical(t, wapIndexEditSnapshot(s))
			if !reflect.DeepEqual(gotState, c.State) {
				t.Fatalf("original full state differs: got=%v want=%v", gotState, c.State)
			}
		})
	}
}

func TestWapIndexEditNativeLeavesAndMissingStorage(t *testing.T) {
	class := NewWAPClassModel()
	class.TypeName, class.Rank = legacy.TextFromString("target"), 19
	r := &wapIndexEditRun{p: WapIndexEditSteps{}}
	if !reflect.DeepEqual(r.ct(class, "typeName"), class.TypeName) || r.cn(class, "rank") != 19 {
		t.Fatal("native edit-only getters are not complete")
	}
	if err := SetWapIndexEditClass(class, "position", legacy.TextFromString("right")); err != nil || class.Position.String() != "right" {
		t.Fatal("native class setter differs", err)
	}
	site, wml := NewWAPUserModel(), &WAPWMLContext{}
	if err := SetWapIndexEditWML(wml, "siteVo", site); err != nil || wml.Site != site {
		t.Fatal("full original site reference was shortened/copied", err)
	}
	if err := SetWapIndexEditWML(wml, "classVo", class); err != nil || wml.Class != class {
		t.Fatal("full original class reference was shortened/copied", err)
	}
	if err := SetWapIndexEditWML(wml, "siteVo", &struct{}{}); !errors.Is(err, ErrWapIndexEditPending) || wml.Site != site {
		t.Fatal("untyped shortened site was accepted", err)
	}
	constructed := false
	state := &WapIndexEditState{}
	err := InitWapIndexEdit(state, WapIndexEditInitSteps{NewUser: func() (*WAPUserModel, error) { constructed = true; return site, nil }})
	if !errors.Is(err, ErrWapIndexEditPending) || !constructed || state.Site != site || state.Class != nil {
		t.Fatal("missing next constructor changed earlier original assignments", err)
	}
	values := map[string]string{"classid": "0", "childid": "", "action": "order", "moveid": "7_10_8_20"}
	events := []string{}
	err = LoadWapIndexEdit(&WapIndexEditState{}, WapIndexEditSteps{
		CheckManager:    func(legacy.Text) error { return nil },
		GetRequestValue: func(name legacy.Text) (legacy.Text, error) { return legacy.TextFromString(values[name.String()]), nil },
		Numeric:         legacy.CLRIsNumericZhCN,
		SiteID:          func() (legacy.Text, error) { return legacy.TextFromString("1000"), nil },
		ClearTemp:       func(legacy.Text) error { events = append(events, "temp"); return nil },
		ClearClass:      func(legacy.Text) error { events = append(events, "class"); return nil },
		SiteCSS: func(legacy.Text, legacy.Text) (*WAPTextBuffer, error) {
			t.Fatal("missing SQL continued into CSS/render")
			return nil, nil
		},
	})
	if !errors.Is(err, ErrWapIndexEditPending) || !reflect.DeepEqual(events, []string{"temp", "class"}) {
		t.Fatal("missing mutation storage was fabricated as successful", err, events)
	}
}
