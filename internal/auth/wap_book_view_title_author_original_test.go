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

type viewTitleInput struct {
	Name, Title, Shown, Pub, SiteID, Instance, ClassID, LPage, STypeLink, SID, Failure legacy.Text
	HTTPStart                                                                          legacy.Text `json:"http_start"`
	ModelID                                                                            string      `json:"model_id"`
	MissingAuthor                                                                      bool        `json:"missing_author"`
	MissingBook                                                                        bool        `json:"missing_book"`
	MissingWML                                                                         bool        `json:"missing_wml"`
	FailureOrdinal                                                                     int         `json:"failure_ordinal"`
}
type viewTitleState struct {
	Fields []viewPreludeField
	Inputs []struct {
		Name  string
		Value json.RawMessage
	}
	WMLTitle   json.RawMessage `json:"wml_title"`
	WMLID      json.RawMessage `json:"wml_id"`
	BookSame   bool            `json:"book_same"`
	AuthorSame bool            `json:"author_same"`
	WMLSame    bool            `json:"wml_same"`
}
type viewTitleEvent struct {
	Stage   string
	Details json.RawMessage
	State   viewTitleState
}
type viewTitleCase struct {
	Name  string
	Input viewTitleInput
	Error struct {
		Exception  string
		Cause      string `json:"cause_exception"`
		Ad         bool   `json:"ad_terminal"`
		Controlled bool   `json:"controlled_dependency_failure"`
		Original   bool   `json:"original_clr_failure"`
	}
	AdCalls       int  `json:"ad_calls"`
	FallbackCalls int  `json:"fallback_calls"`
	CatchEntries  int  `json:"original_outer_catch_entries"`
	Forbidden     int  `json:"forbidden_suffix_entries"`
	Completed     bool `json:"full_page_completed"`
	Events        []viewTitleEvent
	State         viewTitleState
}
type viewTitleProbeError struct {
	Stage string
	Ad    bool
}

func (e *viewTitleProbeError) Error() string { return "controlled title/author: " + e.Stage }

