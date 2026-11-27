package httpapp

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"

	"kelin-go/internal/frontend"
)

// Install in place of the old editor service, not as a second list registrar.
// Device requests reach the real UA list executor; other editors stay with
// their original owner. Selection/unset still belong to the separate view.
type NativeMemberUADeviceAdapter struct {
	Service  NativeMemberUAService
	Upstream frontend.MemberProfileEditorPageService
	Report   func(*NativeMemberUAOperationError)
}

var _ frontend.MemberProfileEditorPageService = NativeMemberUADeviceAdapter{}

func (a NativeMemberUADeviceAdapter) LoadMemberProfileEditorPage(ctx context.Context, r *http.Request, kind frontend.MemberProfileEditorKind) (frontend.MemberProfileEditorResult, error) {
	if kind != frontend.MemberEditorDevice {
		if nativeMemberLoginMissing(a.Upstream) {
			return frontend.MemberProfileEditorResult{}, ErrNativeMemberProfilePage
		}
		return a.Upstream.LoadMemberProfileEditorPage(ctx, r, kind)
	}
	source, err := a.Service.LoadNativeMemberUAList(ctx, r)
	if err != nil {
		return frontend.MemberProfileEditorResult{}, err
	}
	return a.project(source)
}

func (a NativeMemberUADeviceAdapter) link(source NativeMemberUAResult, key, label, path string, params map[string]string) frontend.BookListLink {
	link := NativeMemberUAFrontendAdapter{Service: a.Service}.boundLink(source, key, path, params)
	link.Label = label
	return link
}

func (a NativeMemberUADeviceAdapter) project(source NativeMemberUAResult) (frontend.MemberProfileEditorResult, error) {
	fail := func(cause error) (frontend.MemberProfileEditorResult, error) {
		return frontend.MemberProfileEditorResult{}, nativeMemberUAFrontendError(source, cause)
	}
	if source.Kind != "list" || source.RedirectURL != "" {
		return fail(errors.New("native UA device adapter requires an actual list result"))
	}
	if err := nativeMemberLoginCookies(source.SetCookies); err != nil {
		return fail(err)
	}
	view := frontend.MemberProfileEditorView{PageContext: frontend.ClonePageContext(source.Page), Kind: frontend.MemberEditorDevice, Variant: frontend.MemberProfileViewHTML, CustomLayout: source.CustomLayout, Directory: a.link(source, "directory", "directory", frontend.MemberProfileDirectoryPath, nil)}
	if source.TextTail != nil {
		view.Variant = frontend.MemberProfileViewText
		tail := *source.TextTail
		tail.Parts = slices.Clone(source.TextTail.Parts)
		view.TextTail = &tail
	}
	status := source.Status
	pending := source.PendingReason
	switch source.Outcome {
	case "DENIED":
		if status != http.StatusForbidden && status != http.StatusUnauthorized {
			return fail(errors.New("native UA list denied status differs"))
		}
		view.Outcome = frontend.MemberEditorDenied
	case "PENDING":
		if pending == "" {
			pending = "native UA list has not reached a source display outcome"
		}
	case "READY_SOURCE":
		if status != http.StatusOK {
			return fail(errors.New("native UA list ready status differs"))
		}
		data, err := a.data(source)
		if err != nil {
			return fail(err)
		}
		view.Outcome, view.Device = frontend.MemberEditorForm, data
	default:
		return fail(errors.New("native UA list outcome is unknown"))
	}
	if pending != "" || view.Outcome == frontend.MemberEditorDenied {
		view.Device, view.CustomLayout, view.TextTail = nil, nil, nil
		view.Variant = frontend.MemberProfileViewHTML
		if view.Outcome != frontend.MemberEditorDenied {
			view.Outcome, status = frontend.MemberEditorPending, http.StatusServiceUnavailable
		}
	}
	if err := frontend.ValidateMemberProfileEditorView(view); err != nil {
		return fail(err)
	}
	if pending != "" && a.Report != nil {
		a.Report(nativeMemberUAFrontendError(source, errors.New(pending)))
	}
	return frontend.MemberProfileEditorResult{Status: status, View: view, SetCookies: slices.Clone(source.SetCookies)}, nil
}

