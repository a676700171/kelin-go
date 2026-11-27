package restoredassets

import "strings"

// This exception admits one audited original stylesheet, never shop uploads.
func originalShopStyle(entry assetRecord) bool {
	return strings.EqualFold(entry.Path, "shop/css/shoporderlistWEB.css") &&
		entry.Bytes == 19121 &&
		strings.EqualFold(entry.SHA256, "65EF7BDF7FC65B139908669B140BF7F0167B6C049CF0019864B6F531B5287E73") &&
		entry.ContentType == "text/css" &&
		!entry.LayoutImage && !entry.UserAvatar && !entry.AlbumImage
}
