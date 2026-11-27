package auth

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

const facesOriginalRawSHA = "61E3923BCFCE915B838100D6D8672BB2985A6A72FF2480627F54F11522F1B2DA"

type facesOriginalInput struct {
	Name, Face, Type, Failure, Mutation legacy.Text
	MutationStage                       legacy.Text   `json:"mutation_stage"`
	ExpectedInner                       legacy.Text   `json:"expected_inner"`
	FaceReads                           []legacy.Text `json:"face_reads"`
	TypeReads                           []legacy.Text `json:"type_reads"`
	Seed                                int32
	FailureN                            int  `json:"failure_n"`
	MutationN                           int  `json:"mutation_n"`
	ClassNull                           bool `json:"class_null"`
	RandomNull                          bool `json:"random_null"`
}

type facesOriginalState struct {
	viewChargeOriginalState
	BookSame       bool            `json:"book_same"`
	ClassInitial   bool            `json:"class_initial"`
	ClassAlternate bool            `json:"class_alternate"`
	InitialClass   json.RawMessage `json:"initial_class"`
	AlternateClass json.RawMessage `json:"alternate_class"`
	FacesInitial   bool            `json:"faces_initial"`
	ImagesInitial  bool            `json:"images_initial"`
}

type facesOriginalEvent struct {
	Stage   string
	Details json.RawMessage
	State   facesOriginalState
}

type facesOriginalCase struct {
	Name  string
	Input facesOriginalInput
	Error struct {
		Exception string
		Cause     string `json:"cause_exception"`
		Message   legacy.Text
	}
	Terminals     int  `json:"terminal_boundaries"`
	Catches       int  `json:"original_outer_catch_entries"`
	InnerCatches  int  `json:"inner_catch_entries"`
	Forbidden     int  `json:"forbidden_suffix_entries"`
	Completed     bool `json:"full_page_completed"`
	FaceReads     int  `json:"face_reads"`
	TypeReads     int  `json:"type_reads"`
	RandomCreates int  `json:"random_creates"`
	RandomCalls   int  `json:"random_calls"`
	Events        []facesOriginalEvent
	State         facesOriginalState
}

