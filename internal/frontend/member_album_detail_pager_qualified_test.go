package frontend

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func memberAlbumDetailQualifiedPager(view MemberAlbumView, target string) *MemberAlbumPager {
	return &MemberAlbumPager{
		Summary: "Original content page 2",
		Links:   []BookListLink{memberAlbumFixtureLink("next", target, map[string]string{"id": view.RecordID, "vpage": "3"})},
		Jump: &MemberAlbumForm{
			Name: "pager", ActionURL: target, Method: "get", SubmitLabel: "Original page jump",
			HiddenFields: []NativeHiddenField{{Name: "siteid", Value: view.SiteID}, {Name: "classid", Value: view.ClassID}, {Name: "id", Value: view.RecordID}, {Name: "lpage", Value: view.OriginalPage}, {Name: "sid", Value: view.SID}},
			Fields:       []MemberAlbumField{{Name: "vpage", Kind: "text", Value: "2"}},
		},
	}
}

func TestMemberAlbumDetailVPagePagerPurposeAndOriginalGuards(t *testing.T) {
	for _, variant := range []string{"HTML", "TEXT"} {
		t.Run(variant, func(t *testing.T) {
			view := memberAlbumFixture(MemberAlbumDetail, variant)
			view.Detail.ContentPager = memberAlbumDetailQualifiedPager(view, MemberAlbumDetailPath)
			before, err := json.Marshal(view)
			if err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer
			if err := RenderMemberAlbum(&output, view); err != nil {
				t.Fatal("original content-page vpage was rejected", err)
			}
			if !strings.Contains(output.String(), `name="vpage"`) || view.Detail.ContentPager.Jump.Fields[0].Value != "2" || view.Detail.ContentPager.Jump.HiddenFields[3].Value != view.OriginalPage {
				t.Fatal("content page or original list-page context was renamed")
			}
			after, err := json.Marshal(view)
			if err != nil || !bytes.Equal(before, after) {
				t.Fatal("render validation mutated the admitted source", err)
			}
		})
	}
	for _, kind := range memberAlbumFixtureKinds {
		if kind == MemberAlbumDetail {
			continue
		}
		t.Run("foreign-kind-"+string(kind), func(t *testing.T) {
			view := memberAlbumFixture(kind, "HTML")
			target, err := MemberAlbumPath(kind)
			if err != nil {
				t.Fatal(err)
			}
			pager := memberAlbumDetailQualifiedPager(view, target)
			pager.Links = nil
			if _, err := memberAlbumPagerPrepare(pager, view, target); err == nil || err.Error() != "album original page jump is invalid" {
				t.Fatal("vpage widened a non-detail page capability", err)
			}
		})
	}
	for _, item := range []struct {
		name   string
		change func(*MemberAlbumPager)
	}{
		{"post", func(p *MemberAlbumPager) { p.Jump.Method = "post" }},
		{"encoding", func(p *MemberAlbumPager) { p.Jump.Encoding = "multipart/form-data" }},
		{"foreign-action", func(p *MemberAlbumPager) { p.Jump.ActionURL = MemberAlbumRepliesPath }},
		{"other-field", func(p *MemberAlbumPager) { p.Jump.Fields[0].Name = "other" }},
		{"hidden-control", func(p *MemberAlbumPager) { p.Jump.Fields[0].Kind = "hidden" }},
		{"two-controls", func(p *MemberAlbumPager) { p.Jump.Fields = append(p.Jump.Fields, p.Jump.Fields[0]) }},
		{"shadow-control", func(p *MemberAlbumPager) {
			p.Jump.HiddenFields = append(p.Jump.HiddenFields, NativeHiddenField{Name: "vpage", Value: "99"})
		}},
		{"duplicate-hidden", func(p *MemberAlbumPager) { p.Jump.HiddenFields = append(p.Jump.HiddenFields, p.Jump.HiddenFields[0]) }},
		{"foreign-sid", func(p *MemberAlbumPager) { p.Jump.HiddenFields[4].Value = "foreign-sid" }},
		{"private-body", func(p *MemberAlbumPager) {
			p.Jump.HiddenFields = append(p.Jump.HiddenFields, NativeHiddenField{Name: "content", Value: "private"})
		}},
	} {
		t.Run(item.name, func(t *testing.T) {
			view := memberAlbumFixture(MemberAlbumDetail, "HTML")
			pager := memberAlbumDetailQualifiedPager(view, MemberAlbumDetailPath)
			view.Detail.ContentPager = pager
			item.change(pager)
			if _, err := memberAlbumPagerPrepare(pager, view, MemberAlbumDetailPath); err == nil {
				t.Fatal("original transport/context guard was swallowed")
			}
		})
	}
	for _, item := range []struct {
		kind   MemberAlbumKind
		target string
	}{{MemberAlbumReplies, MemberAlbumDetailPath}, {MemberAlbumDetail, MemberAlbumRepliesPath}} {
		view := memberAlbumFixture(item.kind, "HTML")
		pager := memberAlbumDetailQualifiedPager(view, item.target)
		pager.Links = nil
		if _, err := memberAlbumPagerPrepare(pager, view, item.target); err == nil || err.Error() != "album original page jump is invalid" {
			t.Fatal("detail kind/path pairing was widened", err)
		}
	}
	t.Run("other-pager-same-detail-kind-and-path", func(t *testing.T) {
		view := memberAlbumFixture(MemberAlbumDetail, "HTML")
		view.Detail.ContentPager = memberAlbumDetailQualifiedPager(view, MemberAlbumDetailPath)
		other := memberAlbumDetailQualifiedPager(view, MemberAlbumDetailPath)
		if _, err := memberAlbumPagerPrepare(other, view, MemberAlbumDetailPath); err == nil || err.Error() != "album original page jump is invalid" {
			t.Fatal("vpage escaped the actual ContentPager purpose", err)
		}
	})
	for _, field := range []string{"page", "lpage"} {
		t.Run("ordinary-"+field, func(t *testing.T) {
			view := memberAlbumFixture(MemberAlbumReplies, "HTML")
			pager := memberAlbumDetailQualifiedPager(view, MemberAlbumRepliesPath)
			pager.Links = nil
			pager.Jump.Fields[0].Name = field
			if field == "lpage" {
				pager.Jump.HiddenFields = append(pager.Jump.HiddenFields[:3], pager.Jump.HiddenFields[4:]...)
			}
			if _, err := memberAlbumPagerPrepare(pager, view, MemberAlbumRepliesPath); err != nil {
				t.Fatal("ordinary list/reply page field was narrowed", err)
			}
		})
	}
}
