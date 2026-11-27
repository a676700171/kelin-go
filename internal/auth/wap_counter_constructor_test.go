package auth

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

type counterConstructorEvent struct {
	Key            *string
	Kind           string
	ID, DAL        int
	Instance       legacy.Text
	Connection     legacy.Text
	InstanceStatic legacy.Text `json:"instance_static"`
	UserStatic     legacy.Text `json:"user_static"`
	Argument       legacy.Text
}

type counterConstructorCase struct {
	Instance                legacy.Text
	Profile                 int
	Failure, Mutation, Mode string
	NullOld                 bool                    `json:"null_old"`
	InitialOld              counterConstructorEvent `json:"initial_old"`
	InitialDAL              counterConstructorEvent `json:"initial_dal"`
	Events                  []counterConstructorEvent
	ConstructorError        *string `json:"constructor_error"`
	OldError                *string `json:"old_error"`
	TargetError             *string `json:"target_error"`
	TargetCreated           bool    `json:"target_created"`
	OldResultSame           bool    `json:"old_result_same"`
	TargetResultSame        bool    `json:"target_result_same"`
	Old, Attempt            counterConstructorEvent
	OldDAL                  counterConstructorEvent `json:"old_dal"`
	AttemptDAL              counterConstructorEvent `json:"attempt_dal"`
	InstanceStatic          legacy.Text             `json:"instance_static"`
	UserStatic              legacy.Text             `json:"user_static"`
}

type counterConstructorProvider struct{ serial int }

