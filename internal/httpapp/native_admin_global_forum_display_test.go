package httpapp

import (
	"database/sql"
	"errors"
	"strings"
	"testing"

	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

func nativeGlobalForumPresenterFixture() NativeAdminGlobalForumPresentation {
	var row repository.NativeAdminGlobalForumRow
	row.Cells[0] = sql.NullString{String: "569", Valid: true}
	return NativeAdminGlobalForumPresentation{
		SiteID: 1000, ActorID: 1000, QueryToken: "query", ReviewToken: "review",
		Controls: NativeAdminGlobalForumControlState{Page: 1, PageSize: 15, OrderField: "id", OrderType: 1},
		Page: repository.NativeAdminGlobalForumPage{
			Filter: repository.NativeAdminGlobalForumFilter{Page: 1, PageSize: 15, OrderField: "id", OrderType: 1},
			List:   repository.AdminForumList{Total: 1, Page: 1, PageSize: 15, Pages: 1, Posts: []repository.AdminForumPost{{ID: 569, SiteID: 1000, ClassID: 926, Title: "actual global row"}}},
			Rows:   []repository.NativeAdminGlobalForumRow{row},
		},
	}
}

func TestNativeAdminGlobalForumDisplayPresenterActualEnvelope(t *testing.T) {
	present := NewNativeAdminGlobalForumDisplayPresenter(render.NativeAdminGlobalForumDisplayExtras{})
	input := nativeGlobalForumPresenterFixture()
	input.Message = "actual batch receipt"
	body, err := present(input)
	if err != nil || !strings.Contains(body, "actual global row") || !strings.Contains(body, "actual batch receipt") || !strings.Contains(body, `data-review-token="review"`) {
		t.Fatal("actual global envelope was not presented", err)
	}
}

func TestNativeAdminGlobalForumDisplayPresenterRejectsControlDrift(t *testing.T) {
	for _, mutate := range []func(*NativeAdminGlobalForumPresentation){
		func(p *NativeAdminGlobalForumPresentation) { p.Controls.Page = 2 },
		func(p *NativeAdminGlobalForumPresentation) { p.Controls.PageSize = 25 },
		func(p *NativeAdminGlobalForumPresentation) { p.Controls.OrderField = "book_title" },
		func(p *NativeAdminGlobalForumPresentation) { p.Controls.OrderType = 0 },
	} {
		input := nativeGlobalForumPresenterFixture()
		mutate(&input)
		body, err := NewNativeAdminGlobalForumDisplayPresenter(render.NativeAdminGlobalForumDisplayExtras{})(input)
		if body != "" || !errors.Is(err, render.ErrNativeAdminGlobalForumDisplay) {
			t.Fatal("control drift became a ready page")
		}
	}
}

func TestNativeAdminGlobalForumDisplayPresenterNoReviewInference(t *testing.T) {
	input := nativeGlobalForumPresenterFixture()
	input.ReviewToken = ""
	body, err := NewNativeAdminGlobalForumDisplayPresenter(render.NativeAdminGlobalForumDisplayExtras{})(input)
	if err != nil || !strings.Contains(body, `data-pending="review"`) {
		t.Fatal("actor/site inferred a write capability", err)
	}
}

func TestNativeAdminGlobalForumDisplayPresenterPinsDeleteCapability(t *testing.T) {
	delete := &render.NativeAdminGlobalForumDeleteDisplay{Action: "/admin/forum-delete.html", Token: "approved-delete"}
	present := NewNativeAdminGlobalForumDisplayPresenter(render.NativeAdminGlobalForumDisplayExtras{Delete: delete})
	delete.Token = "changed-outside"
	body, err := present(nativeGlobalForumPresenterFixture())
	if err != nil || !strings.Contains(body, `data-delete-token="approved-delete"`) || strings.Contains(body, "changed-outside") {
		t.Fatal("external delete capability mutation changed the presenter", err)
	}
}
