package httpapp

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type albumLockHTTPConnection struct {
	f func(context.Context, legacy.Text, []*auth.WAPReferenceLockUserParameter) (*auth.WAPCounterDataset, error)
}

func (c *albumLockHTTPConnection) QueryCodeWEB(context.Context, legacy.Text) (*auth.WAPTitleDataset, error) {
	panic("unexpected CodeWEB")
}
func (c *albumLockHTTPConnection) QueryWAPReplyGuard(ctx context.Context, command int32, source legacy.Text) (*auth.WAPCounterDataset, error) {
	if command != 1 {
		panic("wrong command")
	}
	return c.f(ctx, source, nil)
}
func (c *albumLockHTTPConnection) QueryWAPReferenceLockUser(ctx context.Context, command int32, source legacy.Text, params []*auth.WAPReferenceLockUserParameter) (*auth.WAPCounterDataset, error) {
	if command != 1 {
		panic("wrong command")
	}
	return c.f(ctx, source, params)
}

func TestWAPAlbumUploadLockHTTPProfiles(t *testing.T) {
	for _, reference := range []bool{false, true} {
		t.Run(fmt.Sprint(reference), func(t *testing.T) {
			tool, events := albumUploadSHTTPFixture(t, nil)
			f := LegacyFlow{ReferencePostTemplate: reference, WAPCache: tool.cache.Common()}
			type key struct{}
			ctx := context.WithValue(context.Background(), key{}, "request-context")
			numeric, queries := []string{}, 0
			second := &albumLockHTTPConnection{f: func(actual context.Context, source legacy.Text, params []*auth.WAPReferenceLockUserParameter) (*auth.WAPCounterDataset, error) {
				queries++
				if actual != ctx {
					t.Fatal("context replaced")
				}
				if reference {
					if source.String() != auth.WAPReferenceLockUserCommand || len(params) != 3 || params[0].Value != int64(7) || params[1].Value != int64(9) || params[2].Value != int64(8) {
						t.Fatal(source, params)
					}
				} else if source.String() != "SELECT lockdate, DATEDIFF(dd, GETDATE(), operdate + lockdate) AS dd FROM user_lock where siteid=007 and (classid=009 or classid=0) and lockuserid=008" || params != nil {
					t.Fatal("F input parsed", source, params)
				}
				return auth.NewWAPCounterDataset(nil), nil
			}}
			p := f.bindAlbumUploadLock(ctx, auth.WAPAlbumUploadPageSteps{IsNumeric: func(v legacy.Text) (bool, error) {
				if !reference {
					t.Fatal("F Numeric called")
				}
				numeric = append(numeric, v.String())
				if len(numeric) == 3 {
					if err := f.WAPCache.SetConnectionHandle(second); err != nil {
						t.Fatal(err)
					}
				}
				return true, nil
			}})
			if len(*events) != 0 || queries != 0 {
				t.Fatal("binding initialized owner")
			}
			if err := f.WAPCache.SetConnectionHandle(second); err != nil {
				t.Fatal(err)
			}
			if reference {
				if err := f.WAPCache.SetConnectionHandle(&albumLockHTTPConnection{f: func(context.Context, legacy.Text, []*auth.WAPReferenceLockUserParameter) (*auth.WAPCounterDataset, error) {
					t.Fatal("captured old handle")
					return nil, nil
				}}); err != nil {
					t.Fatal(err)
				}
			}
			value, err := p.IsLockUser(legacy.TextFromString("007"), legacy.TextFromString("008"), legacy.TextFromString("009"))
			if err != nil || value != -1 || queries != 1 || reference && !slices.Equal(numeric, []string{"007", "008", "009"}) {
				t.Fatal(value, err, queries, numeric)
			}
		})
	}
}

func TestWAPAlbumUploadLockHTTPSupplied(t *testing.T) {
	calls := 0
	p := (LegacyFlow{ReferencePostTemplate: true}).bindAlbumUploadLock(context.Background(), auth.WAPAlbumUploadPageSteps{IsLockUser: func(legacy.Text, legacy.Text, legacy.Text) (int64, error) { calls++; return 17, nil }})
	if value, err := p.IsLockUser(nil, nil, nil); err != nil || value != 17 || calls != 1 {
		t.Fatal("supplied callback replaced", value, err, calls)
	}
}

