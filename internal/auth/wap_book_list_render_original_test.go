package auth

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"sort"
	"strconv"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

type bookRenderOriginalProperty struct {
	Name  string          `json:"name"`
	Type  string          `json:"type"`
	Value json.RawMessage `json:"value"`
}

type bookRenderOriginalState struct {
	Fields []bookPageOriginalField `json:"fields"`
	Local  json.RawMessage         `json:"local"`
	Body   legacy.Text             `json:"body"`
}

type bookRenderOriginalEvent struct {
	Stage   string                  `json:"stage"`
	Ordinal int                     `json:"ordinal"`
	Details json.RawMessage         `json:"details"`
	State   bookRenderOriginalState `json:"state"`
}

type bookRenderOriginalCase struct {
	Ver, Web          legacy.Text
	Variant           string
	ListMode          string `json:"list_mode"`
	Failure           string
	NullResponse      int `json:"null_response"`
	Manager, Terminal bool
	TopNull           bool `json:"top_null"`
	DownNull          bool `json:"down_null"`
	ConvertNull       bool `json:"convert_null"`
	Initial           bookRenderOriginalState
	Error             wapPaginationOriginalError
	Events            []bookRenderOriginalEvent
	State             bookRenderOriginalState
}

type bookRenderOriginalFixture struct {
	Version        int
	WebsiteSHA256  string `json:"website_sha256"`
	ClassSHA256    string `json:"class_sha256"`
	TemplateSHA256 string `json:"template_sha256"`
	Tail           legacy.Text
	Cases          []bookRenderOriginalCase
}

func bookRenderOriginalDecode(t *testing.T, raw json.RawMessage, target any) {
	t.Helper()
	if err := json.Unmarshal(raw, target); err != nil {
		t.Fatal(err)
	}
}

func bookRenderOriginalConcat(parts ...legacy.Text) legacy.Text {
	result := legacy.Text{}
	for _, part := range parts {
		result = append(result, part...)
	}
	return result
}

func bookRenderOriginalModelFields(t *testing.T, model any) map[string]reflect.Value {
	t.Helper()
	v := reflect.ValueOf(model).Elem()
	result := map[string]reflect.Value{}
	adNames := map[string]string{"ID": "id", "SiteID": "siteid", "SysType": "systype", "SecondShowTop": "secondShowTop", "SecondShowDown": "secondShowDown", "ThreeShowTop": "threeShowTop", "ThreeShowDown": "threeShowDown", "HangBiaoShi": "HangBiaoShi", "MakerID": "makerid"}
	for i := 0; i < v.NumField(); i++ {
		f := v.Type().Field(i)
		name := f.Tag.Get("legacy")
		if name == "" {
			name = f.Tag.Get("json")
		}
		if _, ok := model.(*WAPAdShowModel); ok {
			name = adNames[f.Name]
		}
		if name == "" {
			t.Fatalf("model field has no original mapping: %T.%s", model, f.Name)
		}
		result[name] = v.Field(i)
	}
	return result
}

func bookRenderOriginalHydrate(t *testing.T, raw json.RawMessage, model any) {
	t.Helper()
	var properties []bookRenderOriginalProperty
	bookRenderOriginalDecode(t, raw, &properties)
	fields := bookRenderOriginalModelFields(t, model)
	if len(properties) != len(fields) {
		t.Fatalf("complete original model property count differs: %T: %d != %d", model, len(fields), len(properties))
	}
	for _, p := range properties {
		f, ok := fields[p.Name]
		if !ok {
			t.Fatalf("unknown original property %T.%s", model, p.Name)
		}
		switch p.Type {
		case "System.String":
			var text legacy.Text
			bookRenderOriginalDecode(t, p.Value, &text)
			f.Set(reflect.ValueOf(text))
		case "System.Int64", "System.Int32":
			var s string
			bookRenderOriginalDecode(t, p.Value, &s)
			n, err := strconv.ParseInt(s, 10, 64)
			if err != nil {
				t.Fatal(err)
			}
			f.SetInt(n)
		case "System.Decimal":
			var s string
			bookRenderOriginalDecode(t, p.Value, &s)
			decimal, err := legacy.ParseDecimal(s)
			if err != nil {
				t.Fatal(err)
			}
			f.Set(reflect.ValueOf(decimal))
		case "System.DateTime":
			var s string
			bookRenderOriginalDecode(t, p.Value, &s)
			if s != "0" {
				t.Fatalf("render input fixture has unhandled non-default DateTime %s", s)
			}
			if f.Type() == reflect.TypeOf(legacy.CLRDateTimeValue{}) {
				f.Set(reflect.ValueOf(legacy.CLRDateTimeValue{}))
			} else {
				f.Set(reflect.ValueOf(time.Date(1, 1, 1, 0, 0, 0, 0, legacy.Shanghai())))
			}
		default:
			if string(p.Value) != "null" || (f.Kind() != reflect.Interface && f.Kind() != reflect.Pointer) {
				t.Fatalf("unhandled render input property %T.%s %s", model, p.Name, p.Type)
			}
		}
	}
}

