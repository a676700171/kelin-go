package frontend

// Keep shared deep-copy ownership while preserving the original null/empty
// display shape. These wrappers are Horse-local; shared clone APIs are unchanged.
func horseCloneContent(source *HomepageContent) *HomepageContent {
	owned := CloneHomepageContent(source)
	if source == nil {
		return owned
	}
	if source.Values == nil {
		owned.Values = nil
	}
	if source.Lists == nil {
		owned.Lists = nil
	} else {
		for key, items := range source.Lists {
			owned.Lists[key] = horseKeepSliceShape(items, owned.Lists[key])
		}
	}
	return owned
}

func horseKeepSliceShape[T any](source, owned []T) []T {
	if source == nil {
		return nil
	}
	if len(source) == 0 {
		return make([]T, 0)
	}
	return owned
}

func horseClonePageContext(source PageContext) PageContext {
	owned := ClonePageContext(source)
	owned.Stylesheets = horseKeepSliceShape(source.Stylesheets, owned.Stylesheets)
	owned.InlineCSS = horseKeepSliceShape(source.InlineCSS, owned.InlineCSS)
	owned.Breadcrumbs = horseKeepSliceShape(source.Breadcrumbs, owned.Breadcrumbs)
	if source.Header != nil {
		owned.Header.Menu = horseKeepSliceShape(source.Header.Menu, owned.Header.Menu)
		owned.Header.ThirdParty = horseKeepSliceShape(source.Header.ThirdParty, owned.Header.ThirdParty)
		if source.Header.Member != nil {
			owned.Header.Member.QuickLinks = horseKeepSliceShape(source.Header.Member.QuickLinks, owned.Header.Member.QuickLinks)
			for _, content := range [][2]*MyFileDisplayContent{
				{source.Header.Member.Nickname, owned.Header.Member.Nickname},
				{source.Header.Member.UI0, owned.Header.Member.UI0},
				{source.Header.Member.UI2, owned.Header.Member.UI2},
			} {
				if content[0] != nil {
					content[1].Parts = horseKeepSliceShape(content[0].Parts, content[1].Parts)
				}
			}
		}
	}
	if source.Footer != nil {
		owned.Footer.PartnerTools = horseKeepSliceShape(source.Footer.PartnerTools, owned.Footer.PartnerTools)
		owned.Footer.Partners = horseKeepSliceShape(source.Footer.Partners, owned.Footer.Partners)
		owned.Footer.Links = horseKeepSliceShape(source.Footer.Links, owned.Footer.Links)
		owned.Footer.Copyright = horseKeepSliceShape(source.Footer.Copyright, owned.Footer.Copyright)
	}
	return owned
}
