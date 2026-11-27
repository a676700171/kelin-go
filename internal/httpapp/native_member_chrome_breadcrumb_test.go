package httpapp

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/auth"
)

func TestNativeMemberChromeBreadcrumbsRejectInvalidParentRows(t *testing.T) {
	for _, tc := range []struct {
		name string
		row  *auth.ClassInfo
	}{
		{"cross-site", &auth.ClassInfo{UserID: 38, ClassID: 8, Name: "parent"}},
		{"wrong-returned-class", &auth.ClassInfo{UserID: 37, ClassID: 7, Name: "parent"}},
		{"blank-label", &auth.ClassInfo{UserID: 37, ClassID: 8}},
		{"cycle", &auth.ClassInfo{UserID: 37, ClassID: 8, ParentID: 9, Name: "parent"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, _, wml, req := nativeChromeTestSource(t)
			wml.blocks[267] += "[nv]"
			req.Class = &auth.ClassInfo{UserID: 37, ClassID: 9, ParentID: 8, Name: "selected"}
			req.Page.ClassID = "9"
			s.Classes = &nativeChromeTestClasses{rows: map[int64]*auth.ClassInfo{8: tc.row, 9: req.Class}}
			plan, err := s.ReadNativeMemberChrome(context.Background(), req)
			if !errors.Is(err, ErrNativeMemberPageSource) || !reflect.DeepEqual(plan, NativeMemberChromePlan{}) {
				t.Fatal("invalid parent produced a partial chrome plan", plan, err)
			}
		})
	}
}

func TestNativeMemberChromeBreadcrumbsKeepFourParentBoundaryAndLanguage(t *testing.T) {
	s, _, wml, req := nativeChromeTestSource(t)
	wml.blocks[267] += "[nv]"
	req.Page.ClassID, req.Page.Lang = "9", "2"
	req.Class = &auth.ClassInfo{UserID: 37, ClassID: 9, ParentID: 8, Name: "selected"}
	classes := &nativeChromeTestClasses{rows: map[int64]*auth.ClassInfo{}}
	for id := int64(4); id <= 8; id++ {
		classes.rows[id] = &auth.ClassInfo{UserID: 37, ClassID: id, ParentID: id - 1, Name: "parent"}
	}
	s.Classes = classes
	plan, err := s.ReadNativeMemberChrome(context.Background(), req)
	if err != nil || len(plan.Breadcrumbs) != 6 || plan.Breadcrumbs[0].Label != "Index" ||
		!reflect.DeepEqual(classes.calls, []nativeChromeTestClassCall{{37, 8}, {37, 7}, {37, 6}, {37, 5}}) {
		t.Fatal("original four-parent bound or language changed", plan, classes.calls, err)
	}
}