func bookRenderOriginalSeed(t *testing.T, input bookRenderOriginalState) *WAPBookListState {
	t.Helper()
	s := &WAPBookListState{WAPLoadBodyState: &WAPLoadBodyState{SIDReadState: &SIDReadState{}}}
	text := map[string]*legacy.Text{"a": &s.InstanceName, "action": &s.Action, "linkURL": &s.LinkURL, "linkTOP": &s.LinkTOP, "condition": &s.Condition, "stype": &s.SType, "stypename": &s.STypeName, "ERROR": &s.ERROR, "stypelink": &s.STypeLink, "type": &s.Type, "key": &s.Key, "downLink": &s.DownLink, "IP": &s.IP, "UA": &s.UA, "classid": &s.ClassID, "cs": &s.CS, "fid": &s.FID, "http_start": &s.HTTPStart, "lang": &s.Lang, "myua": &s.MyUA, "nickname": &s.Nickname, "r": &s.R, "sessionid": &s.SessionID, "sid": &s.SID, "sid1": &s.SID1, "sid1Session": &s.SID1Session, "sid2": &s.SID2, "sidtemp": &s.SIDTemp, "siteid": &s.SiteID, "userid": &s.UserID, "ver": &s.Ver, "width": &s.Width}
	numbers := map[string]*int64{"kk": &s.KK, "index": &s.Index, "total": &s.Total, "pageSize": &s.PageSize, "CurrentPage": &s.CurrentPage}
	for _, f := range input.Fields {
		if out := text[f.Name]; out != nil {
			bookRenderOriginalDecode(t, f.Value, out)
			continue
		}
		if out := numbers[f.Name]; out != nil {
			var number string
			bookRenderOriginalDecode(t, f.Value, &number)
			value, err := strconv.ParseInt(number, 10, 64)
			if err != nil {
				t.Fatal(err)
			}
			*out = value
			continue
		}
		if string(f.Value) == "null" {
			continue
		}
		switch f.Name {
		case "classVo":
			s.Class = NewWAPClassModel()
			bookRenderOriginalHydrate(t, f.Value, s.Class)
		case "userVo":
			s.User = NewWAPUserModel()
			bookRenderOriginalHydrate(t, f.Value, s.User)
		case "adVo":
			s.Ad = NewWAPAdShowModel()
			bookRenderOriginalHydrate(t, f.Value, s.Ad)
		case "wmlVo":
			s.WML = &WAPWMLContext{}
			bookRenderOriginalHydrate(t, f.Value, s.WML)
		case "strhtml":
			var buffer struct{ Text legacy.Text }
			bookRenderOriginalDecode(t, f.Value, &buffer)
			s.HTML = &buffer.Text
		case "listVo", "listVoTop":
			var list struct {
				Count int
				Items []json.RawMessage
			}
			bookRenderOriginalDecode(t, f.Value, &list)
			if list.Count != len(list.Items) {
				t.Fatal("original list count mismatch")
			}
			rows := &WAPBBSList{Rows: make([]*WAPBBSModel, len(list.Items))}
			for i, row := range list.Items {
				if string(row) != "null" {
					rows.Rows[i] = NewWAPBBSModel()
					bookRenderOriginalHydrate(t, row, rows.Rows[i])
				}
			}
			if f.Name == "listVo" {
				s.List = rows
			} else {
				s.ListTop = rows
			}
		default:
			t.Fatalf("non-null initial field was not mapped: %s", f.Name)
		}
	}
	return s
}

