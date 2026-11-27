package httpapp

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/repository"
)

type nativeWebScopedAdapterSource struct {
	request                              NativeAdminForumWebContentScopedCommandRequest
	batch                                NativeAdminForumWebContentScopedCommandAdmission
	item                                 NativeAdminForumWebContentScopedCommandAdmission
	seen                                 NativeAdminForumWebContentScopedCommandAdmission
	batchCalls, itemCalls, revalidations int
	batchError, itemError, validateError error
}

func (s *nativeWebScopedAdapterSource) AuthorizeNativeAdminForumWebContentCommandBatch(_ context.Context, r NativeAdminForumWebContentScopedCommandRequest) (NativeAdminForumWebContentScopedCommandAdmission, error) {
	s.batchCalls++
	s.request = r
	return s.batch, s.batchError
}
func (s *nativeWebScopedAdapterSource) AuthorizeNativeAdminForumWebContentCommandItem(_ context.Context, index int, id, value int64) (NativeAdminForumWebContentScopedCommandAdmission, error) {
	s.itemCalls++
	if index != s.item.Index || id != s.item.PostID || value != s.item.Value {
		return NativeAdminForumWebContentScopedCommandAdmission{}, errors.New("wrong item mapping")
	}
	return s.item, s.itemError
}
func (s *nativeWebScopedAdapterSource) RevalidateNativeAdminForumWebContentCommand(_ context.Context, a NativeAdminForumWebContentScopedCommandAdmission) error {
	s.revalidations++
	s.seen = a
	return s.validateError
}

func nativeWebScopedAdapterFixture() (*nativeAdminForumWebScopedAuthorizerAdapter, *nativeWebScopedAdapterSource, auth.NativeAdminForumWebScopedCommandRequest) {
	r := NativeAdminForumWebContentScopedCommandRequest{Command: "mytopic", Selection: "71,71", Value: 0}
	item := NativeAdminForumWebContentScopedCommandAdmission{SiteID: 7, ActorID: 8, ActorSiteID: 9, OwnerID: 7, Role: "00", Command: r.Command, Value: r.Value, Index: 0, PostID: 71}
	batch := item
	batch.Index, batch.PostID = -1, 0
	source := &nativeWebScopedAdapterSource{batch: batch, item: item}
	return &nativeAdminForumWebScopedAuthorizerAdapter{source: source, request: r}, source, auth.NativeAdminForumWebScopedCommandRequest{Command: r.Command, Selection: r.Selection, Value: r.Value}
}

func TestNativeAdminForumWebScopedAdapterMapsExactRequestAnd00ActorSite(t *testing.T) {
	a, s, r := nativeWebScopedAdapterFixture()
	out, err := a.AuthorizeNativeAdminForumWebScopedCommandBatch(context.Background(), r)
	if err != nil || out != nativeAdminForumWebScopedAdmission(s.batch) || s.request != a.request || out.ActorSiteID != 9 || out.SiteID != 7 {
		t.Fatal(out, err)
	}
}

func TestNativeAdminForumWebScopedAdapterDoesNotReuseOtherRequest(t *testing.T) {
	a, s, r := nativeWebScopedAdapterFixture()
	for _, mutate := range []func(*auth.NativeAdminForumWebScopedCommandRequest){func(r *auth.NativeAdminForumWebScopedCommandRequest) { r.Command = "top" }, func(r *auth.NativeAdminForumWebScopedCommandRequest) { r.Selection = "71" }, func(r *auth.NativeAdminForumWebScopedCommandRequest) { r.Value = 9 }} {
		wrong := r
		mutate(&wrong)
		if _, err := a.AuthorizeNativeAdminForumWebScopedCommandBatch(context.Background(), wrong); err == nil {
			t.Fatal("different request reused authority")
		}
	}
	if s.batchCalls != 0 {
		t.Fatal("foreign request reached principal", s.batchCalls)
	}
}

func TestNativeAdminForumWebScopedAdapterMapsFreshItemAndRevalidation(t *testing.T) {
	a, s, _ := nativeWebScopedAdapterFixture()
	item, err := a.AuthorizeNativeAdminForumWebScopedCommandItem(context.Background(), 0, 71, 0)
	if err != nil || item != nativeAdminForumWebScopedAdmission(s.item) {
		t.Fatal(item, err)
	}
	if err := a.RevalidateNativeAdminForumWebScopedCommand(context.Background(), item); err != nil || s.seen != s.item || s.itemCalls != 1 || s.revalidations != 1 {
		t.Fatal(s, err)
	}
}