func TestOriginalWAPCounterConstructorsAndBLLWrapper(t *testing.T) {
	data, err := os.ReadFile("testdata/csharp_wap_counter_constructor.json")
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(data)
	if hex.EncodeToString(hash[:]) != "c918f9e44a3ce79bcf83bd9b3c30b43207e2ac40144f44bd51c5d27465b05bfd" {
		t.Fatal("immutable constructor evidence changed")
	}
	var fixture struct {
		Assembly      string      `json:"assembly_sha256"`
		InitialStatic legacy.Text `json:"initial_static"`
		Shape         struct {
			Original []struct {
				Instructions, Bytes, Catches int
				ILHash                       string `json:"il_sha256"`
				IL                           []string
			}
		}
		Cases []counterConstructorCase
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	counts, sizes := []int{12, 20, 9, 3}, []int{28, 56, 18, 11}
	hashes := []string{"C550A4714BDB3A00DA54B25E8A43CD836BFC9C1B001E3B015AED2581837C729D", "F1F40E3BAD4A86A61143B0CADF59CDCA8B2683B13DE320E5CCD67A92AA137F1D", "AB113E5F723FD3FC91A80413F520EC8D14BD863D739C7754BDC8D70B21FC83E1", "C1073D1B9CCDC25F114ED8123882B8938D1B4D3A3EFABE8D8A3D7C366538CA33"}
	if fixture.Assembly != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || fixture.InitialStatic == nil || len(fixture.InitialStatic) != 0 || len(fixture.Shape.Original) != 4 || len(fixture.Cases) != 122 {
		t.Fatal("constructor source/shape changed")
	}
	for i, shape := range fixture.Shape.Original {
		if shape.Instructions != counts[i] || len(shape.IL) != counts[i] || shape.Bytes != sizes[i] || shape.Catches != 0 || shape.ILHash != hashes[i] {
			t.Fatalf("complete original method %d changed", i)
		}
	}
	for index, c := range fixture.Cases {
		t.Run(strconv.Itoa(index), func(t *testing.T) {
			text := legacy.TextFromString
			statics := &WAPCounterBLLStatics{Instance: text("seed")}
			userStatic := text("user-static")
			ids := map[any]int{}
			id := func(v any) int {
				if wapNullModelReference(v) {
					return 0
				}
				if ids[v] == 0 {
					ids[v] = len(ids) + 1
				}
				return ids[v]
			}
			var old, attempt, activeQuery *WAPCounterBLLReference
			var activeDAL *WAPCounterDALReference
			snapshot := func(receiver any, key *string, argument legacy.Text) counterConstructorEvent {
				e := counterConstructorEvent{Key: key, Kind: "null", ID: id(receiver), InstanceStatic: statics.Instance, UserStatic: userStatic, Argument: argument}
				if wapNullModelReference(receiver) {
					return e
				}
				switch r := receiver.(type) {
				case *WAPCounterBLLReference:
					e.Kind = "bll"
					e.DAL = id(r.DAL)
				case *WAPCounterDALReference:
					e.Kind = "dal"
					e.Instance = r.Instance
					e.Connection = r.Connection
				default:
					t.Fatalf("unexpected original receiver %T", receiver)
				}
				return e
			}
			events := []counterConstructorEvent{}
			counts := map[string]int{}
			failure, mutation, mode := "", "", ""
			probe := errors.New("counter constructor probe")
			begin := func(stage string, receiver any, arg legacy.Text) error {
				counts[stage]++
				key := stage + ":" + strconv.Itoa(counts[stage])
				events = append(events, snapshot(receiver, &key, arg))
				if mutation == key {
					switch mode {
					case "static":
						statics.Instance = append(text("mutated-static"), 0xd800)
					case "instance":
						if activeDAL != nil {
							activeDAL.Instance = append(text("mutated-instance"), 0xdc00)
						}
					case "connection":
						if d, ok := receiver.(*WAPCounterDALReference); ok && d != nil {
							d.Connection = append(text("mutated-connection"), 0xd800)
						}
					case "replace-dal":
						if stage == "wrapper:dal" && activeQuery == old && activeDAL != nil {
							old.DAL = activeDAL
						}
					}
				}
				if failure == key {
					return probe
				}
				return nil
			}
			observe := func(stage string, receiver any) error {
				if stage == "bll:object" {
					attempt = receiver.(*WAPCounterBLLReference)
				}
				if d, ok := receiver.(*WAPCounterDALReference); ok && d != nil && len(stage) >= 4 && stage[:4] == "dal:" {
					activeDAL = d
				}
				return begin(stage, receiver, nil)
			}
			providers := map[*WAPCounterDALReference]*counterConstructorProvider{}
			serial := 0
			p := WAPCounterConstructorSteps{Observed: observe}
			p.ResolveConnection = func(instance legacy.Text) (legacy.Text, any, error) {
				if err := begin("resolve", activeDAL, instance); err != nil {
					return nil, nil, err
				}
				serial++
				handle := &counterConstructorProvider{serial}
				providers[activeDAL] = handle
				if c.Profile == 1 {
					return nil, handle, nil
				}
				if c.Profile == 2 {
					return legacy.Text{}, handle, nil
				}
				return concatWAPGateText(text("connection:"), instance), handle, nil
			}
			p.NewDAL = func(instance legacy.Text) (any, error) { return NewWAPCounterDAL(instance, p) }
			old, err = NewWAPCounterBLL(statics, text("old-instance"), p)
			if err != nil {
				t.Fatal("baseline old constructor failed", err)
			}
			oldDAL := old.DAL.(*WAPCounterDALReference)
			if !reflect.DeepEqual(snapshot(old, nil, nil), c.InitialOld) || !reflect.DeepEqual(snapshot(oldDAL, nil, nil), c.InitialDAL) {
				t.Fatal("old constructor baseline differs")
			}
			events = nil
			counts = map[string]int{}
			attempt = nil
			activeDAL = nil
			failure, mutation, mode = c.Failure, c.Mutation, c.Mode
			target, ctorErr := NewWAPCounterBLL(statics, c.Instance, p)
			attemptRef, attemptDAL := attempt, activeDAL
			if c.NullOld {
				old.DAL = nil
			}
			result := &counterConstructorProvider{-1}
			lookup := WAPCounterBLLLookupSteps{Observed: observe, Lookup: func(receiver any, username legacy.Text) (any, error) {
				if err := begin("lookup", receiver, username); err != nil {
					return nil, err
				}
				d := receiver.(*WAPCounterDALReference)
				if d.Provider != providers[d] || d.Provider == nil {
					t.Fatal("wrapper did not retain resolver-selected provider")
				}
				if c.Profile == 3 {
					return nil, nil
				}
				return result, nil
			}}
			activeQuery = old
			oldResult, oldErr := GetWAPCounterModel2FromBLL(old, append(text("old-owner"), 0xd800), lookup)
			var targetResult any
			var targetErr error
			if target != nil {
				activeQuery = target
				targetResult, targetErr = GetWAPCounterModel2FromBLL(target, nil, lookup)
			}
			errorName := func(err error) *string {
				if err == nil {
					return nil
				}
				name := ""
				if errors.Is(err, probe) {
					name = "LegacyWAPCounterConstructorOracle+ProbeException"
				} else if errors.Is(err, legacy.ErrCLRNullString) {
					name = "System.NullReferenceException"
				} else {
					t.Fatalf("unmapped constructor exception: %v", err)
				}
				return &name
			}
			if !reflect.DeepEqual(events, c.Events) {
				for i := 0; i < max(len(events), len(c.Events)); i++ {
					if i >= len(events) || i >= len(c.Events) || !reflect.DeepEqual(events[i], c.Events[i]) {
						t.Fatalf("event %d differs\ngot %+v\nwant %+v", i, events, c.Events)
					}
				}
			}
			if !reflect.DeepEqual(errorName(ctorErr), c.ConstructorError) || !reflect.DeepEqual(errorName(oldErr), c.OldError) || !reflect.DeepEqual(errorName(targetErr), c.TargetError) || (target != nil) != c.TargetCreated || (oldResult == result) != c.OldResultSame || (targetResult == result) != c.TargetResultSame {
				t.Fatal("constructor/wrapper return and exception behavior differs")
			}
			for _, pair := range [][2]counterConstructorEvent{{snapshot(old, nil, nil), c.Old}, {snapshot(oldDAL, nil, nil), c.OldDAL}, {snapshot(attemptRef, nil, nil), c.Attempt}, {snapshot(attemptDAL, nil, nil), c.AttemptDAL}} {
				if !reflect.DeepEqual(pair[0], pair[1]) {
					t.Fatalf("partial/saved state differs\ngot %+v\nwant %+v", pair[0], pair[1])
				}
			}
			if !wapLiveVisitEqual(statics.Instance, c.InstanceStatic) || !wapLiveVisitEqual(userStatic, c.UserStatic) {
				t.Fatal("counter static changed another BLL's static or was rolled back")
			}
		})
	}
}

func TestWAPCounterConstructorReachedDependenciesAndProviderOwnership(t *testing.T) {
	text := legacy.TextFromString
	statics := &WAPCounterBLLStatics{Instance: text("")}
	if bll, err := NewWAPCounterBLL(statics, text("next"), WAPCounterConstructorSteps{}); bll != nil || !errors.Is(err, ErrWAPCounterConstructorPending) || !wapLiveVisitEqual(statics.Instance, text("next")) {
		t.Fatalf("missing reached newDAL rolled back static: %v", err)
	}
	if bll, err := NewWAPCounterBLL(statics, text("null-dal"), WAPCounterConstructorSteps{NewDAL: func(legacy.Text) (any, error) { return (*WAPCounterDALReference)(nil), nil }}); bll != nil || !errors.Is(err, ErrWAPCounterConstructorPending) {
		t.Fatalf("an impossible null newobj was accepted as a completed constructor: %v", err)
	}
	var partial *WAPCounterDALReference
	if dal, err := NewWAPCounterDAL(nil, WAPCounterConstructorSteps{Observed: func(stage string, v any) error { partial = v.(*WAPCounterDALReference); return nil }}); dal != nil || !errors.Is(err, ErrWAPCounterConstructorPending) || partial == nil || partial.Instance != nil || partial.Connection == nil || len(partial.Connection) != 0 {
		t.Fatalf("missing resolver did not preserve partial original state: %v", err)
	}
	gap := errors.New("resolver pending")
	p := WAPCounterConstructorSteps{ResolveConnection: func(legacy.Text) (legacy.Text, any, error) { return nil, nil, gap }}
	p.NewDAL = func(instance legacy.Text) (any, error) { return NewWAPCounterDAL(instance, p) }
	if _, err := NewWAPCounterBLL(statics, nil, p); !errors.Is(err, gap) || statics.Instance != nil {
		t.Fatalf("constructor normalized error or rolled back nullable static: %v", err)
	}
	provider := &counterConstructorProvider{1}
	p.ResolveConnection = func(legacy.Text) (legacy.Text, any, error) { return text("opaque-label"), provider, nil }
	bll, err := NewWAPCounterBLL(statics, text("first"), p)
	if err != nil {
		t.Fatal(err)
	}
	saved := bll.DAL
	statics.Instance = text("later")
	result, err := GetWAPCounterModel2FromBLL(bll, nil, WAPCounterBLLLookupSteps{Lookup: func(d any, user legacy.Text) (any, error) {
		if d != saved || d.(*WAPCounterDALReference).Provider != provider || user != nil {
			t.Fatal("lookup refreshed provider or lost CLR null username")
		}
		return provider, nil
	}})
	if err != nil || result != provider {
		t.Fatalf("optional observers were incorrectly mandatory: %v", err)
	}
	if _, err := GetWAPCounterModel2FromBLL(bll, text("x"), WAPCounterBLLLookupSteps{}); !errors.Is(err, ErrWAPCounterConstructorPending) {
		t.Fatalf("missing lookup dependency silently completed: %v", err)
	}
}
