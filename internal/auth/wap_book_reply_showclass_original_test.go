package auth

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

const replyShowClassRawSHA = "99139C8398F3DD8DFCAB188EDA1E04023E4E34E0E5EB66375B8C8FCF57AE8849"

type replyShowClassInput struct {
	Name                       string
	OT, SiteID, ID, Face, Type *string
	Page, Open                 []*string
	IsModel                    int64
	SiteMax                    int64 `json:"site_max"`
	Total                      int64
	IsModelAfter               int64 `json:"ismodel_after_first"`
	Current                    int32
	Ordinary                   int `json:"ordinary_count"`
	Top                        int `json:"top_count"`
	Initial                    int `json:"initial_count"`
	InitialTop                 int `json:"initial_top_count"`
	Cached                     int `json:"cached_count"`
	Seed                       int32
	Bound                      int `json:"bound_insert"`
	Alias                      bool
	CacheNull                  bool    `json:"cache_null"`
	CacheHit                   bool    `json:"cache_hit"`
	SecondCache                bool    `json:"second_cache"`
	SecondNull                 bool    `json:"second_cache_null"`
	Duplicate                  bool    `json:"duplicate_after_top"`
	ClassNull                  bool    `json:"class_null"`
	SiteNull                   bool    `json:"site_null"`
	BookNull                   bool    `json:"book_null"`
	MutateSize                 bool    `json:"mutate_ismodel"`
	MutateFace                 bool    `json:"mutate_face"`
	MutateType                 bool    `json:"mutate_type"`
	NullItem                   bool    `json:"null_item"`
	FaceAfter                  *string `json:"face_after_names"`
	TypeAfter                  *string `json:"type_after_check"`
	Fail                       string
	FailN                      int `json:"fail_n"`
	Expected                   string
	Escape                     bool `json:"expect_escape"`
}

type replyShowClassEvent struct {
	Stage      string
	Occurrence int
	Details    map[string]json.RawMessage
	State      json.RawMessage
}
type replyShowClassCase struct {
	Name            string
	Input           replyShowClassInput
	Before, State   json.RawMessage
	Events          []replyShowClassEvent
	Caught, Escaped *struct {
		Type    string
		Message legacy.Text
	}
	Queries      int
	Inserts      int `json:"insert_attempts"`
	RequestReads int `json:"request_reads"`
	OpenReads    int `json:"cache_policy_reads"`
	CacheReads   int `json:"cache_dictionary_reads"`
}

