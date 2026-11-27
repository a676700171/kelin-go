package auth

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

func albumLockSteps(t *testing.T) WAPReferenceLockUserSteps {
	t.Helper()
	guard := (*WAPCacheRuntime)(nil).ReplyGuardSteps(context.Background())
	guard.IsNumeric = func(legacy.Text) (bool, error) { return true, nil }
	guard.Connection = func() (any, error) { return "late-owner", nil }
	return WAPReferenceLockUserSteps{Guard: guard, ExecuteDataset: func(any, int32, legacy.Text, []*WAPReferenceLockUserParameter) (*WAPCounterDataset, error) {
		return nil, nil
	}}
}

func TestWAPAlbumUploadLockShortCircuit(t *testing.T) {
	for stop := range 3 {
		t.Run(fmt.Sprint(stop), func(t *testing.T) {
			p, calls := albumLockSteps(t), []string{}
			p.Guard.IsNumeric = func(v legacy.Text) (bool, error) { calls = append(calls, v.String()); return len(calls) != stop+1, nil }
			p.Guard.ParseInt64 = func(legacy.Text) (int64, error) { t.Fatal("parse after false Numeric"); return 0, nil }
			p.Guard.Connection = func() (any, error) { t.Fatal("handle after false Numeric"); return nil, nil }
			value, err := IsWAPReferenceLockUser(legacy.TextFromString("1000"), legacy.TextFromString("42"), legacy.TextFromString("886"), p)
			if err != nil || value != -1 || !slices.Equal(calls, []string{"1000", "42", "886"}[:stop+1]) {
				t.Fatal(value, err, calls)
			}
		})
	}
}

func TestWAPAlbumUploadLockFailurePrefixes(t *testing.T) {
	expected := []string{"numeric/", "numeric/", "numeric/", "parameter/@siteid", "parse/", "parameter-value/@siteid", "parameter/@classid", "parse/", "parameter-value/@classid", "parameter/@userid", "parse/", "parameter-value/@userid", "connection/", "query/"}
	for stop := range len(expected) {
		t.Run(fmt.Sprint(stop), func(t *testing.T) {
			p, events := albumLockSteps(t), []string{}
			marker := errors.New("ordinary lock boundary failure")
			p.Guard.Observe = func(e *WAPReplyGuardEvent) error {
				events = append(events, e.Stage+"/"+e.Name)
				if len(events) == stop+1 {
					return marker
				}
				return nil
			}
			_, err := IsWAPReferenceLockUser(legacy.TextFromString("1000"), legacy.TextFromString("42"), legacy.TextFromString("886"), p)
			if err != marker || !slices.Equal(events, expected[:stop+1]) {
				t.Fatal(err, events)
			}
		})
	}
}

func TestWAPAlbumUploadLockParametersLateOwner(t *testing.T) {
	p := albumLockSteps(t)
	owner, parses := "before", []string{}
	queryCalls := 0
	p.Guard.ParseInt64 = func(v legacy.Text) (int64, error) {
		parses = append(parses, v.String())
		if len(parses) == 3 {
			owner = "after-third-parse"
		}
		return legacy.ParseCLRInt64ZhCN(v)
	}
	p.Guard.Connection = func() (any, error) {
		if !slices.Equal(parses, []string{"1000", "886", "42"}) {
			t.Fatal("early handle", parses)
		}
		return owner, nil
	}
	p.ExecuteDataset = func(actual any, command int32, source legacy.Text, parameters []*WAPReferenceLockUserParameter) (*WAPCounterDataset, error) {
		queryCalls++
		if actual != "after-third-parse" || command != 1 || source.String() != "SELECT lockdate, DATEDIFF(dd, GETDATE(), operdate + lockdate) AS dd FROM user_lock where siteid=@siteid and (classid=@classid or classid=0) and lockuserid=@userid" || len(parameters) != 3 {
			t.Fatal(actual, command, source, parameters)
		}
		for i, name := range []string{"@siteid", "@classid", "@userid"} {
			if parameters[i].Name.String() != name || parameters[i].Type != 0 {
				t.Fatal(parameters[i])
			}
			value, ok := parameters[i].Value.(int64)
			if !ok || value != []int64{1000, 886, 42}[i] {
				t.Fatal("boxed parameter", parameters[i])
			}
		}
		return nil, nil
	}
	if value, err := IsWAPReferenceLockUser(legacy.TextFromString("1000"), legacy.TextFromString("42"), legacy.TextFromString("886"), p); err != nil || value != -1 {
		t.Fatal(value, err)
	}
	if queryCalls != 1 || !slices.Equal(parses, []string{"1000", "886", "42"}) {
		t.Fatal("missing query/parse completion", queryCalls, parses)
	}
}