func bookRenderOriginalValue(t *testing.T, value any) any {
	t.Helper()
	if wapNullModelReference(value) {
		return nil
	}
	switch v := value.(type) {
	case legacy.Text:
		return v
	case int64:
		return strconv.FormatInt(v, 10)
	case legacy.Decimal:
		return v.String()
	case bool:
		return v
	case time.Time:
		date, err := legacy.CLRBusinessDateTime(v, 0)
		if err != nil {
			t.Fatal(err)
		}
		return strconv.FormatInt(date.Ticks, 10)
	case legacy.CLRDateTimeValue:
		return strconv.FormatInt(v.Ticks, 10)
	case *legacy.Text:
		return struct {
			Text   legacy.Text `json:"text"`
			Length int         `json:"length"`
		}{*v, len(*v)}
	case *WAPBBSList:
		items := make([]any, len(v.Rows))
		for i, row := range v.Rows {
			items[i] = bookRenderOriginalValue(t, row)
		}
		return struct {
			Count int   `json:"count"`
			Items []any `json:"items"`
		}{len(items), items}
	case *WAPUserModel, *WAPClassModel, *WAPAdShowModel, *WAPBBSModel, *WAPWMLContext:
		fields := bookRenderOriginalModelFields(t, value)
		properties := make([]bookRenderOriginalProperty, 0, len(fields))
		for name, field := range fields {
			actual := field.Interface()
			if user, ok := value.(*WAPUserModel); ok {
				var err error
				actual, err = user.Get(name)
				if err != nil {
					t.Fatal(err)
				}
			}
			kind := ""
			switch actual.(type) {
			case legacy.Text:
				kind = "System.String"
			case int64:
				kind = "System.Int64"
			case legacy.Decimal:
				kind = "System.Decimal"
			case time.Time, legacy.CLRDateTimeValue:
				kind = "System.DateTime"
			default:
				switch name {
				case "siteVo":
					kind = "KeLin.ClassManager.Model.user_Model"
				case "userVo":
					kind = "KeLin.ClassManager.Model.user_Model"
				case "classVo":
					kind = "KeLin.ClassManager.Model.class_Model"
				default:
					t.Fatalf("unmapped original property type %T.%s %T", value, name, actual)
				}
			}
			properties = append(properties, bookRenderOriginalProperty{Name: name, Type: kind, Value: bookPageOriginalJSON(t, bookRenderOriginalValue(t, actual))})
		}
		sort.Slice(properties, func(i, j int) bool { return properties[i].Name < properties[j].Name })
		return properties
	default:
		t.Fatalf("unmapped render snapshot %T", value)
		return nil
	}
}

func bookRenderOriginalFields(t *testing.T, s *WAPBookListState, schema []bookPageOriginalField) []bookPageOriginalField {
	t.Helper()
	derived := map[string]any{"a": s.InstanceName, "action": s.Action, "linkURL": s.LinkURL, "linkTOP": s.LinkTOP, "condition": s.Condition, "stype": s.SType, "stypename": s.STypeName, "ERROR": s.ERROR, "stypelink": s.STypeLink, "type": s.Type, "key": s.Key, "downLink": s.DownLink, "listVo": s.List, "listVoTop": s.ListTop, "strhtml": s.HTML, "adVo": s.Ad, "kk": s.KK, "index": s.Index, "total": s.Total, "pageSize": s.PageSize, "CurrentPage": s.CurrentPage}
	b := s.WAPLoadBodyState
	inherited := map[string]any{"IP": b.IP, "UA": b.UA, "MainBll": b.BLL, "TJ": b.TJ, "classVo": b.Class, "classid": b.ClassID, "cs": b.CS, "e": b.VersionValues, "fid": b.FID, "http_start": b.HTTPStart, "lang": b.Lang, "myCss": b.CSS, "myua": b.MyUA, "nickname": b.Nickname, "r": b.R, "sessionid": b.SessionID, "sid": b.SID, "sid1": b.SID1, "sid1Session": b.SID1Session, "sid2": b.SID2, "sidtemp": b.SIDTemp, "siteVo": b.Site, "siteid": b.SiteID, "userVo": b.User, "userid": b.UserID, "ver": b.Ver, "width": b.Width, "wmlVo": b.WML, "KL_ISREG": nil, "KL_SITEID": nil, "KL_VERSION": nil}
	out := make([]bookPageOriginalField, len(schema))
	for i, f := range schema {
		values := inherited
		if f.Owner == "KeLin.WebSite.bbs.Book_List" {
			values = derived
		}
		value, ok := values[f.Name]
		if !ok {
			t.Fatalf("unmapped original render page field %s::%s", f.Owner, f.Name)
		}
		v := reflect.ValueOf(value)
		if v.IsValid() && v.Kind() == reflect.Slice && v.IsNil() {
			value = nil
		}
		f.Value = bookPageOriginalJSON(t, bookRenderOriginalValue(t, value))
		out[i] = f
	}
	return out
}