func readReplyShowClassOriginal(t *testing.T) []replyShowClassCase {
	t.Helper()
	raw := replyCacheFrozenRaw(t, "testdata/csharp_wap_book_reply_showclass_v1.json.gz", replyShowClassRawSHA)
	var r struct {
		Version int
		Website string `json:"website_sha256"`
		Class   string `json:"class_sha256"`
		Cases   []replyShowClassCase
		Audit   struct {
			Count        int      `json:"original_instruction_count"`
			Retained     int      `json:"retained_original_nodes"`
			Instrumented int      `json:"instrumented_instruction_count"`
			IL           []string `json:"original_il"`
			SHA          string   `json:"original_il_sha256_utf8"`
			Handlers     []struct {
				Kind         string
				TryStart     int `json:"try_start"`
				TryEnd       int `json:"try_end"`
				HandlerStart int `json:"handler_start"`
				HandlerEnd   int `json:"handler_end"`
			} `json:"original_handlers"`
		}
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	if r.Version != 1 || len(r.Cases) != 189 || r.Website != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" || r.Class != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" {
		t.Fatal("original showclass source identity differs")
	}
	a := r.Audit
	if a.Count != 795 || a.Retained != 795 || a.Instrumented <= 795 || len(a.IL) != 795 || a.SHA != "935E996ADEF770912F8AB4D8D1846D8ACCF4779195B4C24F28388A62538FDDDB" || fmt.Sprintf("%X", sha256.Sum256([]byte(strings.Join(a.IL, "\n")))) != a.SHA || len(a.Handlers) != 2 {
		t.Fatal("original entire showclass IL accounting differs")
	}
	if a.Handlers[0].Kind != "Catch" || a.Handlers[0].TryStart != 0x680 || a.Handlers[0].TryEnd != 0x6ae || a.Handlers[0].HandlerStart != 0x6ae || a.Handlers[0].HandlerEnd != 0x6b6 || a.Handlers[1].TryStart != 0x47 || a.Handlers[1].TryEnd != 0xa77 || a.Handlers[1].HandlerStart != 0xa77 || a.Handlers[1].HandlerEnd != 0xa8d {
		t.Fatal("original showclass EH differs")
	}
	return r.Cases
}

func TestWAPBookReplyShowClassOriginal(t *testing.T) {
	for _, c := range readReplyShowClassOriginal(t) {
		t.Run(c.Name, func(t *testing.T) { replayReplyShowClassOriginal(t, c) })
	}
}

func replayReplyShowClassOriginal(t *testing.T, c replyShowClassCase) {
	t.Helper()
	in := c.Input
	text := func(p *string) legacy.Text {
		if p == nil {
			return nil
		}
		return legacy.TextFromString(*p)
	}
	s := &WAPBookReplyState{WAPLoadBodyState: newWAPBaseState()}
	setInitial := func(name string) legacy.Text { return legacy.TextFromString("initial:" + name) }
	s.InstanceName = legacy.TextFromString("instance-A")
	s.Action, s.LinkURL, s.Condition, s.ERROR, s.INFO = setInitial("action"), setInitial("linkURL"), setInitial("condition"), legacy.TextFromString(""), setInitial("INFO")
	s.ID, s.LPage, s.OT = text(in.ID), legacy.TextFromString("7"), text(in.OT)
	s.ReplyShowInfo = setInitial("reShowInfo")
	s.GetMoney, s.GetExpr, s.Reply = setInitial("getmoney"), setInitial("getexpr"), setInitial("reply")
	s.CheckBBSReCount, s.CheckIPTime, s.NeedPasswordFlag, s.ContentMax, s.SendMsg = setInitial("KL_CheckBBSreCount"), setInitial("KL_CheckIPTime"), setInitial("needpwFlag"), setInitial("contentmax"), setInitial("sendmsg")
	s.CurrentPage, s.PageSize, s.Index, s.Total = in.Current, 20, 7, 99
	s.SiteID, s.ClassID, s.UserID, s.SID, s.HTTPStart, s.Ver, s.Lang = text(in.SiteID), legacy.TextFromString("42"), legacy.TextFromString("23"), legacy.TextFromString("fixture-sid"), legacy.TextFromString("/fixture/"), legacy.TextFromString("1"), legacy.TextFromString("zh-CN")
	s.Class, s.Site, s.Book = NewWAPClassModel(), NewWAPUserModel(), &WAPBBSModel{BookRe: in.Total}
	s.Class.IsModel, s.Class.BBSFace, s.Class.BBSType = in.IsModel, text(in.Face), text(in.Type)
	s.Site.(*WAPUserModel).MaxPerPageDefault = in.SiteMax
	if in.ClassNull {
		s.Class = nil
	}
	if in.SiteNull {
		s.Site = (*WAPUserModel)(nil)
	}
	if in.BookNull {
		s.Book = nil
	}
	tokens := map[any]string{}
	register := func(v any, name string) {
		if !wapNullModelReference(v) {
			tokens[v] = name
		}
	}
	register(s.Class, "column")
	register(s.Site, "site")
	register(s.Book, "book")
	bll := &struct{ Name string }{"reply-bll"}
	register(bll, "reply-bll")
	list := func(count int, name string) *WAPBBSReplyList {
		if count < 0 {
			return nil
		}
		out := &WAPBBSReplyList{Rows: make([]*WAPBBSReplyModel, count)}
		register(out, name)
		for i := range out.Rows {
			if !in.NullItem || i != 0 {
				out.Rows[i] = &WAPBBSReplyModel{}
				register(out.Rows[i], fmt.Sprintf("%s-%d", name, i))
			}
		}
		return out
	}
	initial, initialTop, top, cached := list(in.Initial, "initial"), list(in.InitialTop, "initial-top"), list(in.Top, "top"), list(in.Cached, "cached")
	ordinary := top
	if !in.Alias {
		ordinary = list(in.Ordinary, "ordinary")
	}
	s.ReplyList, s.ReplyListTop = initial, initialTop
	type dictionary struct{ Rows map[string]*WAPBBSReplyList }
	var cache, second *dictionary
	if !in.CacheNull {
		cache = &dictionary{map[string]*WAPBBSReplyList{}}
		register(cache, "cache")
	}
	if !in.SecondNull {
		second = &dictionary{map[string]*WAPBBSReplyList{}}
		register(second, "second-cache")
	}
	key := concatWAPGateText(legacy.TextFromString("bbsRe"), text(in.SiteID), text(in.ID)).String()
	if cache != nil && in.CacheHit {
		cache.Rows[key] = cached
	}
	null := func(v any) bool {
		if v == nil {
			return true
		}
		r := reflect.ValueOf(v)
		return (r.Kind() == reflect.Pointer || r.Kind() == reflect.Slice || r.Kind() == reflect.Map || r.Kind() == reflect.Interface) && r.IsNil()
	}
	token := func(v any) any {
		if null(v) {
			return nil
		}
		if n, ok := tokens[v]; ok {
			return n
		}
		return "<ephemeral>"
	}
	var value func(any) any
	value = func(v any) any {
		if null(v) {
			return map[string]any{"kind": "null"}
		}
		switch x := v.(type) {
		case legacy.Text:
			return map[string]any{"kind": "text", "units": x}
		case int32:
			return map[string]any{"kind": "number", "number": fmt.Sprint(x), "type": "System.Int32"}
		case int64:
			return map[string]any{"kind": "number", "number": fmt.Sprint(x), "type": "System.Int64"}
		case bool:
			return map[string]any{"kind": "bool", "boolean": x}
		case []legacy.Text:
			items := make([]any, len(x))
			for i := range x {
				items[i] = value(x[i])
			}
			return map[string]any{"kind": "list", "identity": "<ephemeral>", "items": items}
		case *WAPBBSReplyList:
			items := make([]any, len(x.Rows))
			for i := range x.Rows {
				items[i] = value(x.Rows[i])
			}
			return map[string]any{"kind": "list", "identity": token(x), "items": items}
		}
		typ := ""
		switch v.(type) {
		case *WAPClassModel:
			typ = "KeLin.ClassManager.Model.class_Model"
		case *WAPUserModel:
			typ = "KeLin.ClassManager.Model.user_Model"
		case *WAPBBSModel:
			typ = "KeLin.ClassManager.Model.wap_bbs_Model"
		case *WAPBBSReplyModel:
			typ = "KeLin.ClassManager.Model.wap_bbsre_Model"
		case *dictionary:
			typ = "System.Collections.Generic.Dictionary`2[[System.String, mscorlib, Version=192.0.2.6, Culture=neutral, PublicKeyToken=b77a5c561934e089],[System.Collections.Generic.List`1[[KeLin.ClassManager.Model.wap_bbsre_Model, KenLin_ClassManager, Version=192.0.2.7, Culture=neutral, PublicKeyToken=null]], mscorlib, Version=192.0.2.6, Culture=neutral, PublicKeyToken=b77a5c561934e089]]"
		case *legacy.FrameworkRandom:
			typ = "System.Random"
		default:
			typ = "KeLin.ClassManager.BLL.wap_bbsre_BLL"
		}
		return map[string]any{"kind": "reference", "identity": token(v), "type": typ}
	}
	same := func(a, b any) bool { return null(a) && null(b) || !null(a) && !null(b) && a == b }
	cacheState := func(d *dictionary) any {
		var entries any
		if d != nil {
			keys := make([]string, 0, len(d.Rows))
			for k := range d.Rows {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			rows := make([]any, 0, len(keys))
			for _, k := range keys {
				rows = append(rows, map[string]any{"key": legacy.TextFromString(k), "value": value(d.Rows[k]), "same_list": same(d.Rows[k], s.ReplyList)})
			}
			entries = rows
		}
		return map[string]any{"identity": token(d), "entries": entries}
	}
	var schema struct {
		Fields []struct{ Name, Type string }
		Inputs []struct{ Name string }
	}
	if err := json.Unmarshal(c.Before, &schema); err != nil {
		t.Fatal(err)
	}
	snapshot := func() any {
		fields := replyPageState(s).(map[string]any)
		// replyPageState formats scalars for its own older schema; use live values here.
		fields["kk"], fields["pageSize"], fields["CurrentPage"], fields["index"], fields["total"], fields["getTodayMoney"], fields["allMoney"] = s.K, s.PageSize, s.CurrentPage, s.Index, s.Total, s.GetTodayMoney, s.AllMoney
		fields["bookVo"], fields["listVo"], fields["listVoTop"], fields["facelist"], fields["facelistImg"], fields["bbsbll"], fields["strhtml"] = s.Book, s.ReplyList, s.ReplyListTop, s.Faces, s.FaceImages, s.BBSBLL, s.HTML
		fs := make([]any, 0, 32)
		for _, f := range schema.Fields {
			fs = append(fs, map[string]any{"name": f.Name, "type": f.Type, "value": value(fields[f.Name])})
		}
		ins := map[string]any{"siteid": s.SiteID, "classid": s.ClassID, "userid": s.UserID, "sid": s.SID, "http_start": s.HTTPStart, "ver": s.Ver, "lang": s.Lang}
		inputs := make([]any, 0, 7)
		for _, f := range schema.Inputs {
			inputs = append(inputs, map[string]any{"name": f.Name, "value": value(ins[f.Name])})
		}
		model := func(m any, names []string, values []any) any {
			var props any
			if !null(m) {
				out := make([]any, 0, len(names))
				for i, n := range names {
					out = append(out, map[string]any{"name": n, "value": value(values[i])})
				}
				props = out
			}
			return map[string]any{"identity": token(m), "properties": props}
		}
		var cp, sp, bp []any
		if s.Class != nil {
			cp = []any{s.Class.IsModel, s.Class.BBSFace, s.Class.BBSType}
		}
		if !null(s.Site) {
			sp = []any{s.Site.(*WAPUserModel).MaxPerPageDefault}
		}
		if s.Book != nil {
			bp = []any{s.Book.BookRe}
		}
		return map[string]any{"fields": fs, "inputs": inputs, "column": model(s.Class, []string{"ismodel", "bbsFace", "bbsType"}, cp), "site": model(s.Site, []string{"MaxPerPage_Default"}, sp), "book": model(s.Book, []string{"book_re"}, bp), "list_initial": same(initial, s.ReplyList), "list_query": same(ordinary, s.ReplyList), "list_cached": same(cached, s.ReplyList), "top_query": same(top, s.ReplyListTop), "list_top": same(s.ReplyList, s.ReplyListTop), "cache": cacheState(cache), "second_cache": cacheState(second)}
	}
	normalize := func(v any) any { return v }
	var walk func(any) any
	walk = func(v any) any {
		switch x := v.(type) {
		case map[string]any:
			for k, w := range x {
				x[k] = walk(w)
			}
		case []any:
			for i := range x {
				x[i] = walk(x[i])
			}
		case string:
			if strings.HasPrefix(x, "dynamic-") {
				return "<ephemeral>"
			}
		}
		return v
	}
	normalize = walk
	equal := func(got any, want json.RawMessage, label string) {
		var a, b any
		raw, _ := json.Marshal(got)
		if err := json.Unmarshal(raw, &a); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(want, &b); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(normalize(a), normalize(b)) {
			t.Fatalf("%s differs: %s", label, replyShowClassFirstDifference(a, b, "$"))
		}
	}
	equal(snapshot(), c.Before, "initial full frame")
	at, requests, opens, caches, queries, inserts := 0, 0, 0, 0, 0, 0
	counts := map[string]int{}
	var outer error
	p := WAPBookReplyShowClassSteps{}
	p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
		if name.String() != "page" {
			t.Fatal("request name")
		}
		i := requests
		requests++
		if i >= len(in.Page) {
			i = len(in.Page) - 1
		}
		return text(in.Page[i]), nil
	}
	p.NewReply = func(instance legacy.Text) (any, error) {
		if instance.String() != "instance-A" {
			t.Fatal("constructor instance")
		}
		return bll, nil
	}
	p.GetListVo = func(receiver any, size, page int64, where, projection, order legacy.Text, total int64, direction int32) (*WAPBBSReplyList, error) {
		if receiver != bll {
			t.Fatal("saved local BLL lost")
		}
		isTop := strings.Contains(where.String(), "book_top=1")
		if isTop {
			if in.Duplicate && cache != nil {
				cache.Rows[key] = initial
			}
			return top, nil
		}
		return ordinary, nil
	}
	p.GetPageLink = func(ver, lang legacy.Text, total, size, page int64, url legacy.Text) (legacy.Text, error) {
		return legacy.TextFromString("controlled-page-link"), nil
	}
	p.OpenCache = func() (legacy.Text, error) {
		i := opens
		opens++
		if i >= len(in.Open) {
			i = len(in.Open) - 1
		}
		return text(in.Open[i]), nil
	}
	p.CacheDictionary = func() (any, error) {
		i := caches
		caches++
		if i > 0 && in.SecondCache {
			return second, nil
		}
		return cache, nil
	}
	p.CacheGet = func(v any, k legacy.Text) (WAPBookViewReplyCacheLookup, error) {
		d := v.(*dictionary)
		row, ok := d.Rows[k.String()]
		return WAPBookViewReplyCacheLookup{Found: ok, List: row}, nil
	}
	p.CacheAdd = func(v any, k legacy.Text, row any) error {
		d := v.(*dictionary)
		if _, ok := d.Rows[k.String()]; ok {
			return ErrWAPContentCacheDuplicate
		}
		d.Rows[k.String()] = row.(*WAPBBSReplyList)
		return nil
	}
	p.NewRandom = func() (WAPChromeRandom, error) { return legacy.NewFrameworkRandom(in.Seed), nil }
	p.MergeContinue = func(int32, *WAPBBSReplyList, *WAPBBSReplyList) error { return nil }
	p.ExceptionString = func(err error) (legacy.Text, error) {
		for _, e := range c.Events {
			if e.Stage == "error-formatter" {
				var raw legacy.Text
				if err := json.Unmarshal(e.Details["native_to_string"], &raw); err != nil {
					t.Fatal(err)
				}
				return raw, nil
			}
		}
		t.Fatal("no original exception-string boundary")
		return nil, nil
	}
	p.ErrorToString = func(raw legacy.Text) (legacy.Text, error) {
		return legacy.TextFromString("controlled-error:" + viewChargeGateErrorType(outer)), nil
	}
	var probe func(string, any) error
	probe = func(stage string, details any) error {
		if at >= len(c.Events) {
			t.Fatalf("unexpected stage %s", stage)
		}
		want := c.Events[at]
		at++
		if stage != want.Stage {
			t.Fatalf("event %d stage got %s want %s", at-1, stage, want.Stage)
		}
		equal(snapshot(), want.State, fmt.Sprintf("event %d %s full shared frame", at-1, stage))
		if details != nil {
			equal(details, mustReplyShowClassJSON(t, want.Details), "native event arguments/result "+stage)
		}
		counts[stage]++
		if counts[stage] != want.Occurrence {
			t.Fatal("stage occurrence differs")
		}
		if stage == in.Fail && counts[stage] == in.FailN {
			return &viewChargeGateProbeError{Stage: stage}
		}
		if stage == "merge-insert" && in.Bound != 0 && inserts == in.Bound {
			return &viewChargeGateProbeError{Stage: "bounded-original-alias-growth"}
		}
		return nil
	}
	p.Observe = func(e *WAPBookReplyEvent) error {
		// Native-error provenance markers do not replace the frozen original probes.
		if e.Stage == "model-getter" || e.Stage == "model-getter-completed" || e.Stage == "parse" || e.Stage == "parse-completed" {
			return nil
		}
		var d any
		switch {
		case strings.HasPrefix(e.Stage, "store-"):
			d = map[string]any{"original_offset": e.Offset, "name": e.Name, "value": value(e.Value)}
		case strings.HasPrefix(e.Stage, "model-get-"):
			d = map[string]any{"original_offset": e.Offset, "value": value(e.Value)}
		case strings.HasPrefix(e.Stage, "model-set-"):
			d = map[string]any{"original_offset": e.Offset}
		case e.Stage == "ordinary-query" || e.Stage == "top-query":
			queries++
			a := e.Args
			d = map[string]any{"original_offset": e.Offset, "receiver": value(a[0]), "size": fmt.Sprint(a[1]), "index": fmt.Sprint(a[2]), "where": a[3], "projection": a[4], "order": a[5], "total": fmt.Sprint(a[6]), "direction": a[7]}
		case e.Stage == "page-link":
			a := e.Args
			d = map[string]any{"ver": a[0], "lang": a[1], "total": fmt.Sprint(a[2]), "size": fmt.Sprint(a[3]), "page": fmt.Sprint(a[4]), "url": a[5]}
		case e.Stage == "merge-insert":
			inserts++
			a := e.Args
			d = map[string]any{"receiver": value(a[0]), "index": a[1], "item": value(a[2]), "insert": inserts}
		case e.Stage == "random-next":
			a := e.Args
			d = map[string]any{"min": a[1], "max": a[2], "original_offset": e.Offset, "receiver": value(a[0])}
		case e.Stage == "random-next-completed":
			d = map[string]any{"result": e.Value}
		case e.Stage == "ordinary-query-completed" || e.Stage == "top-query-completed":
			d = map[string]any{"result": value(e.Value)}
		case e.Stage == "reply-new-completed" || e.Stage == "request-completed" || e.Stage == "page-link-completed" || e.Stage == "cache-enabled-completed" || e.Stage == "error-formatter-completed" || e.Stage == "random-new-completed":
			d = map[string]any{"value": value(e.Value)}
		case e.Stage == "merge-insert-completed" || e.Stage == "cache-add-completed":
			d = map[string]any{"value": value(s.ReplyList)}
		case e.Stage == "cache-get-completed":
			lookup := e.Value.(WAPBookViewReplyCacheLookup)
			d = map[string]any{"found": lookup.Found, "result": value(lookup.List), "managed_out_same": same(lookup.List, s.ReplyList)}
		case e.Stage == "outer-catch" || e.Stage == "inner-cache-catch":
			err := e.Args[0].(error)
			kind := viewChargeGateErrorType(err)
			if errors.Is(err, ErrWAPContentCacheDuplicate) {
				kind = "System.ArgumentException"
			}
			if e.Stage == "outer-catch" {
				outer = err
			}
			var native struct{ Type string }
			raw := mustReplyShowClassJSON(t, c.Events[at].Details)
			if err := json.Unmarshal(raw, &native); err != nil {
				t.Fatal(err)
			}
			if kind != native.Type {
				t.Fatalf("native catch kind got %s want %s: %v", kind, native.Type, err)
			}
		}
		if err := probe(e.Stage, d); err != nil {
			return err
		}
		if e.Stage == "model-get-0140" && in.MutateSize {
			s.Class.IsModel = in.IsModelAfter
			return probe("model-mutation", map[string]any{"name": "ismodel", "value": value(in.IsModelAfter)})
		}
		if e.Stage == "model-get-073e" && in.MutateFace {
			s.Class.BBSFace = text(in.FaceAfter)
			return probe("model-mutation", map[string]any{"name": "bbsFace", "value": value(s.Class.BBSFace)})
		}
		if e.Stage == "model-get-07b7" && in.MutateType {
			s.Class.BBSType = text(in.TypeAfter)
			return probe("model-mutation", map[string]any{"name": "bbsType", "value": value(s.Class.BBSType)})
		}
		return nil
	}
	err := LoadWAPBookReplyShowClass(s, p)
	if c.Escaped == nil && err != nil {
		t.Fatal("unexpected escape", err)
	}
	if c.Escaped != nil && viewChargeGateErrorType(err) != c.Escaped.Type {
		t.Fatalf("escape got %v want %s", err, c.Escaped.Type)
	}
	if at != len(c.Events) || queries != c.Queries || inserts != c.Inserts || requests != c.RequestReads || opens != c.OpenReads || caches != c.CacheReads {
		t.Fatalf("stage/count accounting got %d/%d/%d/%d/%d/%d want %d/%d/%d/%d/%d/%d", at, queries, inserts, requests, opens, caches, len(c.Events), c.Queries, c.Inserts, c.RequestReads, c.OpenReads, c.CacheReads)
	}
	equal(snapshot(), c.State, "final complete frame/model/list/cache")
}

func mustReplyShowClassJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func replyShowClassFirstDifference(a, b any, path string) string {
	if reflect.DeepEqual(a, b) {
		return ""
	}
	if x, ok := a.(map[string]any); ok {
		if y, ok := b.(map[string]any); ok {
			keys := make([]string, 0, len(x)+len(y))
			for k := range x {
				keys = append(keys, k)
			}
			for k := range y {
				if _, ok := x[k]; !ok {
					keys = append(keys, k)
				}
			}
			sort.Strings(keys)
			for _, k := range keys {
				if d := replyShowClassFirstDifference(x[k], y[k], path+"."+k); d != "" {
					return d
				}
			}
		}
	}
	if x, ok := a.([]any); ok {
		if y, ok := b.([]any); ok {
			if len(x) != len(y) {
				return fmt.Sprintf("%s length got %d want %d", path, len(x), len(y))
			}
			for i := range x {
				if d := replyShowClassFirstDifference(x[i], y[i], fmt.Sprintf("%s[%d]", path, i)); d != "" {
					return d
				}
			}
		}
	}
	return fmt.Sprintf("%s got %v want %v", path, a, b)
}