func TestNativeAdminForumWebScopedAdapterPropagatesFreshSourceErrors(t *testing.T) {
	a, s, r := nativeWebScopedAdapterFixture()
	injected := errors.New("fresh principal failed")
	s.batchError, s.itemError, s.validateError = injected, injected, injected
	if _, err := a.AuthorizeNativeAdminForumWebScopedCommandBatch(context.Background(), r); !errors.Is(err, injected) {
		t.Fatal(err)
	}
	if _, err := a.AuthorizeNativeAdminForumWebScopedCommandItem(context.Background(), 0, 71, 0); !errors.Is(err, injected) {
		t.Fatal(err)
	}
	if err := a.RevalidateNativeAdminForumWebScopedCommand(context.Background(), nativeAdminForumWebScopedAdmission(s.item)); !errors.Is(err, injected) {
		t.Fatal(err)
	}
}

func TestNativeAdminForumWebScopedAdapterAllAdmissionFieldsAreLossless(t *testing.T) {
	a, s, _ := nativeWebScopedAdapterFixture()
	for _, role := range []string{"00", "01", "03", "04"} {
		s.item.Role = role
		s.item.Index = 2
		s.item.PostID = 9223372036854775807
		s.item.Value = 9223372036854775807
		s.item.Command = "myitem"
		out, err := a.AuthorizeNativeAdminForumWebScopedCommandItem(context.Background(), s.item.Index, s.item.PostID, s.item.Value)
		if err != nil {
			t.Fatal(err)
		}
		if err := a.RevalidateNativeAdminForumWebScopedCommand(context.Background(), out); err != nil || !reflect.DeepEqual(s.seen, s.item) {
			t.Fatal(out, s.seen, err)
		}
	}
}

func TestNativeAdminForumWebScopedAdapterRejectsNilTypedNilAndInvalidPools(t *testing.T) {
	if a, err := NewNativeAdminForumWebScopedCommandAdapter(nil, repository.NativeAdminDirectPool{}); err == nil || a != nil {
		t.Fatal("nil store admitted")
	}
	if a, err := NewNativeAdminForumWebScopedCommandAdapter(&repository.NativeAdminForumWebScopedCommandRepository{}, repository.NativeAdminDirectPool{}); err == nil || a != nil {
		t.Fatal("unqualified store admitted")
	}
	var a *NativeAdminForumWebScopedCommandAdapter
	if a.NativeAdminForumWebContentCommandPool() != (repository.NativeAdminDirectPool{}) {
		t.Fatal("nil pool")
	}
	source := &nativeWebScopedAdapterSource{}
	if _, err := a.ApplyNativeAdminForumWebContentCommand(context.Background(), NativeAdminForumWebContentScopedCommandRequest{Command: "top", Value: 1, Selection: "71"}, source); err == nil {
		t.Fatal("nil adapter")
	}
	var nilSource *nativeWebScopedAdapterSource
	bound := &nativeAdminForumWebScopedAuthorizerAdapter{source: nilSource}
	if _, err := bound.AuthorizeNativeAdminForumWebScopedCommandItem(context.Background(), 0, 71, 1); err == nil {
		t.Fatal("typed nil authorizer")
	}
	if err := bound.RevalidateNativeAdminForumWebScopedCommand(context.Background(), auth.NativeAdminForumWebScopedCommandAdmission{}); err == nil {
		t.Fatal("typed nil revalidator")
	}
}

func TestNativeAdminForumWebScopedAdapterCannotTurnEmptySelectionIntoWriteOrRefresh(t *testing.T) {
	a := &NativeAdminForumWebScopedCommandAdapter{repository: &repository.NativeAdminForumWebScopedCommandRepository{}}
	source := &nativeWebScopedAdapterSource{}
	out, err := a.ApplyNativeAdminForumWebContentCommand(context.Background(), NativeAdminForumWebContentScopedCommandRequest{Command: "top", Value: 1}, source)
	if err != nil || out.Complete || out.Refreshes != 0 || len(out.Entries) != 0 || source.batchCalls != 0 || source.itemCalls != 0 || source.revalidations != 0 {
		t.Fatal(out, source, err)
	}
	if !nativeAdminForumWebContentCommandReceipt(NativeAdminForumWebContentScopedCommandRequest{Command: "top", Value: 1}, out) {
		t.Fatal("content seam empty contract drift")
	}
}

func TestNativeAdminForumWebScopedAdapterNonemptyCannotFakeCommandQualification(t *testing.T) {
	a := &NativeAdminForumWebScopedCommandAdapter{repository: &repository.NativeAdminForumWebScopedCommandRepository{}}
	_, s, _ := nativeWebScopedAdapterFixture()
	s.batch.Command, s.batch.Value = "top", 1
	out, err := a.ApplyNativeAdminForumWebContentCommand(context.Background(), NativeAdminForumWebContentScopedCommandRequest{Command: "top", Value: 1, Selection: "71"}, s)
	if err == nil || out.Complete || out.Refreshes != 0 || len(out.Entries) != 0 || s.batchCalls != 1 || s.itemCalls != 0 {
		t.Fatal(out, s, err)
	}
}
