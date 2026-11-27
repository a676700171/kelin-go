package httpapp

import (
	"context"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type linkAddFGuardOwner struct {
	t     *testing.T
	calls int
	ctx   context.Context
}

func (o *linkAddFGuardOwner) QueryCodeWEB(context.Context, legacy.Text) (*auth.WAPTitleDataset, error) {
	o.t.Fatal("F lock lookup entered the unrelated title adapter")
	return nil, auth.ErrWAPLinkPending
}

func (o *linkAddFGuardOwner) QueryWAPReplyGuard(ctx context.Context, command int32, source legacy.Text) (*auth.WAPCounterDataset, error) {
	o.calls++
	want := "SELECT lockdate, DATEDIFF(dd, GETDATE(), operdate + lockdate) AS dd FROM user_lock where siteid=-001000 and (classid=-002 or classid=0) and lockuserid=+0001000"
	if ctx != o.ctx || command != 1 || source.String() != want {
		o.t.Fatal("F Add lock call normalized its raw fields or selected S parameters", source, command)
	}
	return auth.NewWAPCounterDataset(nil), nil
}

func TestWAPLinkAddFGuardBindingIncrement(t *testing.T) {
	reads := 0
	cache := linkReturnBindingCache(&reads)
	if err := cache.Ensure(); err != nil {
		t.Fatal(err)
	}
	ctx := context.WithValue(context.Background(), struct{}{}, "F-add-request")
	owner := &linkAddFGuardOwner{t: t, ctx: ctx}
	if err := cache.SetConnectionHandle(owner); err != nil {
		t.Fatal(err)
	}
	for _, reference := range []bool{false, true} {
		f := LegacyFlow{WAPCache: cache, ReferencePostTemplate: reference}
		p := f.linkAddPageSteps(ctx, nil, nil, auth.WAPHomepageSteps{}, nil)
		x := legacy.TextFromString
		if result, err := p.IsLockUser(x("-001000"), x("+0001000"), x("-002")); err != nil || result != -1 {
			t.Fatal("presentation mode changed the F helper", reference, result, err)
		}
	}
	if owner.calls != 2 {
		t.Fatal("F lock query was gated before its saved owner", owner.calls)
	}
}
