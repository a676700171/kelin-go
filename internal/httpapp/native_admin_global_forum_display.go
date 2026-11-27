package httpapp

import (
	"kelin-go/internal/render"
)

// The parent passes only capabilities whose actual native handlers are wired.
// Extras zero values retain original positions but keep missing functions open.
func NewNativeAdminGlobalForumDisplayPresenter(extras render.NativeAdminGlobalForumDisplayExtras) NativeAdminGlobalForumPresenter {
	if extras.Delete != nil {
		copy := *extras.Delete
		extras.Delete = &copy
	}
	return func(input NativeAdminGlobalForumPresentation) (string, error) {
		filter := input.Page.Filter
		if input.Controls.Page != input.Page.List.Page || input.Controls.PageSize != filter.PageSize || input.Controls.OrderField != filter.OrderField || input.Controls.OrderType != filter.OrderType {
			return "", render.ErrNativeAdminGlobalForumDisplay
		}
		requestExtras := extras
		requestExtras.LoadTime = input.LoadTime
		if input.DeleteToken != "" {
			requestExtras.Delete = &render.NativeAdminGlobalForumDeleteDisplay{Action: "/admin/forum.html", Token: input.DeleteToken}
		}

		var query *render.NativeAdminGlobalForumQueryDisplay
		if input.Query != nil {
			query = &render.NativeAdminGlobalForumQueryDisplay{SiteID: input.Query.SiteID, ClassID: input.Query.ClassID, Keyword: input.Query.Keyword}
		}
		return render.NativeAdminGlobalForumDisplayPage(render.NativeAdminGlobalForumDisplay{
			SiteID: input.SiteID, ActorID: input.ActorID, Page: input.Page,
			QueryToken: input.QueryToken, ReviewToken: input.ReviewToken,
			Message: input.Message, Extras: requestExtras, Query: query,
		})
	}
}
