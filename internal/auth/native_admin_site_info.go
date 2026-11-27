package auth

import (
	"errors"
	"slices"

	"kelin-go/internal/legacy"
)

var ErrNativeAdminSiteInfoRequired = errors.New("required site information field is empty")
var ErrNativeAdminSiteInfoInput = errors.New("invalid native site information input")

// Input fields have already passed the existing native operation normalizer.
// Order is the original visible form, not the SQL assignment order.
type NativeAdminSiteInfoInput struct {
	Fields [12]legacy.Text
}

func NativeAdminSiteInfoFieldNames() [12]string {
	return [12]string{"sitename", "sitemoneyname", "MaxPerPage_Default", "MaxPerPage_Content", "MaxFileSize", "UpFileType", "charfilter", "UAFilter", "IPFilter", "MailServer", "MailServerPassWord", "sitetype"}
}

// Reuses the witnessed submit shape without invoking a Page, connection mapper,
// authorization hook, or old runtime. SQL numeric conversion remains in the DAL.
func NormalizeNativeAdminSiteInfo(siteID legacy.Text, input NativeAdminSiteInfoInput) ([]*WAPBaseSiteModifyWMLInfoParameter, error) {
	if siteID == nil || !slices.Equal(siteID, legacy.TextFromString(siteID.String())) {
		return nil, ErrNativeAdminSiteInfoInput
	}
	fields := input.Fields
	for i, value := range fields {
		if value == nil || !slices.Equal(value, legacy.TextFromString(value.String())) {
			return nil, ErrNativeAdminSiteInfoInput
		}
		fields[i] = slices.Clone(value)
	}
	// Latest Info Page_Load removes these four characters after ToHtm;
	// this is distinct from the global input-filter pattern cleanup.
	fields[6] = fields[6].Replace("[", "").Replace("]", "").Replace(".", "").Replace("+", "")
	if len(fields[0]) > 50 {
		fields[0] = slices.Clone(fields[0][:50])
	}
	if len(fields[9]) > 4000 {
		fields[9] = slices.Clone(fields[9][:4000])
	}
	for _, i := range []int{0, 1, 2, 3, 4} {
		if len(fields[i].Trim()) == 0 {
			return nil, ErrNativeAdminSiteInfoRequired
		}
	}
	ua := append(slices.Clone(fields[7]), '_')
	ua = append(ua, fields[8]...)
	values := []legacy.Text{fields[0], fields[2], fields[3], fields[4], fields[5], fields[6], ua, fields[9], fields[10], fields[1], fields[11], siteID}
	names := []string{"sitename", "MaxPerPage_Default", "MaxPerPage_Content", "MaxFileSize", "UpFileType", "CharFilter", "UAFilter", "MailServer", "MailServerPassWord", "sitemoneyname", "sitetype", "siteid"}
	parameters := make([]*WAPBaseSiteModifyWMLInfoParameter, len(names))
	for i, name := range names {
		parameters[i] = &WAPBaseSiteModifyWMLInfoParameter{Name: legacy.TextFromString("@" + name), Value: slices.Clone(values[i])}
	}
	return parameters, nil
}
