package httpapp

import (
	"context"
	"errors"
	"slices"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

// Only these two reads are expected; any other promoted nil store call fails.
type nativeAlbumEditorOptionsTestStore struct {
	NativeMemberAlbumStore
	categories                []*auth.WAPAlbumListSubject
	classes                   []*auth.ClassInfo
	categoryError, classError error
	calls                     []string
	scopes                    []auth.NativeAlbumScope
	users                     []int64
}

func (s *nativeAlbumEditorOptionsTestStore) ReadAlbumCategories(_ context.Context, scope auth.NativeAlbumScope, user int64) ([]*auth.WAPAlbumListSubject, error) {
	s.calls = append(s.calls, "categories")
	s.scopes = append(s.scopes, scope)
	s.users = append(s.users, user)
	return s.categories, s.categoryError
}
func (s *nativeAlbumEditorOptionsTestStore) ReadAlbumClassOptions(_ context.Context, scope auth.NativeAlbumScope) ([]*auth.ClassInfo, error) {
	s.calls = append(s.calls, "classes")
	s.scopes = append(s.scopes, scope)
	return s.classes, s.classError
}

// NOTRUN here: source-only normal tests for the parent's isolated Go run.
func TestNativeAlbumEditorOptionsMoveHTMLDefaultAndOtherKindsUnchanged(t *testing.T) {
	for _, kind := range []frontend.MemberAlbumKind{frontend.MemberAlbumMove, frontend.MemberAlbumEdit, frontend.MemberAlbumUpload} {
		for _, variant := range []string{"HTML", "TEXT"} {
			for _, selected := range []string{"", "0", "7"} {
				t.Run(string(kind)+"/"+variant+"/"+selected, func(t *testing.T) {
					scope := auth.NativeAlbumScope{SiteID: 1000, ActorID: 1001, ClassID: 9}
					store := &nativeAlbumEditorOptionsTestStore{
						categories: []*auth.WAPAlbumListSubject{{ID: 7, Name: legacy.TextFromString("category")}},
						classes:    []*auth.ClassInfo{{ClassID: 9, Name: "system"}},
					}
					service := NativeMemberAlbumService{Store: store}
					classSelected := selected
					if selected == "7" {
						classSelected = "9"
					}
					frame := nativeAlbumFrame{scope: scope, base: frontend.MemberAlbumView{Kind: kind, Variant: variant}}
					categories, classes, err := service.editorOptions(context.Background(), frame, selected, classSelected)
					if err != nil {
						t.Fatal(err)
					}
					label := "0_\u9ed8\u8ba4"
					if kind == frontend.MemberAlbumMove && variant == "HTML" {
						label = "0_\u7cfb\u7edf\u5206\u7c7b\u6240\u6709"
					}
					wantCategories := []frontend.MemberAlbumOption{{Value: "0", Label: label}, {Value: "7", Label: "7_category"}}
					wantClasses := []frontend.MemberAlbumOption{{Value: "0", Label: "0_\u9ed8\u8ba4"}, {Value: "9", Label: "9_system"}}
					if variant == "HTML" {
						wantCategories = append([]frontend.MemberAlbumOption{{Value: selected, Label: selected, Selected: true}}, wantCategories...)
						wantClasses = append([]frontend.MemberAlbumOption{{Value: classSelected, Label: classSelected, Selected: true}}, wantClasses...)
					} else {
						for i := range wantCategories {
							wantCategories[i].Selected = wantCategories[i].Value == selected
						}
						for i := range wantClasses {
							wantClasses[i].Selected = wantClasses[i].Value == classSelected
						}
					}
					if !slices.Equal(categories, wantCategories) || !slices.Equal(classes, wantClasses) {
						t.Fatalf("categories=%+v classes=%+v", categories, classes)
					}
					wantCalls := []string{"categories", "classes"}
					if kind == frontend.MemberAlbumEdit {
						wantCalls = []string{"classes", "categories"}
					}
					if !slices.Equal(store.calls, wantCalls) || !slices.Equal(store.scopes, []auth.NativeAlbumScope{scope, scope}) || !slices.Equal(store.users, []int64{scope.ActorID}) {
						t.Fatal("original read order or scope changed", store.calls, store.scopes, store.users)
					}
				})
			}
		}
	}
}

func TestNativeAlbumEditorOptionsMoveEmptyRowsKeepBlankPrefixAndDefaultZero(t *testing.T) {
	for _, variant := range []string{"HTML", "TEXT"} {
		store := &nativeAlbumEditorOptionsTestStore{}
		service := NativeMemberAlbumService{Store: store}
		frame := nativeAlbumFrame{scope: auth.NativeAlbumScope{SiteID: 1000, ActorID: 1001}, base: frontend.MemberAlbumView{Kind: frontend.MemberAlbumMove, Variant: variant}}
		categories, classes, err := service.editorOptions(context.Background(), frame, "", "")
		if err != nil {
			t.Fatal(err)
		}
		if variant == "HTML" {
			wantCategories := []frontend.MemberAlbumOption{{Value: "", Label: "", Selected: true}, {Value: "0", Label: "0_\u7cfb\u7edf\u5206\u7c7b\u6240\u6709"}}
			wantClasses := []frontend.MemberAlbumOption{{Value: "", Label: "", Selected: true}, {Value: "0", Label: "0_\u9ed8\u8ba4"}}
			if !slices.Equal(categories, wantCategories) || !slices.Equal(classes, wantClasses) {
				t.Fatal("blank first move option/default changed", categories, classes)
			}
		} else if !slices.Equal(categories, []frontend.MemberAlbumOption{{Value: "0", Label: "0_\u9ed8\u8ba4"}}) || !slices.Equal(classes, []frontend.MemberAlbumOption{{Value: "0", Label: "0_\u9ed8\u8ba4"}}) {
			t.Fatal("original TEXT move defaults changed", categories, classes)
		}
	}
}

func TestNativeAlbumEditorOptionsActualReadFailuresRemainFailuresInOriginalOrder(t *testing.T) {
	for _, kind := range []frontend.MemberAlbumKind{frontend.MemberAlbumMove, frontend.MemberAlbumEdit, frontend.MemberAlbumUpload} {
		for _, fail := range []string{"categories", "classes"} {
			t.Run(string(kind)+"/"+fail, func(t *testing.T) {
				cause := errors.New("fixture actual option read failed")
				store := &nativeAlbumEditorOptionsTestStore{}
				if fail == "categories" {
					store.categoryError = cause
				} else {
					store.classError = cause
				}
				service := NativeMemberAlbumService{Store: store}
				frame := nativeAlbumFrame{scope: auth.NativeAlbumScope{SiteID: 1000, ActorID: 1001}, base: frontend.MemberAlbumView{Kind: kind, Variant: "HTML"}}
				categories, classes, err := service.editorOptions(context.Background(), frame, "0", "0")
				if !errors.Is(err, cause) || categories != nil || classes != nil {
					t.Fatal("actual option error became synthetic success", categories, classes, err)
				}
				order := []string{"categories", "classes"}
				if kind == frontend.MemberAlbumEdit {
					order = []string{"classes", "categories"}
				}
				if fail == order[0] {
					order = order[:1]
				}
				if !slices.Equal(store.calls, order) {
					t.Fatal("read failure bypassed the original stopping point", store.calls, order)
				}
			})
		}
	}
}