func readFacesOriginal(t *testing.T) []facesOriginalCase {
	t.Helper()
	raw := replyCacheFrozenRaw(t, "testdata/csharp_wap_bbs_view_faces_v1.json.gz", facesOriginalRawSHA)
	var receipt struct {
		Version         int
		WebsiteSHA      string `json:"website_sha256"`
		ClassSHA        string `json:"class_sha256"`
		Scope, Boundary string
		Cases           []facesOriginalCase
		Audit           struct {
			Shapes []struct {
				Instructions int
				IL           []string
				SHA          string `json:"il_sha256_utf8"`
				Handlers     []struct {
					Kind       string
					Start      int `json:"try_start"`
					End        int `json:"try_end"`
					Handler    int `json:"handler_start"`
					HandlerEnd int `json:"handler_end"`
				}
			}
			Allowed []int                      `json:"allowed_original_offsets"`
			States  []int                      `json:"retained_dispatch_states"`
			Targets []replyCacheOriginalTarget `json:"retained_dispatch_targets"`
			Hooks   []struct {
				Offset         int
				Original, Hook string
			}
			Stores []struct {
				Offset int `json:"original_offset"`
				Field  string
			} `json:"field_store_edges"`
			Guards        int `json:"guarded_suffix_instructions"`
			Entry         int
			PreparedEntry int `json:"prepared_entry"`
			Dispatcher    int
			InnerStart    int `json:"inner_try_start"`
			InnerCatch    int `json:"inner_catch"`
			InnerCatchEnd int `json:"inner_catch_end"`
			NextEntry     int `json:"next_entry"`
			Terminal      int
			OuterCatch    int `json:"outer_catch"`
		}
	}
	if err := json.Unmarshal(raw, &receipt); err != nil {
		t.Fatal(err)
	}
	if receipt.Version != 1 || receipt.WebsiteSHA != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" || receipt.ClassSHA != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || len(receipt.Cases) != 57 {
		t.Fatal("original face receipt/DLL/case identity differs")
	}
	a := receipt.Audit
	if len(a.Shapes) != 2 || !reflect.DeepEqual(a.States, []int{0, 1, 2, 3, 4, 5, 6}) || len(a.Targets) != 7 || len(a.Hooks) != 24 || len(a.Stores) != 3 || len(a.Allowed) != 167 || a.Guards != 6270 || a.Entry != 0x2b29 || a.PreparedEntry != 0x2afb || a.Dispatcher != 0x2b01 || a.InnerStart != 0x2afb || a.InnerCatch != 0x2cc5 || a.InnerCatchEnd != 0x2cce || a.NextEntry != 0x10da || a.Terminal != 0x10e1 || a.OuterCatch != 0x55c3 {
		t.Fatal("original face dispatcher/try/terminal accounting differs")
	}
	for i, shape := range a.Shapes {
		counts := []int{6715, 93}
		hashes := []string{"B8ED8D579F21CEAC31FD5620BDFBC606C9811F51F4CA19D7BCBB046512E2FE8F", "FFA07CCC066CED7E2ADCBED121D11BC0579DE774FF5E821833E70038BAD1EA65"}
		hash := sha256.Sum256([]byte(strings.Join(shape.IL, "\n")))
		if shape.Instructions != counts[i] || len(shape.IL) != counts[i] || shape.SHA != hashes[i] || fmt.Sprintf("%X", hash) != hashes[i] {
			t.Fatal("original face full IL identity differs")
		}
	}
	if len(a.Shapes[0].Handlers) != 4 || a.Shapes[0].Handlers[1].Kind != "Catch" || a.Shapes[0].Handlers[1].Start != 0x2afb || a.Shapes[0].Handlers[1].End != 0x2cc5 || a.Shapes[0].Handlers[1].Handler != 0x2cc5 || a.Shapes[0].Handlers[1].HandlerEnd != 0x2cce {
		t.Fatal("original face exception region differs")
	}
	allowed := map[int]bool{}
	for _, offset := range a.Allowed {
		if allowed[offset] {
			t.Fatal("duplicate original face retained coordinate")
		}
		allowed[offset] = true
	}
	var targets []int
	for _, line := range a.Shapes[0].IL {
		const prefix = "IL_2b01: switch "
		if !strings.HasPrefix(line, prefix) {
			continue
		}
		if targets != nil {
			t.Fatal("duplicate original nested face dispatcher")
		}
		for _, label := range strings.Split(strings.TrimPrefix(line, prefix), ",") {
			if !strings.HasPrefix(label, "IL_") {
				t.Fatal("invalid original face label")
			}
			v, err := strconv.ParseInt(strings.TrimPrefix(label, "IL_"), 16, 32)
			if err != nil {
				t.Fatal(err)
			}
			targets = append(targets, int(v))
		}
	}
	if len(targets) != 7 {
		t.Fatal("original nested face dispatcher missing")
	}
	for i, target := range a.Targets {
		if target.State != i || target.Target != targets[i] || !allowed[target.Target] {
			t.Fatal("face target escaped original coordinates")
		}
	}
	stores := map[int]string{0x2bb5: "System.String[] KeLin.WebSite.bbs.Book_View::facelist", 0x2bf2: "System.String[] KeLin.WebSite.bbs.Book_View::facelistImg", 0x2cac: "System.String KeLin.WebSite.bbs.Book_View::reShowInfo"}
	for _, store := range a.Stores {
		if store.Field != stores[store.Offset] || !allowed[store.Offset] {
			t.Fatal("original face array/text store differs")
		}
		delete(stores, store.Offset)
	}
	if len(stores) != 0 || !strings.Contains(receipt.Scope, "original inner System.Exception catch") || !strings.Contains(receipt.Boundary, "No isVote getter") || !strings.Contains(receipt.Boundary, "independently seeded") {
		t.Fatal("original face scope/store boundary incomplete")
	}
	return receipt.Cases
}