// The frozen receipt starts at the original first title getter. This Go leaf
// begins after that title's GetShowImg/setter; prefix and outer-catch events
// are not presented as coverage of the continuation.
func TestWAPBookViewTitleAuthorOriginalContinuation(t *testing.T) {
	f, err := os.Open("testdata/csharp_wap_bbs_view_title_author.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	h := sha256.New()
	stream := io.TeeReader(r, h)
	d := json.NewDecoder(stream)
	if tok, err := d.Token(); err != nil || tok != json.Delim('{') {
		t.Fatal("title receipt object", err)
	}
	count, included, excluded := 0, 0, 0
	for d.More() {
		key, err := d.Token()
		if err != nil {
			t.Fatal(err)
		}
		switch key {
		case "version":
			var v int
			if err := d.Decode(&v); err != nil || v != 1 {
				t.Fatal("title receipt version", err)
			}
		case "website_sha256", "class_sha256", "ubb_sha256":
			var v string
			if err := d.Decode(&v); err != nil {
				t.Fatal(err)
			}
			want := map[string]string{"website_sha256": "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35", "class_sha256": "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A", "ubb_sha256": "FE9FB1A16493722938588BFFECF24F00A95E1010363E89CB8D740A021235FDDD"}[key.(string)]
			if v != want {
				t.Fatal("title original DLL identity")
			}
		case "audit":
			var a struct {
				Stores  int   `json:"body_stores"`
				Guards  int   `json:"guarded_suffix_instructions"`
				Allowed []int `json:"allowed_original_offsets"`
				Try     int   `json:"outer_try_start"`
				Catch   int   `json:"outer_catch_start"`
				Entry   int   `json:"prepared_entry_branch_target"`
				Ad      int   `json:"ad_boundary"`
				NOP     bool  `json:"prepared_prefix_instructions_are_nop"`
				Shapes  []struct {
					Method       string
					Instructions int
					SHA          string `json:"il_sha256_utf8"`
				}
			}
			if err := d.Decode(&a); err != nil {
				t.Fatal(err)
			}
			if a.Stores != 3 || a.Guards != 6298 || len(a.Allowed) != 139 || a.Try != 0x407 || a.Catch != 0x55bd || a.Entry != 0x4dcf || a.Ad != 0x4f66 || !a.NOP || len(a.Shapes) != 11 {
				t.Fatal("title prepared IL/guards shape")
			}
			if a.Shapes[0].Instructions != 6 || a.Shapes[0].SHA != "33F4D6823B15BFAFA3D3BEFF23026A428F9F6DE7E929FEAC344CCCC121A83734" || a.Shapes[1].SHA != "FD90FA9C760ECF56B906D9106F3BDF830D1A3C969240FA058F313FC684E77397" || a.Shapes[9].Instructions != 6715 || a.Shapes[9].SHA != "B8ED8D579F21CEAC31FD5620BDFBC606C9811F51F4CA19D7BCBB046512E2FE8F" {
				t.Fatal("title original constructor/setter/body IL")
			}
		case "cases":
			if tok, err := d.Token(); err != nil || tok != json.Delim('[') {
				t.Fatal(err)
			}
			for d.More() {
				var c viewTitleCase
				if err := d.Decode(&c); err != nil {
					t.Fatal(err)
				}
				count++
				start := viewTitleContinuationStart(t, c)
				if start < 0 {
					excluded++
					continue
				}
				included++
				t.Run(c.Name, func(t *testing.T) { viewTitleReplay(t, c, start) })
				if c.Name == "author-missing" {
					t.Run("default-model-and-setters", func(t *testing.T) { viewTitleDefaultReplay(t, c) })
				}
			}
			if _, err := d.Token(); err != nil {
				t.Fatal(err)
			}
		default:
			var raw json.RawMessage
			if err := d.Decode(&raw); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := d.Token(); err != nil {
		t.Fatal(err)
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		t.Fatal("title trailing JSON", err)
	}
	if _, err := io.Copy(io.Discard, stream); err != nil {
		t.Fatal(err)
	}
	if count != 41 || included != 35 || excluded != 6 || fmt.Sprintf("%X", h.Sum(nil)) != "0F0CA00E1368B5739D81522A562418EB2053F2EA99B6561C65FB0D7C25B2E680" {
		t.Fatalf("title full receipt/count coverage differs count=%d included=%d excluded=%d", count, included, excluded)
	}
}

func viewTitleContinuationStart(t *testing.T, c viewTitleCase) int {
	t.Helper()
	if c.Completed || c.Forbidden != 0 || c.CatchEntries != 1 || c.Error.Exception != "LegacyWapBBSViewTitleAuthorOracle+CatchBoundary" || len(c.Events) == 0 || c.Events[len(c.Events)-1].Stage != "original-outer-catch-entry" {
		t.Fatal("original controlled terminal/catch accounting")
	}
	if len(c.State.Fields) != 31 || len(c.State.Inputs) != 6 {
		t.Fatal("original title snapshot width")
	}
	for i, e := range c.Events {
		if e.Stage != "setter-completed" {
			continue
		}
		var detail struct{ Name, Receiver string }
		if err := json.Unmarshal(e.Details, &detail); err != nil {
			t.Fatal(err)
		}
		if detail.Name == "book_title" && detail.Receiver == "book" {
			if i+1 < len(c.Events) && c.Events[i+1].Stage == "getter" {
				var next struct{ Name string }
				if err := json.Unmarshal(c.Events[i+1].Details, &next); err != nil {
					t.Fatal(err)
				}
				if next.Name == "book_title" {
					return i + 1
				}
			}
			return -1
		}
	}
	return -1
}

func viewTitleValue(t *testing.T, value any) any {
	t.Helper()
	if wapNullModelReference(value) {
		return map[string]any{"kind": "null"}
	}
	v := reflect.ValueOf(value)
	if v.Kind() == reflect.Slice && v.IsNil() {
		return map[string]any{"kind": "null"}
	}
	switch x := value.(type) {
	case legacy.Text:
		return map[string]any{"kind": "text", "text": x}
	case int64:
		return map[string]any{"kind": "number", "number": strconv.FormatInt(x, 10), "number_type": "System.Int64"}
	case legacy.Decimal:
		return map[string]any{"kind": "number", "number": x.String(), "number_type": "System.Decimal"}
	case legacy.CLRDateTimeValue:
		return map[string]any{"kind": "date", "ticks": strconv.FormatInt(x.Ticks, 10), "date_kind": x.Kind}
	case time.Time:
		d, err := legacy.CLRBusinessDateTime(x, 0)
		if err != nil {
			t.Fatal(err)
		}
		return viewTitleValue(t, d)
	case *legacy.Text:
		return map[string]any{"kind": "builder", "text": *x, "length": len(*x), "capacity": cap(*x)}
	case *WAPBBSModel, *WAPAdShowModel, *WAPUserModel:
		kind := "KeLin.ClassManager.Model.wap_bbs_Model"
		tag := "json"
		adNames := map[string]string{"ID": "id", "SiteID": "siteid", "SysType": "systype", "SecondShowTop": "secondShowTop", "SecondShowDown": "secondShowDown", "ThreeShowTop": "threeShowTop", "ThreeShowDown": "threeShowDown", "HangBiaoShi": "HangBiaoShi", "MakerID": "makerid"}
		if _, ok := value.(*WAPAdShowModel); ok {
			kind = "KeLin.ClassManager.Model.sys_ad_show_Model"
		}
		if _, ok := value.(*WAPUserModel); ok {
			kind = "KeLin.ClassManager.Model.user_Model"
			tag = "legacy"
		}
		ps := []map[string]any{}
		m := reflect.ValueOf(value).Elem()
		for i := 0; i < m.NumField(); i++ {
			f := m.Type().Field(i)
			name := f.Tag.Get(tag)
			if _, ok := value.(*WAPAdShowModel); ok {
				name = adNames[f.Name]
			}
			if name == "" {
				t.Fatalf("unmapped title model field %s", f.Name)
			}
			ps = append(ps, map[string]any{"name": name, "value": viewTitleValue(t, m.Field(i).Interface())})
		}
		sort.Slice(ps, func(i, j int) bool { return ps[i]["name"].(string) < ps[j]["name"].(string) })
		return map[string]any{"kind": "model", "type": kind, "properties": ps}
	default:
		t.Fatalf("unmapped title value %T", value)
		return nil
	}
}

func viewTitleSnapshot(t *testing.T, s *WAPBookViewState, schema viewTitleState, book *WAPBBSModel, author *WAPUserModel, wml *WAPWMLContext) viewTitleState {
	fields := map[string]any{"a": s.InstanceName, "KL_ShowPreNextTitle_bbs": s.ShowPreNextTitle, "id": s.ID, "adVo": s.Ad, "bookVo": s.Book, "relistVo": s.ReplyList, "relistVoTop": s.ReplyListTop, "vlistVo": s.VoteList, "facelist": s.Faces, "facelistImg": s.FaceImages, "reShowInfo": s.ReplyShowInfo, "strhtml": s.HTML, "preNextTitle": s.PreNextTitle, "lpage": s.LPage, "content": s.Content, "view": s.View, "viewLeave": s.ViewLeave, "ERROR": s.ERROR, "stype": s.SType, "stypelink": s.STypeLink, "threePageType": s.ThreePageType, "linkURL": s.LinkURL, "http_start_url": s.HTTPStartURL, "state": s.State, "type": s.Type, "downLink": s.DownLink, "k": s.K, "totalPage": s.TotalPage, "pageSize": s.PageSize, "CurrentPage": s.CurrentPage, "toUserVo": s.ToUser}
	out := viewTitleState{Fields: make([]viewPreludeField, 0, len(schema.Fields)), BookSame: s.Book == book, AuthorSame: wapNullModelReference(s.ToUser) && author == nil || s.ToUser == author, WMLSame: s.WML == wml}
	for _, f := range schema.Fields {
		v, ok := fields[f.Name]
		if !ok {
			t.Fatalf("unmapped title field %s", f.Name)
		}
		value := viewTitleValue(t, v)
		if f.Type == "System.Int32" {
			value.(map[string]any)["number_type"] = "System.Int32"
		}
		f.Value = viewPreludeJSON(t, value)
		out.Fields = append(out.Fields, f)
	}
	inputs := map[string]any{"siteid": s.SiteID, "classid": s.ClassID, "userid": s.UserID, "IP": s.IP, "sid": s.SID, "http_start": s.HTTPStart}
	for _, f := range schema.Inputs {
		v, ok := inputs[f.Name]
		if !ok {
			t.Fatalf("unmapped title input %s", f.Name)
		}
		f.Value = viewPreludeJSON(t, viewTitleValue(t, v))
		out.Inputs = append(out.Inputs, f)
	}
	var title any
	var id any
	if wml != nil {
		title = wml.Title
		id = wml.ID
	}
	out.WMLTitle = viewPreludeJSON(t, viewTitleValue(t, title))
	out.WMLID = viewPreludeJSON(t, viewTitleValue(t, id))
	return out
}

func viewTitlePrepare(t *testing.T, in viewTitleInput) (*WAPBookViewState, *WAPBBSModel, *WAPUserModel, *WAPWMLContext) {
	s, err := NewWAPBookViewState(func(name legacy.Text) (legacy.Text, error) {
		if textEqual(name, "InstanceName") {
			return legacy.TextFromString("instance-A"), nil
		}
		return legacy.TextFromString("1"), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	book := NewWAPBBSModel()
	id, err := strconv.ParseInt(in.ModelID, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	book.ID = id
	book.BookTitle = in.Shown
	book.BookPub = in.Pub
	book.BookContent = legacy.TextFromString("unreached-content")
	author := NewWAPUserModel()
	author.UserID = 23
	author.SiteID = 1000
	author.City = legacy.TextFromString("existing-city")
	author.Nickname = legacy.TextFromString("author-fixture")
	if in.MissingAuthor {
		author = nil
	}
	wml := &WAPWMLContext{}
	if in.MissingWML {
		wml = nil
	}
	s.InstanceName = in.Instance
	s.Book = book
	s.WML = wml
	s.ID = legacy.TextFromString("route-input-id")
	s.SiteID = in.SiteID
	s.ClassID = in.ClassID
	s.UserID = legacy.TextFromString("request-user")
	s.IP = legacy.TextFromString("127.0.0.8")
	s.SID = in.SID
	s.HTTPStart = in.HTTPStart
	s.LPage = in.LPage
	s.STypeLink = in.STypeLink
	return s, book, author, wml
}

func viewTitleReplay(t *testing.T, c viewTitleCase, start int) {
	in := c.Input
	s, book, author, wml := viewTitlePrepare(t, in)
	events := []viewTitleEvent{}
	failures, adCalls, fallbackCalls := 0, 0, 0
	for _, e := range c.Events[:start] {
		if e.Stage == in.Failure.String() {
			failures++
		}
	}
	snapshot := func() viewTitleState { return viewTitleSnapshot(t, s, c.State, book, author, wml) }
	event := func(stage string, details any) error {
		events = append(events, viewTitleEvent{stage, viewPreludeJSON(t, details), snapshot()})
		if stage == in.Failure.String() {
			failures++
			if failures == in.FailureOrdinal {
				return &viewTitleProbeError{Stage: stage}
			}
		}
		return nil
	}
	getter := func(m *WAPBBSModel, name string) (any, error) {
		if e := event("getter", map[string]any{"name": name, "receiver": "book", "receiver_null": m == nil}); e != nil {
			return nil, e
		}
		if m == nil {
			return nil, legacy.ErrCLRNullString
		}
		var value any
		switch name {
		case "book_title":
			value = m.BookTitle
		case "book_pub":
			value = m.BookPub
		case "id":
			value = m.ID
		default:
			t.Fatalf("unexpected title getter %s", name)
		}
		if e := event("getter-completed", map[string]any{"name": name, "value": viewTitleValue(t, value)}); e != nil {
			return nil, e
		}
		return value, nil
	}
	setter := func(receiver any, name string, value any, tag string, write func() error, read func() any) error {
		if e := event("setter", map[string]any{"name": name, "value": viewTitleValue(t, value), "receiver": tag, "receiver_null": wapNullModelReference(receiver)}); e != nil {
			return e
		}
		if wapNullModelReference(receiver) {
			return legacy.ErrCLRNullString
		}
		if err := write(); err != nil {
			return err
		}
		return event("setter-completed", map[string]any{"name": name, "value": viewTitleValue(t, read()), "receiver": tag})
	}
	var userBLL, adBLL any
	p := WAPBookViewTitleAuthorSteps{}
	p.BookText = func(m *WAPBBSModel, n string) (legacy.Text, error) {
		v, e := getter(m, n)
		if e != nil {
			return nil, e
		}
		return v.(legacy.Text), nil
	}
	p.BookNumber = func(m *WAPBBSModel, n string) (int64, error) {
		v, e := getter(m, n)
		if e != nil {
			return 0, e
		}
		return v.(int64), nil
	}
	p.WMLText = func(m *WAPWMLContext, n string, v legacy.Text) error {
		return setter(m, n, v, "wml", func() error { m.Title = v; return nil }, func() any { return m.Title })
	}
	p.WMLNumber = func(m *WAPWMLContext, n string, v int64) error {
		return setter(m, n, v, "wml", func() error { m.ID = v; return nil }, func() any { return m.ID })
	}
	p.NewUser = func(instance legacy.Text) (any, error) {
		if e := event("user-bll-constructor", map[string]any{"instance": instance}); e != nil {
			return nil, e
		}
		userBLL = &struct{ Name string }{"author"}
		if e := event("user-bll-constructor-completed", map[string]any{"instance": instance}); e != nil {
			return nil, e
		}
		return userBLL, nil
	}
	p.UserInfo = func(bll any, pub, site legacy.Text) (any, error) {
		if e := event("author-query", map[string]any{"pub": pub, "siteid": site, "user_same": bll == userBLL, "receiver_null": wapNullModelReference(bll)}); e != nil {
			return nil, e
		}
		if e := event("author-query-completed", map[string]any{"result": viewTitleValue(t, author)}); e != nil {
			return nil, e
		}
		if author == nil {
			return nil, nil
		}
		return author, nil
	}
	p.NewUserModel = func() (any, error) {
		fallbackCalls++
		if e := event("fallback-author-constructor", map[string]any{"ordinal": fallbackCalls}); e != nil {
			return nil, e
		}
		model := NewWAPUserModel()
		if e := event("fallback-author-constructor-completed", map[string]any{"result": viewTitleValue(t, model)}); e != nil {
			return nil, e
		}
		return model, nil
	}
	p.UserText = func(m any, n string, v legacy.Text) error {
		return setter(m, n, v, "fallback-author", func() error { return m.(*WAPUserModel).Set(n, v) }, func() any { return m.(*WAPUserModel).City })
	}
	p.AfterStore = func(_ *WAPBookViewState, n string, v any) error {
		offset := 0x4f41
		if n == "toUserVo" {
			offset = 0x4e47
			if fallbackCalls > 0 {
				offset = 0x3cd2
			}
		}
		return event("store", map[string]any{"name": n, "original_offset": offset, "value": viewTitleValue(t, v)})
	}
	p.NewAd = func(instance legacy.Text) (any, error) {
		if e := event("ad-bll-constructor", map[string]any{"instance": instance}); e != nil {
			return nil, e
		}
		adBLL = &struct{ Name string }{"ad"}
		if e := event("ad-bll-constructor-completed", map[string]any{"instance": instance}); e != nil {
			return nil, e
		}
		return adBLL, nil
	}
	p.AdModel = func(ad any, sql legacy.Text) (*WAPAdShowModel, error) {
		adCalls++
		if e := event("ad-query-terminal", map[string]any{"sql": sql, "ad_same": ad == adBLL, "receiver_null": wapNullModelReference(ad), "original_offset": 0x4f66}); e != nil {
			return nil, e
		}
		return nil, &viewTitleProbeError{Ad: true}
	}
	p.Next = func(*WAPBookViewState, any, any) error {
		t.Fatal("controlled first ad boundary was bypassed")
		return nil
	}
	err := LoadWAPBookViewTitleAuthor(s, p)
	cause := ""
	var probe *viewTitleProbeError
	if errors.As(err, &probe) {
		cause = "System.InvalidOperationException"
		if probe.Ad {
			cause = "LegacyWapBBSViewTitleAuthorOracle+AdBoundary"
		}
	} else if errors.Is(err, legacy.ErrCLRNullString) {
		cause = "System.NullReferenceException"
	} else {
		t.Fatalf("unexpected continuation cause: %v", err)
	}
	if cause != c.Error.Cause || adCalls != c.AdCalls || fallbackCalls != c.FallbackCalls {
		t.Fatalf("title continuation error/accounting cause=%s ad=%d fallback=%d", cause, adCalls, fallbackCalls)
	}
	viewPreludeEqual(t, events, c.Events[start:len(c.Events)-1], "title continuation original events/state")
	viewPreludeEqual(t, snapshot(), c.State, "title continuation all fields/inputs/context/identity")
}

// Default model creation and setters are tested without substituting their
// callbacks. Only provider/query boundaries are controlled, as in the receipt.
func viewTitleDefaultReplay(t *testing.T, c viewTitleCase) {
	s, book, author, wml := viewTitlePrepare(t, c.Input)
	stop := errors.New("controlled first ad query")
	var user, ad any
	authorCalls, adCalls := 0, 0
	p := WAPBookViewTitleAuthorSteps{NewUser: func(instance legacy.Text) (any, error) {
		viewPreludeEqual(t, instance, c.Input.Instance, "default author instance")
		user = &struct{ Name string }{"user"}
		return user, nil
	}, UserInfo: func(bll any, pub, site legacy.Text) (any, error) {
		authorCalls++
		if bll != user {
			t.Fatal("default author BLL identity")
		}
		viewPreludeEqual(t, pub, c.Input.Pub, "default pub")
		viewPreludeEqual(t, site, c.Input.SiteID, "default author site")
		return nil, nil
	}, NewAd: func(instance legacy.Text) (any, error) {
		viewPreludeEqual(t, instance, c.Input.Instance, "default ad instance")
		ad = &struct{ Name string }{"ad"}
		return ad, nil
	}, AdModel: func(bll any, sql legacy.Text) (*WAPAdShowModel, error) {
		adCalls++
		if bll != ad {
			t.Fatal("default ad BLL identity")
		}
		viewPreludeEqual(t, sql, concatWAPGateText(legacy.TextFromString(" and systype='bbs' and siteid="), c.Input.SiteID), "default first ad SQL")
		return nil, stop
	}}
	if err := LoadWAPBookViewTitleAuthor(s, p); !errors.Is(err, stop) || authorCalls != 1 || adCalls != 1 {
		t.Fatalf("default model leaf boundary: %v", err)
	}
	viewPreludeEqual(t, viewTitleSnapshot(t, s, c.State, book, author, wml), c.State, "default full constructor/city/book/WML setters")
}