func (a NativeMemberUADeviceAdapter) data(source NativeMemberUAResult) (*frontend.MemberProfileDeviceData, error) {
	if source.Unset == nil {
		return nil, errors.New("native UA list lacks source unset control")
	}
	home, ok := nativeMemberUAFrontendAction(source, "home")
	if !ok {
		return nil, errors.New("native UA list home is absent or ambiguous")
	}
	back, ok := nativeMemberUAFrontendAction(source, "source")
	if !ok || back.URL != source.BackURL {
		return nil, errors.New("native UA list source return is absent or changed")
	}
	add, ok := nativeMemberUAFrontendAction(source, "add")
	if !ok {
		return nil, errors.New("native UA list add control is absent or ambiguous")
	}
	current := source.CurrentMobile
	data := &frontend.MemberProfileDeviceData{Type: source.Type, CurrentContent: &current, Detected: source.AutoMobile, Unset: *source.Unset, Add: add, Return: back, Home: home,
		Search: frontend.MemberProfileDeviceSearch{ActionURL: NativeMemberUAListPath, Key: source.Key, BackURL: source.BackURL, PagerVersion: source.PageVersion, PagerPageSize: source.PageSize, PagerCurrentPage: source.CurrentPage, HiddenFields: []frontend.NativeHiddenField{{Name: "action", Value: "class"}, {Name: "siteid", Value: source.Page.SiteID}, {Name: "classid", Value: source.Page.ClassID}, {Name: "totype", Value: "0"}, {Name: "backurl", Value: source.BackURL}, {Name: "sid", Value: source.Page.SID}}, PagerFields: []frontend.NativeHiddenField{
			{Name: "action", Value: "class"}, {Name: "totype", Value: "0"}, {Name: "siteid", Value: source.Page.SiteID}, {Name: "classid", Value: source.Page.ClassID},
			{Name: "key", Value: source.Filter.Key.String()}, {Name: "backurl", Value: source.BackURL}, {Name: "getTotal", Value: strconv.FormatInt(source.Total, 10)},
			{Name: "tonamecn", Value: source.Filter.NameCN.String()}, {Name: "tonameen", Value: source.Filter.NameEN.String()}, {Name: "towidthpx", Value: source.Filter.Width.String()},
			{Name: "toheightpx", Value: source.Filter.Height.String()}, {Name: "toosystem", Value: source.Filter.OSystem.String()},
		}},
	}
	if source.Type == "0" {
		if source.TopPager == nil || source.BottomPager == nil {
			return nil, errors.New("native UA source list lacks actual top or bottom pager")
		}
		data.TopPager = &frontend.BookViewContent{HTML: source.TopPager.String()}
		data.BottomPager = &frontend.BookViewContent{HTML: source.BottomPager.String()}
	}
	for _, typ := range []string{"4", "3", "1", "2", "0"} {
		params := map[string]string{"totype": typ, "backurl": source.BackURL}
		if source.TextTail != nil && typ == "1" {
			params["sid"] = source.Page.SID
		}
		data.Tabs = append(data.Tabs, frontend.MemberProfileDeviceTab{Type: typ, Link: a.link(source, "type-"+typ, "type-"+typ, NativeMemberUAListPath, params)})
	}
	if source.Type == "4" {
		if len(source.Fast) != 5 || len(source.FastExtras) != 8 {
			return nil, errors.New("native UA quick mode lacks actual fast groups/extras")
		}
		for i, group := range source.Fast {
			block := frontend.MemberProfileDeviceFastGroup{Brand: a.link(source, "brand-"+strconv.Itoa(i), group.NameCN, NativeMemberUAListPath, map[string]string{"totype": "0", "tonamecn": group.NameCN, "tonameen": group.NameEN, "backurl": source.BackURL})}
			for _, model := range group.Rows {
				if model.ID <= 0 {
					return nil, errors.New("native UA quick row lacks actual model identity")
				}
				block.Models = append(block.Models, a.link(source, "model-"+strconv.FormatInt(model.ID, 10), model.Mode.String(), NativeMemberUAViewPath, map[string]string{"id": strconv.FormatInt(model.ID, 10), "key": source.Key, "backurl": source.BackURL}))
			}
			data.FastGroups = append(data.FastGroups, block)
		}
		data.OtherBrands = make([][]frontend.BookListLink, 2)
		for i, brand := range source.FastExtras {
			data.OtherBrands[i/4] = append(data.OtherBrands[i/4], a.link(source, "other-brand-"+strconv.Itoa(i), brand[0], NativeMemberUAListPath, map[string]string{"totype": "0", "tonamecn": brand[0], "tonameen": brand[1], "backurl": source.BackURL}))
		}
		more := a.link(source, "more-brands", "more-brands", NativeMemberUAListPath, map[string]string{"totype": "1", "backurl": source.BackURL})
		data.MoreBrands = &more
		return data, nil
	}
	if source.Type != "0" && source.Type != "1" && source.Type != "2" && source.Type != "3" {
		return nil, errors.New("native UA grouping is not admitted by the device adapter")
	}
	if source.Type == "2" && len(source.ScreenMarkers) != len(source.Rows) {
		return nil, errors.New("native UA screen-heading witness differs from reached rows")
	}
	data.NoRecords = source.Rows == nil
	for i, row := range source.Rows {
		params := map[string]string{"totype": "0", "backurl": source.BackURL}
		count := "(" + strconv.FormatInt(row.ID, 10) + ")"
		label := row.NameCN.String() + count
		heading := ""
		switch source.Type {
		case "1":
			params["tonamecn"], params["tonameen"] = row.NameCN.String(), row.NameEN.String()
			label = row.NameCN.String() + "." + row.NameEN.String() + count
		case "2":
			params["towidthpx"], params["toheightpx"] = row.NameCN.String(), row.NameEN.String()
			label = row.NameCN.String() + "x" + row.NameEN.String() + count
			if source.ScreenMarkers[i] == 1 {
				heading = "\u3010\u7ad6\u5c4f\u5206\u8fa8\u7387\u9009\u62e9\u3011"
			} else if source.ScreenMarkers[i] == 2 {
				heading = "\u3010\u6a2a\u5c4f\u5206\u8fa8\u7387\u9009\u62e9\u3011"
			} else if source.ScreenMarkers[i] != 0 {
				return nil, errors.New("native UA screen row mixes unsupported source headings")
			}
		case "3":
			params["toosystem"] = row.NameCN.String()
		}
		link := a.link(source, "group-"+strconv.Itoa(i), label, NativeMemberUAListPath, params)
		if source.Type == "0" {
			link = a.link(source, "model-"+strconv.FormatInt(row.ID, 10), label, NativeMemberUAViewPath,
				map[string]string{"id": strconv.FormatInt(row.ID, 10), "key": source.Key, "backurl": source.BackURL})
			label = row.NameCN.String()
			if source.Page.Lang == "2" {
				label = row.NameEN.String()
			}
			link.Label = label + " " + row.Mode.String() + "(" + strconv.FormatInt(row.WidthPX, 10) + "\u00d7" + strconv.FormatInt(row.HeightPX, 10) + ")"
		}
		data.Rows = append(data.Rows, frontend.MemberProfileDeviceRow{Index: int(source.Index + int64(i) + 1), Link: link, Heading: heading})
	}
	return data, nil
}

