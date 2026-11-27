package repository

import "slices"

// Global and scoped producers share the current raw view, not their WHERE,
// search language, original sort set or authority.
type NativeAdminForumWebContentFilter struct {
	Global                          bool
	ScopeSiteID                     int64
	Check, ClassID, SiteID, TopicID *int64
	Keyword                         string
	SearchEvent                     bool
	OrderField                      string
	OrderType, Page, PageSize       int
}

type NativeAdminForumWebContentPage struct {
	Filter NativeAdminForumWebContentFilter
	List   AdminForumList
	Rows   []NativeAdminGlobalForumRow
}

type NativeAdminForumWebContentOption struct{ Value, Text string }

type NativeAdminForumWebContentChoices struct {
	Classes, Topics []NativeAdminForumWebContentOption
}

func CloneNativeAdminForumWebContentFilter(f NativeAdminForumWebContentFilter) NativeAdminForumWebContentFilter {
	for _, target := range []**int64{&f.Check, &f.ClassID, &f.SiteID, &f.TopicID} {
		if *target != nil {
			value := **target
			*target = &value
		}
	}
	return f
}

func CloneNativeAdminForumWebContentPage(p NativeAdminForumWebContentPage) NativeAdminForumWebContentPage {
	p.Filter = CloneNativeAdminForumWebContentFilter(p.Filter)
	p.List.Posts, p.Rows = slices.Clone(p.List.Posts), slices.Clone(p.Rows)
	return p
}

func CloneNativeAdminForumWebContentChoices(c NativeAdminForumWebContentChoices) NativeAdminForumWebContentChoices {
	c.Classes, c.Topics = slices.Clone(c.Classes), slices.Clone(c.Topics)
	return c
}