func TestWAPBookViewFacesOriginalFrozenEvidence(t *testing.T) {
	causes, inner := map[string]int{}, map[string]int{}
	for _, c := range readFacesOriginal(t) {
		if c.Name != c.Input.Name.String() || c.Completed || c.Forbidden != 0 || c.Catches != 1 || len(c.Events) < 2 || c.Error.Exception != "LegacyWapBBSViewFacesOracle+CatchBoundary" {
			t.Fatal("original face boundary escaped", c.Name)
		}
		last := c.Events[len(c.Events)-1]
		var caught struct {
			Exception string
			Message   legacy.Text
			Offset    int `json:"original_offset"`
		}
		if err := json.Unmarshal(last.Details, &caught); err != nil {
			t.Fatal(err)
		}
		if last.Stage != "original-outer-catch-entry" || caught.Offset != 0x55c3 || caught.Exception != c.Error.Cause || !reflect.DeepEqual(caught.Message, c.Error.Message) || !reflect.DeepEqual(last.State, c.State) {
			t.Fatal("original face outer catch/final state differs", c.Name)
		}
		for _, event := range c.Events {
			if len(event.State.Fields) != 31 || len(event.State.Inputs) != 7 || !event.State.MainSame || !event.State.BookSame {
				t.Fatal("face original full frame missing", c.Name, event.Stage)
			}
			if event.Stage == "face-inner-catch" {
				var d struct{ Exception string }
				if err := json.Unmarshal(event.Details, &d); err != nil {
					t.Fatal(err)
				}
				inner[d.Exception]++
			}
		}
		causes[c.Error.Cause]++
	}
	if !reflect.DeepEqual(causes, map[string]int{"LegacyWapBBSViewFacesOracle+Terminal": 55, "System.InvalidOperationException": 2}) || !reflect.DeepEqual(inner, map[string]int{"System.InvalidOperationException": 20, "System.NullReferenceException": 8, "System.IndexOutOfRangeException": 2}) {
		t.Fatal("original face exact catch/outcome partition differs", causes, inner)
	}
}

func facesOriginalValue(t *testing.T, value any) any {
	t.Helper()
	if arrays, ok := value.([]legacy.Text); ok {
		if arrays == nil {
			return map[string]any{"kind": "null"}
		}
		items := make([]any, len(arrays))
		for i, item := range arrays {
			items[i] = viewChargeGateValue(t, item)
		}
		return map[string]any{"kind": "list", "items": items}
	}
	return viewChargeGateValue(t, value)
}

func TestWAPBookViewFacesOriginalGate(t *testing.T) {
	for _, c := range readFacesOriginal(t) {
		t.Run(c.Name, func(t *testing.T) { replayFacesOriginal(t, c) })
	}
}