func TestWAPAlbumUploadLockResultTail(t *testing.T) {
	for _, name := range []string{"nil", "empty", "permanent", "zero-dd", "positive", "negative", "lock-error", "dd-error"} {
		t.Run(name, func(t *testing.T) {
			p, parses := albumLockSteps(t), 0
			marker := errors.New("result parse failure")
			p.Guard.ParseInt64 = func(v legacy.Text) (int64, error) {
				parses++
				if name == "lock-error" && parses == 4 || name == "dd-error" && parses == 5 {
					return 0, marker
				}
				return legacy.ParseCLRInt64ZhCN(v)
			}
			lock, dd, want := int64(2), int64(3), int64(3)
			switch name {
			case "nil", "empty", "zero-dd":
				dd, want = 0, -1
			case "permanent", "dd-error":
				lock, want = 0, 0
			case "negative":
				dd, want = -3, -3
			}
			p.ExecuteDataset = func(any, int32, legacy.Text, []*WAPReferenceLockUserParameter) (*WAPCounterDataset, error) {
				if name == "nil" {
					return nil, nil
				}
				if name == "empty" {
					return NewWAPCounterDataset(nil), nil
				}
				return NewWAPCounterDataset([]*WAPCounterRow{{Cells: map[string]any{"lockdate": &WAPCountInt64{Value: lock}, "dd": &WAPCounterInt32{Value: int32(dd)}}}}), nil
			}
			value, err := IsWAPReferenceLockUser(legacy.TextFromString("1000"), legacy.TextFromString("42"), legacy.TextFromString("886"), p)
			if name == "lock-error" || name == "dd-error" {
				if err != marker || parses != map[string]int{"lock-error": 4, "dd-error": 5}[name] {
					t.Fatal(value, err, parses)
				}
			} else if err != nil || value != want || parses != map[bool]int{true: 3, false: 5}[name == "nil" || name == "empty"] {
				t.Fatal(value, err, parses)
			}
		})
	}
}

func TestWAPAlbumUploadLockFactoryNeedsNumeric(t *testing.T) {
	p := (*WAPCacheRuntime)(nil).ReferenceLockUserSteps(context.Background())
	if p.Guard.IsNumeric != nil {
		t.Fatal("S factory inherited F Numeric")
	}
	if _, err := IsWAPReferenceLockUser(legacy.TextFromString("-1"), nil, nil, p); !errors.Is(err, ErrWAPReplyGuardPending) {
		t.Fatal("missing S Numeric fell back", err)
	}
}

func TestWAPAlbumUploadLockSubmitCatch(t *testing.T) {
	for _, name := range []string{"F-locked", "S-locked", "F-ordinary", "S-ordinary", "F-pending", "S-pending", "F-wrapped", "S-wrapped"} {
		t.Run(name, func(t *testing.T) {
			reference := name[0] == 'S'
			f, marker := newAlbumUploadFixture(t, reference), errors.New("ordinary lock query error")
			f.s.Num = 1
			f.v["toclassid"] = "887"
			p := albumLockSteps(t)
			lockCalls := 0
			query := func() (*WAPCounterDataset, error) {
				if name[2:] == "ordinary" {
					return nil, marker
				}
				if name[2:] == "pending" {
					return nil, ErrWAPReplyGuardPending
				}
				if name[2:] == "wrapped" {
					return nil, fmt.Errorf("wrapped: %w", ErrWAPReplyGuardPending)
				}
				return NewWAPCounterDataset([]*WAPCounterRow{{Cells: map[string]any{"lockdate": &WAPCountInt64{Value: 0}, "dd": &WAPCounterInt32{Value: 2}}}}), nil
			}
			p.Guard.ExecuteDataset = func(any, int32, legacy.Text) (*WAPCounterDataset, error) { return query() }
			p.ExecuteDataset = func(any, int32, legacy.Text, []*WAPReferenceLockUserParameter) (*WAPCounterDataset, error) {
				return query()
			}
			f.p.IsLockUser = func(site, user, class legacy.Text) (int64, error) {
				lockCalls++
				f.events = append(f.events, "actual-lock")
				if class.String() != "886" || len(f.saves) != 1 || len(f.spaces) != 1 || len(f.logs) == 0 {
					t.Fatal("wrong lock location/ClassID", class, f.events)
				}
				if reference {
					return IsWAPReferenceLockUser(site, user, class, p)
				}
				return IsWAPLockUser(site, user, class, p.Guard)
			}
			f.p.IsPending = func(err error) bool { return errors.Is(err, ErrWAPReplyGuardPending) }
			formatted := false
			f.p.ExceptionText = func(err error) (legacy.Text, error) {
				if err != marker {
					t.Fatal("wrong formatter error", err)
				}
				formatted = true
				return legacy.TextFromString("formatted lock error"), nil
			}
			err := SubmitWAPAlbumUpload(f.s, f.p)
			if lockCalls != 1 {
				t.Fatal("Submit did not reach lock exactly once", lockCalls, err, f.events)
			}
			if len(f.inserted) != 0 || slices.Contains(f.events, "new-album") || len(f.saves) != 1 || len(f.spaces) != 1 {
				t.Fatal("Add or compensation after lock", f.events)
			}
			switch name[2:] {
			case "locked":
				if err != nil || f.s.INFO.String() != "LOCK" || f.s.ERROR.String() != "" || formatted {
					t.Fatal(err, f.s.INFO, f.s.ERROR)
				}
			case "ordinary":
				want := "Operation failed."
				if !reference {
					want = "formatted lock error"
				}
				if err != nil || f.s.ERROR.String() != want || formatted == reference {
					t.Fatal(err, f.s.ERROR, formatted)
				}
			default:
				if !errors.Is(err, ErrWAPReplyGuardPending) || f.s.INFO.String() != "" || f.s.ERROR.String() != "" || formatted {
					t.Fatal(err, f.s.INFO, f.s.ERROR, formatted)
				}
			}
		})
	}
}