func TestWAPAlbumUploadLockHTTPDefaultNumericChain(t *testing.T) {
	tool, events := albumUploadSHTTPFixture(t, nil)
	f, err := (LegacyFlow{ReferencePostTemplate: true, Culture: bookReNLSHTTP(t), WAPAlbumUploadReference: tool}).albumUploadReferenceFlow()
	if err != nil || f.WAPCache != tool.cache.Common() || len(*events) != 0 {
		t.Fatal("S selection not lazy/shared", err, *events)
	}
	s := auth.NewWAPAlbumUploadState(legacy.TextFromString("saved"), nil)
	transport := f.bindAlbumUploadTransport(s, nil, auth.WAPHomepageSteps{}, auth.WAPAlbumUploadPageSteps{})
	p := f.bindAlbumUploadLock(context.Background(), transport)
	if p.IsNumeric == nil || len(*events) != 0 {
		t.Fatal("default Numeric not installed lazily", *events)
	}
	queries := 0
	connection := &albumLockHTTPConnection{f: func(_ context.Context, source legacy.Text, params []*auth.WAPReferenceLockUserParameter) (*auth.WAPCounterDataset, error) {
		queries++
		if source.String() != auth.WAPReferenceLockUserCommand || len(params) != 3 || params[0].Value != int64(7) || params[1].Value != int64(9) || params[2].Value != int64(8) {
			t.Fatal(source, params)
		}
		return nil, nil
	}}
	// Setting the saved handle initializes the owner; this case proves default
	// dependency selection, not first activation (covered by the poison cases).
	if err := f.WAPCache.SetConnectionHandle(connection); err != nil {
		t.Fatal(err)
	}
	if value, err := p.IsLockUser(legacy.TextFromString("-1"), legacy.TextFromString("008"), legacy.TextFromString("009")); err != nil || value != -1 || queries != 0 {
		t.Fatal("default S Numeric fell back to F", value, err, queries)
	}
	if value, err := p.IsLockUser(legacy.TextFromString("007"), legacy.TextFromString("008"), legacy.TextFromString("009")); err != nil || value != -1 || queries != 1 {
		t.Fatal("default S chain lost Numeric/query", value, err, queries)
	}
}

func TestWAPAlbumUploadLockHTTPOwnerPoison(t *testing.T) {
	for _, name := range []string{"missing", "poison"} {
		t.Run(name, func(t *testing.T) {
			f := LegacyFlow{ReferencePostTemplate: true}
			marker := errors.New("cctor fault")
			if name == "poison" {
				tool, _ := albumUploadSHTTPFixture(t, marker)
				f.WAPCache = tool.cache.Common()
			}
			p := f.bindAlbumUploadLock(context.Background(), auth.WAPAlbumUploadPageSteps{IsNumeric: func(legacy.Text) (bool, error) { t.Fatal("Numeric bypassed poison"); return false, nil }})
			_, err := p.IsLockUser(nil, nil, nil)
			if name == "missing" && !errors.Is(err, auth.ErrWAPReplyGuardPending) || name == "poison" && !errors.Is(err, marker) {
				t.Fatal(err)
			}
		})
	}
}

func TestWAPAlbumUploadLockHTTPClassifier(t *testing.T) {
	prior := errors.New("prior Pending")
	p := (LegacyFlow{}).bindAlbumUploadLock(context.Background(), auth.WAPAlbumUploadPageSteps{IsPending: func(err error) bool { return errors.Is(err, prior) }})
	for _, err := range []error{prior, auth.ErrWAPReplyGuardPending, fmt.Errorf("wrapped: %w", auth.ErrWAPReplyGuardPending)} {
		if !p.IsPending(err) {
			t.Fatal("Pending lost", err)
		}
	}
	if p.IsPending(errors.New("ordinary")) {
		t.Fatal("ordinary swallowed as Pending")
	}
}