func replayFacesOriginal(t *testing.T, c facesOriginalCase) {
	t.Helper()
	in := c.Input
	s, err := NewWAPBookViewState(func(name legacy.Text) (legacy.Text, error) {
		if textEqual(name, "InstanceName") {
			return legacy.TextFromString("instance-A"), nil
		}
		return legacy.TextFromString("1"), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	s.User, s.Site, s.Class = NewWAPUserModel(), NewWAPUserModel(), NewWAPClassModel()
	s.Class.BBSFace, s.Class.BBSType = in.Face, in.Type
	if in.ClassNull {
		s.Class = nil
	}
	initialClass := s.Class
	alternate := NewWAPClassModel()
	alternate.BBSFace, alternate.BBSType = legacy.TextFromString("alt_alt.png"), legacy.TextFromString("alt_altReply")
	initialFaces := []legacy.Text{legacy.TextFromString("old-name"), legacy.TextFromString("old-extra")}
	initialImages := []legacy.Text{legacy.TextFromString("old.gif")}
	s.Faces, s.FaceImages, s.ReplyShowInfo = initialFaces, initialImages, legacy.TextFromString("old-reply")
	s.SiteID, s.ID, s.ClassID, s.UserID = legacy.TextFromString("1000"), legacy.TextFromString("101"), legacy.TextFromString("42"), legacy.TextFromString("23")
	s.IP, s.UA, s.SID, s.HTTPStart = legacy.TextFromString("127.0.0.8"), legacy.TextFromString("fixture-UA"), legacy.TextFromString("fixture-sid"), legacy.TextFromString("/fixture/")
	main, bbs, user, ad := &struct{ Tag string }{"main"}, &struct{ Tag string }{"bbs"}, &struct{ Tag string }{"user"}, &struct{ Tag string }{"ad"}
	s.BLL = main
	book := s.Book
	snapshot := func() facesOriginalState {
		copyState := *s
		copyState.Faces, copyState.FaceImages = nil, nil
		state := viewChargeGateSnapshot(t, &copyState, c.State.viewChargeOriginalState, main)
		for i := range state.Fields {
			if state.Fields[i].Name == "facelist" {
				state.Fields[i].Value = viewPreludeJSON(t, facesOriginalValue(t, s.Faces))
			}
			if state.Fields[i].Name == "facelistImg" {
				state.Fields[i].Value = viewPreludeJSON(t, facesOriginalValue(t, s.FaceImages))
			}
		}
		sameArray := func(a, b []legacy.Text) bool { return len(a) > 0 && len(b) > 0 && &a[0] == &b[0] }
		return facesOriginalState{viewChargeOriginalState: state, BookSame: s.Book == book, ClassInitial: s.Class == initialClass, ClassAlternate: s.Class == alternate, InitialClass: viewPreludeJSON(t, viewChargeGateValue(t, initialClass)), AlternateClass: viewPreludeJSON(t, viewChargeGateValue(t, alternate)), FacesInitial: sameArray(s.Faces, initialFaces), ImagesInitial: sameArray(s.FaceImages, initialImages)}
	}
	events := []facesOriginalEvent{}
	failures, mutations, terminals, innerCatches, faceReads, typeReads, randomCreates, randomCalls := 0, 0, 0, 0, 0, 0, 0, 0
	var random WAPChromeRandom
	probe := func(stage string, details any) error {
		events = append(events, facesOriginalEvent{Stage: stage, Details: viewPreludeJSON(t, details), State: snapshot()})
		if stage == in.Failure.String() {
			failures++
			if failures == in.FailureN {
				return &viewChargeGateProbeError{Stage: stage}
			}
		}
		if stage == in.MutationStage.String() {
			mutations++
			if mutations == in.MutationN {
				if textEqual(in.Mutation, "null") {
					s.Class = nil
				} else {
					s.Class = alternate
				}
			}
		}
		return nil
	}
	p := WAPBookViewFaceSteps{}
	p.ClassText = func(receiver *WAPClassModel, name string) (legacy.Text, error) {
		script, index := in.FaceReads, faceReads-1
		value := receiver.BBSFace
		if name == "bbsType" {
			script, index, value = in.TypeReads, typeReads-1, receiver.BBSType
		}
		if script != nil && index < len(script) {
			return script[index], nil
		}
		return value, nil
	}
	p.ClassSetText = func(receiver *WAPClassModel, name string, value legacy.Text) error {
		if name == "bbsFace" {
			receiver.BBSFace = value
		} else if name == "bbsType" {
			receiver.BBSType = value
		} else {
			t.Fatal("unknown face setter", name)
		}
		return nil
	}
	p.NewRandom = func() (WAPChromeRandom, error) {
		if in.RandomNull {
			random = nil
		} else {
			random = legacy.NewFrameworkRandom(in.Seed)
		}
		return random, nil
	}
	errorDetails := func(err error) (string, legacy.Text) {
		var probe *viewChargeGateProbeError
		if errors.As(err, &probe) {
			return "System.InvalidOperationException", legacy.TextFromString("controlled:" + probe.Stage)
		}
		if errors.Is(err, legacy.ErrCLRNullString) {
			return "System.NullReferenceException", legacy.TextFromString("\u672a\u5c06\u5bf9\u8c61\u5f15\u7528\u8bbe\u7f6e\u5230\u5bf9\u8c61\u7684\u5b9e\u4f8b\u3002")
		}
		var clr *WAPBookViewContentError
		if errors.As(err, &clr) && clr.Kind == "System.IndexOutOfRangeException" {
			return clr.Kind, legacy.TextFromString("\u7d22\u5f15\u8d85\u51fa\u4e86\u6570\u7ec4\u754c\u9650\u3002")
		}
		t.Fatal("unmapped native face exception", err)
		return "", nil
	}
	p.Observe = func(e *WAPBookViewEvent) error {
		switch e.Stage {
		case "face-class-get":
			if e.Name == "bbsFace" {
				faceReads++
			} else {
				typeReads++
			}
			return probe(e.Stage, map[string]any{"name": e.Name, "receiver_null": wapNullModelReference(e.Args[0]), "initial_same": e.Args[0] == initialClass, "alternate_same": e.Args[0] == alternate, "original_offset": e.Args[1]})
		case "face-class-set":
			return probe(e.Stage, map[string]any{"name": e.Name, "value": e.Args[1], "receiver_null": wapNullModelReference(e.Args[0]), "initial_same": e.Args[0] == initialClass, "alternate_same": e.Args[0] == alternate, "original_offset": e.Args[2]})
		case "face-index-of", "face-split":
			return probe(e.Stage, map[string]any{"value": e.Args[0], "delimiter": e.Args[1], "original_offset": e.Args[2]})
		case "face-array-part":
			return probe(e.Stage, map[string]any{"values": facesOriginalValue(t, e.Args[0]), "index": e.Args[1], "original_offset": e.Args[2]})
		case "face-random-new":
			randomCreates++
			return probe(e.Stage, map[string]any{"original_offset": 0x2c93})
		case "face-random-next":
			randomCalls++
			return probe(e.Stage, map[string]any{"min": e.Args[1], "max": e.Args[2], "random_null": wapNullModelReference(e.Args[0]), "random_same": e.Args[0] == random, "original_offset": 0x2ca6})
		case "face-inner-catch":
			innerCatches++
			kind, message := errorDetails(e.Args[0].(error))
			return probe(e.Stage, map[string]any{"exception": kind, "message": message, "original_offset": 0x2cc5})
		case "face-next":
			terminals++
			return probe("face-next-terminal", map[string]any{"book_null": s.Book == nil, "book_same": s.Book == book, "bbs_same": e.Args[0] == bbs, "original_offset": 0x10e1})
		}
		t.Fatal("unmapped face operation", e.Stage)
		return nil
	}
	p.AfterOperation = func(e *WAPBookViewEvent) error {
		if !e.Completed {
			t.Fatal("face operation completed before native result")
		}
		stage := e.Stage + "-completed"
		switch e.Stage {
		case "face-class-get", "face-index-of", "face-array-part", "face-random-next":
			return probe(stage, map[string]any{"result": e.Value})
		case "face-class-set":
			return probe(stage, map[string]any{"value": e.Args[1]})
		case "face-split":
			return probe(stage, map[string]any{"result": facesOriginalValue(t, e.Value)})
		case "face-random-new":
			return probe(stage, map[string]any{"random_null": wapNullModelReference(e.Value)})
		}
		t.Fatal("unexpected completed face continuation", e.Stage)
		return nil
	}
	p.AfterStore = func(frame *WAPBookViewState, name string, value any, offset int) error {
		if frame != s {
			t.Fatal("face store lost same frame")
		}
		return probe("store", map[string]any{"name": name, "value": facesOriginalValue(t, value), "original_offset": offset})
	}
	p.Next = func(frame *WAPBookViewState, u, a, b any) error {
		if frame != s || u != user || a != ad || b != bbs {
			t.Fatal("face next lost same frame/user/ad/BBS")
		}
		return &viewChargeGateProbeError{Stage: "next", Terminal: true}
	}
	err = LoadWAPBookViewFaces(s, user, ad, bbs, p)
	cause := viewChargeGateErrorType(err)
	var terminal *viewChargeGateProbeError
	if errors.As(err, &terminal) && terminal.Terminal {
		cause = "LegacyWapBBSViewFacesOracle+Terminal"
	}
	if cause != c.Error.Cause || terminals != c.Terminals || innerCatches != c.InnerCatches || faceReads != c.FaceReads || typeReads != c.TypeReads || randomCreates != c.RandomCreates || randomCalls != c.RandomCalls {
		t.Fatalf("face original outcome/leaf counts differ: %s %d/%d/%d/%d/%d/%d want %s %d/%d/%d/%d/%d/%d", cause, terminals, innerCatches, faceReads, typeReads, randomCreates, randomCalls, c.Error.Cause, c.Terminals, c.InnerCatches, c.FaceReads, c.TypeReads, c.RandomCreates, c.RandomCalls)
	}
	want := c.Events[:len(c.Events)-1]
	if len(events) != len(want) {
		t.Fatalf("face event count got %d want %d", len(events), len(want))
	}
	for i := range events {
		viewPreludeEqual(t, events[i], want[i], fmt.Sprintf("face event %d %s", i, want[i].Stage))
	}
	viewPreludeEqual(t, snapshot(), c.State, "face complete frame/live initial/alternate model and arrays")
}