// The upstream directory originally leaves device unbound. Bind only its
// actual device slot after the parent installs this batch's replacement
// editor registrar. All admission, details and errors stay upstream-owned.
type NativeMemberUAProfileDirectoryAdapter struct {
	Source       NativeMemberProfileService
	DeviceRoutes map[string]bool
}

var _ frontend.MemberProfilePageService = NativeMemberUAProfileDirectoryAdapter{}

func (a NativeMemberUAProfileDirectoryAdapter) LoadMemberProfileDirectory(ctx context.Context, r *http.Request) (frontend.MemberProfileDirectoryResult, error) {
	out, err := a.Source.LoadMemberProfileDirectory(ctx, r)
	if err != nil || out.RedirectURL != "" || out.View.Outcome != frontend.MemberProfileForm || !a.DeviceRoutes[NativeMemberUAListPath] {
		return out, err
	}
	items := slices.Clone(out.View.Items)
	count := 0
	for i, item := range items {
		if item.Key != "device" {
			continue
		}
		count++
		items[i] = nativeMemberProfileLink(out.View.PageContext, "device", NativeMemberUAListPath, true)
	}
	if count != 1 {
		return frontend.MemberProfileDirectoryResult{}, ErrNativeMemberProfilePage
	}
	out.View.Items = items
	if err := frontend.ValidateMemberProfileDirectoryView(out.View); err != nil {
		return frontend.MemberProfileDirectoryResult{}, err
	}
	return out, nil
}

func (a NativeMemberUAProfileDirectoryAdapter) LoadMemberProfileDetails(ctx context.Context, r *http.Request) (frontend.MemberProfileDetailsResult, error) {
	return a.Source.LoadMemberProfileDetails(ctx, r)
}
