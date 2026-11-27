package httpapp

import (
	"context"
	"errors"
	"reflect"
	"strconv"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func bookReplyAdmissionOwners(t *testing.T, ctx context.Context) (*repository.WAPBBSReplyBLL, *repository.WAPUserBLL, *repository.WAPBLLConnection) {
	t.Helper()
	mainOwner := &repository.WAPBLLConnection{Identity: legacy.TextFromString("saved-main")}
	replyOwner := &repository.WAPBLLConnection{Identity: legacy.TextFromString("saved-reply")}
	laterOwner := &repository.WAPBLLConnection{Identity: legacy.TextFromString("later")}
	r := &repository.WAPBLLRuntime{Resolve: func(instance legacy.Text) (*repository.WAPBLLConnection, error) {
		switch instance.String() {
		case "saved-main":
			return mainOwner, nil
		case "saved-reply":
			return replyOwner, nil
		default:
			return laterOwner, nil
		}
	}}
	main, err := r.NewUserBLL(legacy.TextFromString("saved-main"))
	if err != nil {
		t.Fatal(err)
	}
	reply, err := r.NewBBSReplyBLL(ctx, legacy.TextFromString("saved-reply"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.NewUserBLL(legacy.TextFromString("later")); err != nil {
		t.Fatal(err)
	}
	if _, err := r.NewBBSReplyBLL(ctx, legacy.TextFromString("later")); err != nil {
		t.Fatal(err)
	}
	return reply, main, replyOwner
}

func allBookReplyAdmissionCapabilities() bookReplyAddCapabilities {
	return bookReplyAddCapabilities{
		ExceptionBoundaryProven: true, VisitProven: true,
		ShowClassProven: true, ContinuationStorageProven: true,
	}
}

func TestWAPBookReplyAdmissionDefaultBinderRequiresSavedProfiles(t *testing.T) {
	for _, customFormatter := range []bool{false, true} {
		t.Run(strconv.FormatBool(customFormatter), func(t *testing.T) {
			ctx := context.Background()
			reply, main, _ := bookReplyAdmissionOwners(t, ctx)
			frame := &auth.WAPBookReplyState{WAPLoadBodyState: &auth.WAPLoadBodyState{BLL: main}}
			futureCalls := 0
			base := auth.WAPHomepageSteps{}
			base.Body.Clock = func() (time.Time, error) { futureCalls++; return time.Time{}, errors.New("future Now") }
			steps := auth.WAPBookReplyAddSteps{
				ClassText: func(*auth.WAPClassModel, string) (legacy.Text, error) {
					futureCalls++
					return nil, errors.New("future class getter")
				},
				BookNumber: func(*auth.WAPBBSModel, string) (int64, error) {
					futureCalls++
					return 0, errors.New("future book getter")
				},
				SiteText:   func(any, string) (legacy.Text, error) { futureCalls++; return nil, errors.New("future site getter") },
				Visit:      func(legacy.Text) error { futureCalls++; return nil },
				ShowClass:  func(*auth.WAPBookReplyState) error { futureCalls++; return nil },
				UpdateSQL:  func(any, legacy.Text) (int64, error) { futureCalls++; return 0, nil },
				ClearCache: func(legacy.Text) error { futureCalls++; return nil },
			}
			if customFormatter {
				steps.ExceptionString = func(error) (legacy.Text, error) { futureCalls++; return legacy.TextFromString("custom"), nil }
			}
			p := (LegacyFlow{}).bindBookReplyAdd(ctx, frame, nil, base, nil, steps)
			if p.Add == nil || p.ExceptionString == nil || p.Visit == nil || p.ShowClass == nil || futureCalls != 0 {
				t.Fatal("binder executed future continuations or omitted narrow formatter", futureCalls)
			}
			// A normal-flow proof never replaces the real saved-owner profile.
			model := auth.NewWAPBBSReplyModel()
			model.DevID, model.Nickname, model.Content = legacy.TextFromString("1000"), legacy.TextFromString("member"), legacy.TextFromString("reply")
			model.ReDate, _ = legacy.CLRBusinessDateTime(time.Date(2026, 11, 1, 12, 34, 0, 0, legacy.Shanghai()), 0)
			id, err := p.Add(reply, model)
			want := auth.ErrWAPBookReplyPending
			if bookReplyNormalFlowVerified {
				want = auth.ErrWAPBBSReplyAddPending
			}
			if id != 0 || !errors.Is(err, want) || futureCalls != 0 {
				t.Fatal("missing saved profile reached executor/continuations", id, err, futureCalls)
			}
			if _, err := p.Add(reply, nil); !errors.Is(err, legacy.ErrCLRNullString) {
				t.Fatal("static capability check moved before original null model boundary", err)
			}
			var nullReply *repository.WAPBBSReplyBLL
			if _, err := p.Add(nullReply, auth.NewWAPBBSReplyModel()); !errors.Is(err, legacy.ErrCLRNullString) {
				t.Fatal("null BLL boundary changed", err)
			}
			page := (LegacyFlow{}).bindBookReplyPage(ctx, nil, base, auth.WAPBookReplyPageSteps{})
			if page.Add != nil {
				t.Fatal("bare page binder acquired a request-owned Add")
			}
		})
	}
}

func TestWAPBookReplyAdmissionEachCapabilityRequired(t *testing.T) {
	ctx := context.Background()
	reply, main, _ := bookReplyAdmissionOwners(t, ctx)
	for mask := 0; mask < 15; mask++ {
		t.Run(strconv.Itoa(mask), func(t *testing.T) {
			proof := bookReplyAddCapabilities{
				ExceptionBoundaryProven: mask&1 != 0, VisitProven: mask&2 != 0,
				ShowClassProven: mask&4 != 0, ContinuationStorageProven: mask&8 != 0,
			}
			profiles, executions := 0, 0
			counts := make(map[string]int)
			admit := newBookReplyAddAdmission(main, proof, bookReplyAddProfileChecks{
				Reply: func(context.Context, *repository.WAPBLLConnection, int32, legacy.Text, []*auth.WAPBBSReplyParameter) error {
					profiles++
					return nil
				},
				Main: func(context.Context, *repository.WAPUserBLL, bool) error { profiles++; return nil },
			})
			id, err := reply.AddAdmittedControlled(auth.NewWAPBBSReplyModel(), admit, auth.WAPBBSReplyAddSteps{
				Observe: func(event *auth.WAPBBSReplyAddEvent) error { counts[event.Stage]++; return nil },
				ExecuteScalar: func(any, int32, legacy.Text, []*auth.WAPBBSReplyParameter) (any, error) {
					executions++
					return int64(1), nil
				},
			})
			if id != 0 || !errors.Is(err, auth.ErrWAPBookReplyPending) || profiles != 0 || executions != 0 {
				t.Fatal("partial capabilities reached a profile/executor", id, err, profiles, executions)
			}
			if counts["parameter-new"] != 13 || counts["getter"] != 13 || counts["parameter-value"] != 13 || counts["query"] != 1 || counts["convert-int64"] != 0 {
				t.Fatal("static admission did not use exactly one original capture", counts)
			}
		})
	}
}

func TestWAPBookReplyAdmissionMissingProfilesClosed(t *testing.T) {
	reply, main, _ := bookReplyAdmissionOwners(t, context.Background())
	for mask := 0; mask < 3; mask++ {
		t.Run(strconv.Itoa(mask), func(t *testing.T) {
			calls := 0
			check := bookReplyAddProfileChecks{}
			if mask&1 != 0 {
				check.Reply = func(context.Context, *repository.WAPBLLConnection, int32, legacy.Text, []*auth.WAPBBSReplyParameter) error {
					calls++
					return nil
				}
			}
			if mask&2 != 0 {
				check.Main = func(context.Context, *repository.WAPUserBLL, bool) error { calls++; return nil }
			}
			_, err := reply.AddAdmittedControlled(auth.NewWAPBBSReplyModel(), newBookReplyAddAdmission(main, allBookReplyAdmissionCapabilities(), check), auth.WAPBBSReplyAddSteps{
				ExecuteScalar: func(any, int32, legacy.Text, []*auth.WAPBBSReplyParameter) (any, error) { calls++; return nil, nil },
			})
			if !errors.Is(err, auth.ErrWAPBookReplyPending) || calls != 0 {
				t.Fatal("missing saved profile was treated as readiness", err, calls)
			}
		})
	}
}

func TestWAPBookReplyAdmissionSavedOwnersAndOneCapture(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	reply, main, owner := bookReplyAdmissionOwners(t, ctx)
	var order []string
	var captured []*auth.WAPBBSReplyParameter
	var sql legacy.Text
	var constructors []*auth.WAPBBSReplyAddEvent
	getters, setters, queries := 0, 0, 0
	admit := newBookReplyAddAdmission(main, allBookReplyAdmissionCapabilities(), bookReplyAddProfileChecks{
		Reply: func(gotCtx context.Context, saved *repository.WAPBLLConnection, command int32, source legacy.Text, parameters []*auth.WAPBBSReplyParameter) error {
			order = append(order, "reply-profile")
			if gotCtx != ctx || saved != owner || command != 1 || source.String() != auth.WAPBBSReplyAddCommand || len(parameters) != 13 {
				t.Fatal("reply profile lost saved owner/context/original command")
			}
			if value, ok := parameters[5].Value.(legacy.Text); !ok || value != nil {
				t.Fatal("profile replayed captured null parameter preparation", parameters[5].Value)
			}
			captured, sql = parameters, source
			return nil
		},
		Main: func(gotCtx context.Context, saved *repository.WAPUserBLL, includeMessage bool) error {
			order = append(order, "main-profile")
			if gotCtx != ctx || saved != main || !includeMessage {
				t.Fatal("saved MainBLL/conservative message capability changed")
			}
			return nil
		},
	})
	id, err := reply.AddAdmittedControlled(auth.NewWAPBBSReplyModel(), admit, auth.WAPBBSReplyAddSteps{
		Connection: func() (any, error) { t.Fatal("caller replaced saved reply connection"); return nil, nil },
		Observe: func(event *auth.WAPBBSReplyAddEvent) error {
			switch event.Stage {
			case "parameter-new":
				constructors = append(constructors, event)
			case "getter":
				getters++
			case "parameter-value":
				setters++
			case "query":
				queries++
			}
			return nil
		},
		ExecuteScalar: func(saved any, command int32, source legacy.Text, parameters []*auth.WAPBBSReplyParameter) (any, error) {
			order = append(order, "executor")
			if saved != owner || command != 1 || &parameters[0] != &captured[0] || &source[0] != &sql[0] {
				t.Fatal("executor rebuilt the admitted command/parameter array")
			}
			for i, parameter := range parameters {
				if parameter != captured[i] {
					t.Fatal("admitted parameter object was replaced", i)
				}
			}
			return int64(27), nil
		},
	})
	if err != nil || id != 27 || !reflect.DeepEqual(order, []string{"reply-profile", "main-profile", "executor"}) || len(constructors) != 13 || getters != 13 || setters != 13 || queries != 1 {
		t.Fatal("saved admission ordering/original one-capture domain changed", id, err, order, len(constructors), getters, setters, queries)
	}
	for i, event := range constructors {
		if !event.Completed || event.Parameter != captured[i] {
			t.Fatal("admission did not borrow the originally constructed parameter", i)
		}
	}
}

func TestWAPBookReplyAdmissionProfileAndExecutorErrorsUnchanged(t *testing.T) {
	reply, main, _ := bookReplyAdmissionOwners(t, context.Background())
	ordinary := errors.New("ordinary profile failure")
	for _, stage := range []string{"reply", "main", "executor", "scalar"} {
		t.Run(stage, func(t *testing.T) {
			var order []string
			check := bookReplyAddProfileChecks{
				Reply: func(context.Context, *repository.WAPBLLConnection, int32, legacy.Text, []*auth.WAPBBSReplyParameter) error {
					order = append(order, "reply")
					if stage == "reply" {
						return ordinary
					}
					return nil
				},
				Main: func(context.Context, *repository.WAPUserBLL, bool) error {
					order = append(order, "main")
					if stage == "main" {
						return ordinary
					}
					return nil
				},
			}
			_, err := reply.AddAdmittedControlled(auth.NewWAPBBSReplyModel(), newBookReplyAddAdmission(main, allBookReplyAdmissionCapabilities(), check), auth.WAPBBSReplyAddSteps{
				ExecuteScalar: func(any, int32, legacy.Text, []*auth.WAPBBSReplyParameter) (any, error) {
					order = append(order, "executor")
					if stage == "scalar" {
						return &auth.WAPCountDBNull{}, nil
					}
					return nil, ordinary
				},
			})
			wantOrder := []string{"reply", "main", "executor"}
			wantErr := ordinary
			if stage == "reply" {
				wantOrder = wantOrder[:1]
			}
			if stage == "main" {
				wantOrder = wantOrder[:2]
			}
			if stage == "scalar" {
				wantErr = auth.ErrWAPBBSReplyAddInvalidCast
			}
			if err != wantErr || !reflect.DeepEqual(order, wantOrder) {
				t.Fatal("ordinary error was relabeled pending or executor was retried", err, order)
			}
		})
	}
}

func TestWAPBookReplyAdmissionCustomAddPreserved(t *testing.T) {
	ordinary := errors.New("custom add")
	calls := 0
	model, owner := auth.NewWAPBBSReplyModel(), new(int)
	base := auth.WAPBookReplyAddSteps{
		Add: func(gotOwner any, gotModel *auth.WAPBBSReplyModel) (int64, error) {
			calls++
			if gotOwner != owner || gotModel != model {
				t.Fatal("custom callback arguments were replaced")
			}
			return 7, ordinary
		},
		ExceptionString: func(error) (legacy.Text, error) { return legacy.TextFromString("custom formatter"), nil },
	}
	p := (LegacyFlow{}).bindBookReplyAdd(context.Background(), nil, nil, auth.WAPHomepageSteps{}, nil, base)
	id, err := p.Add(owner, model)
	if id != 7 || err != ordinary || calls != 1 || p.IsPending(ordinary) {
		t.Fatal("custom Add changed or ordinary error relabeled pending", id, err, calls)
	}
	text, err := p.ExceptionString(ordinary)
	if err != nil || text.String() != "custom formatter" {
		t.Fatal("custom exception callback was replaced", text, err)
	}
}