func bookRenderOriginalEqual(t *testing.T, label string, got, want any) {
	t.Helper()
	decode := func(value any) any {
		var result any
		bookRenderOriginalDecode(t, bookPageOriginalJSON(t, value), &result)
		return result
	}
	if !reflect.DeepEqual(decode(got), decode(want)) {
		t.Fatalf("original template mismatch: %s", label)
	}
}

func TestWAPBookListRenderOriginalTemplate(t *testing.T) {
	file, err := os.Open("testdata/csharp_wap_bbs_template.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	reader, err := gzip.NewReader(file)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	hash := sha256.New()
	stream := io.TeeReader(reader, hash)
	var fixture bookRenderOriginalFixture
	if err := json.NewDecoder(stream).Decode(&fixture); err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(io.Discard, stream); err != nil {
		t.Fatal(err)
	}
	// Freeze the exact uncompressed receipt after two fresh CLR replays.
	if fmt.Sprintf("%X", hash.Sum(nil)) != "06F47DEFC505E96372D363A9C0785E8F312A216875D0CBAA1B53ED9533C0ED50" {
		t.Fatal("original template receipt hash changed")
	}
	if fixture.Version != 1 || fixture.WebsiteSHA256 != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" || fixture.ClassSHA256 != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || fixture.TemplateSHA256 != "86CB6CA12CEBACA7077DFF5E7409AD07A2A20EE034E0B6020E236D0B5DD141A9" || len(fixture.Cases) != 140 {
		t.Fatal("original template fixture identity/count differs")
	}
	for i, want := range fixture.Cases {
		t.Run(fmt.Sprintf("%03d_%s_%s", i, want.Variant, want.ListMode), func(t *testing.T) {
			s := bookRenderOriginalSeed(t, want.Initial)
			var local *legacy.Text
			body := legacy.Text{}
			events := []bookRenderOriginalEvent{}
			counts := map[string]int{}
			synthetic := errors.New("synthetic original template boundary failure")
			terminal := errors.New("synthetic original template End terminal")
			state := func() bookRenderOriginalState {
				return bookRenderOriginalState{Fields: bookRenderOriginalFields(t, s, want.Initial.Fields), Local: bookPageOriginalJSON(t, bookRenderOriginalValue(t, local)), Body: append(legacy.Text{}, body...)}
			}
			record := func(stage string, details any) error {
				counts[stage]++
				events = append(events, bookRenderOriginalEvent{Stage: stage, Ordinal: counts[stage], Details: bookPageOriginalJSON(t, details), State: state()})
				if want.Failure == fmt.Sprintf("%s:%d", stage, counts[stage]) {
					return synthetic
				}
				return nil
			}
			response := &WAPBookListResponse{
				Write: func(value legacy.Text) error {
					if err := record("write-text", map[string]any{"value": value}); err != nil {
						return err
					}
					body = append(body, value...)
					return nil
				},
				WriteBuilder: func(value *legacy.Text) error {
					if err := record("write-builder", map[string]any{"value": bookRenderOriginalValue(t, value)}); err != nil {
						return err
					}
					if value != nil {
						body = append(body, (*value)...)
					}
					return nil
				},
				Clear: func() error {
					if err := record("clear", map[string]any{}); err != nil {
						return err
					}
					body = body[:0]
					return nil
				},
				End: func() error {
					if err := record("end", map[string]any{"terminal": want.Terminal}); err != nil {
						return err
					}
					if want.Terminal {
						return terminal
					}
					return nil
				},
			}
			context := func(w *WAPWMLContext) map[string]any {
				return map[string]any{"same_context": w == s.WML, "context_null": w == nil}
			}
			steps := WAPBookListRenderSteps{
				Model: WAPBodyUserSteps{UserText: func(model any, property string) (legacy.Text, error) {
					user, ok := model.(*WAPUserModel)
					if !ok || user == nil {
						return nil, legacy.ErrCLRNullString
					}
					value, err := user.Get(property)
					if err != nil {
						return nil, err
					}
					text, ok := value.(legacy.Text)
					if !ok {
						t.Fatalf("real original user property is not text: %s %T", property, value)
					}
					return text, nil
				}},
				Top: func(title legacy.Text, w *WAPWMLContext) (*legacy.Text, error) {
					details := context(w)
					details["title"] = title
					if err := record("top", details); err != nil {
						return nil, err
					}
					if want.TopNull {
						return nil, nil
					}
					out := bookRenderOriginalConcat(legacy.TextFromString("<TOP:"), title, legacy.TextFromString(">"))
					return &out, nil
				},
				Down: func(w *WAPWMLContext) (*legacy.Text, error) {
					if err := record("down", context(w)); err != nil {
						return nil, err
					}
					if want.DownNull {
						return nil, nil
					}
					out := legacy.TextFromString("<DOWN>")
					return &out, nil
				},
				Convert: func(text legacy.Text, w *WAPWMLContext) (legacy.Text, error) {
					details := context(w)
					details["text"] = text
					if err := record("convert", details); err != nil {
						return nil, err
					}
					if want.ConvertNull {
						return nil, nil
					}
					return bookRenderOriginalConcat(legacy.TextFromString("<CONVERT>"), text, legacy.TextFromString("</CONVERT>")), nil
				},
				VS: func(w *WAPWMLContext) (legacy.Text, error) {
					if err := record("vs", context(w)); err != nil {
						return nil, err
					}
					return legacy.TextFromString("<VS>"), nil
				},
				WebList: func(column legacy.Text) (legacy.Text, error) {
					if err := record("web-list", map[string]any{"column": column}); err != nil {
						return nil, err
					}
					return want.Web, nil
				},
				WMLManager: func(allowed, admin legacy.Text) (bool, error) {
					if err := record("check-manager", map[string]any{"allowed": allowed, "admin": admin}); err != nil {
						return false, err
					}
					return want.Manager, nil
				},
				HTMLManager: func(user, level, admin legacy.Text) (bool, error) {
					if err := record("user-manager", map[string]any{"user": user, "level": level, "admin": admin}); err != nil {
						return false, err
					}
					return want.Manager, nil
				},
				Response: func() (*WAPBookListResponse, error) {
					if err := record("response-get", map[string]any{"receiver": "response"}); err != nil {
						return nil, err
					}
					if counts["response-get"] == want.NullResponse {
						return nil, nil
					}
					return response, nil
				},
				ObserveBuffer: func(buffer *legacy.Text) error {
					local = buffer
					return record("local-created", map[string]any{"same_main": buffer == s.HTML})
				},
				LiteralWrite: func(text legacy.Text) error {
					if err := record("literal", map[string]any{"value": text}); err != nil {
						return err
					}
					body = append(body, text...)
					return nil
				},
			}
			err := RenderWAPBookList(s, steps)
			kind := ""
			switch {
			case err == nil:
			case errors.Is(err, synthetic):
				kind = "System.InvalidOperationException"
			case errors.Is(err, terminal):
				kind = "LegacyTemplateTerminal"
			case errors.Is(err, legacy.ErrCLRNullString):
				kind = "System.NullReferenceException"
			default:
				t.Fatalf("unmapped Go render error: %v", err)
			}
			wantKind := ""
			if want.Error.Exception != nil {
				wantKind = *want.Error.Exception
			}
			if kind != wantKind {
				t.Fatalf("original exception mismatch: got %q want %q (%v)", kind, wantKind, err)
			}
			if len(events) != len(want.Events) {
				t.Fatalf("original event count differs: got %d want %d", len(events), len(want.Events))
			}
			for n, event := range events {
				expect := want.Events[n]
				if event.Stage != expect.Stage || event.Ordinal != expect.Ordinal {
					t.Fatalf("original event %d order differs: %s:%d != %s:%d", n, event.Stage, event.Ordinal, expect.Stage, expect.Ordinal)
				}
				bookRenderOriginalEqual(t, fmt.Sprintf("event %d %s details", n, event.Stage), event.Details, expect.Details)
				bookRenderOriginalEqual(t, fmt.Sprintf("event %d %s full state", n, event.Stage), event.State, expect.State)
			}
			bookRenderOriginalEqual(t, "final full state", state(), want.State)
		})
	}
}
