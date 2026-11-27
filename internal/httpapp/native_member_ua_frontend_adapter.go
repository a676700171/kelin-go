package httpapp

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strconv"

	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

// This adapter owns presentation only. The source executor remains the sole
// owner of request parsing, admission, option reads, selection and insertion.
type NativeMemberUAFrontendAdapter struct {
	Service NativeMemberUAService
	Report  func(*NativeMemberUAOperationError)
}

var _ frontend.MemberMobileUAPageService = NativeMemberUAFrontendAdapter{}

func NewNativeMemberUAFrontendAdapter(service NativeMemberUAService) NativeMemberUAFrontendAdapter {
	service.Routes = maps.Clone(service.Routes)
	return NativeMemberUAFrontendAdapter{Service: service}
}

func (a NativeMemberUAFrontendAdapter) LoadMemberMobileUAViewPage(ctx context.Context, r *http.Request) (frontend.MemberMobileUAResult, error) {
	source, err := a.Service.LoadNativeMemberUAView(ctx, r)
	if err != nil {
		return frontend.MemberMobileUAResult{}, err
	}
	return a.project(source, frontend.MemberMobileUAViewKind)
}

func (a NativeMemberUAFrontendAdapter) LoadMemberMobileUAAddPage(ctx context.Context, r *http.Request) (frontend.MemberMobileUAResult, error) {
	source, err := a.Service.LoadNativeMemberUAAdd(ctx, r)
	if err != nil {
		return frontend.MemberMobileUAResult{}, err
	}
	return a.project(source, frontend.MemberMobileUAAddKind)
}

func nativeMemberUAFrontendError(source NativeMemberUAResult, cause error) *NativeMemberUAOperationError {
	out := &NativeMemberUAOperationError{Stage: "native UA frontend projection", CommonEffects: source.CommonEffects, Receipts: slices.Clone(source.Receipts), Cause: cause}
	if source.CommonEffects != nil {
		out.RetryForbidden = source.CommonEffects.RetryForbidden
		for _, receipt := range source.CommonEffects.Receipts {
			out.RetryForbidden = out.RetryForbidden || receipt.Attempted
		}
	}
	for _, receipt := range source.Receipts {
		out.RetryForbidden = out.RetryForbidden || receipt.Attempted
	}
	return out
}

func nativeMemberUAFrontendAction(source NativeMemberUAResult, key string) (frontend.BookListLink, bool) {
	var found frontend.BookListLink
	count := 0
	for _, action := range source.Actions {
		if action.Key == key {
			found = action
			count++
		}
	}
	return found, count == 1
}

func (a NativeMemberUAFrontendAdapter) boundLink(source NativeMemberUAResult, key, path string, params map[string]string) frontend.BookListLink {
	if !a.Service.Routes[path] {
		return frontend.BookListLink{Key: key, Label: key, PendingReason: "native registrar is not bound for " + path}
	}
	return nativeProfileViewLink(source.Page, key, path, params, false)
}

// Options is reached before either source FORM/INVALID result. An empty
// successful category is an empty slice, not an invented default option.
func nativeMemberUAFrontendOptions(source []legacy.Text) []frontend.MemberMobileUAOption {
	out := make([]frontend.MemberMobileUAOption, len(source))
	for i, value := range source {
		out[i] = frontend.MemberMobileUAOption{Value: value.String(), Label: value.String()}
	}
	return out
}

func (a NativeMemberUAFrontendAdapter) project(source NativeMemberUAResult, kind frontend.MemberMobileUAKind) (out frontend.MemberMobileUAResult, err error) {
	fail := func(cause error) (frontend.MemberMobileUAResult, error) {
		return frontend.MemberMobileUAResult{}, nativeMemberUAFrontendError(source, cause)
	}
	if source.Kind != string(kind) {
		return fail(errors.New("native UA result kind differs from requested source page"))
	}
	if err := nativeMemberLoginCookies(source.SetCookies); err != nil {
		return fail(err)
	}
	out.SetCookies = slices.Clone(source.SetCookies)
	if source.Outcome == "REDIRECT" {
		if kind != frontend.MemberMobileUAViewKind || source.Status != http.StatusFound || source.RedirectURL == "" {
			return fail(errors.New("native UA redirect lacks reached source result"))
		}
		if _, err := frontend.NativePageURL(source.RedirectURL); err != nil {
			return fail(err)
		}
		out.Status, out.RedirectURL = source.Status, source.RedirectURL
		return out, nil
	}
	if source.RedirectURL != "" {
		return fail(errors.New("native UA nonredirect carries a redirect"))
	}
	view := frontend.MemberMobileUAView{PageContext: frontend.ClonePageContext(source.Page), Kind: kind, Variant: frontend.MemberProfileViewHTML, CustomLayout: source.CustomLayout}
	if source.TextTail != nil {
		view.Variant = frontend.MemberProfileViewText
		tail := *source.TextTail
		tail.Parts = slices.Clone(source.TextTail.Parts)
		view.TextTail = &tail
	}
	var present bool
	view.Home, present = nativeMemberUAFrontendAction(source, "home")
	// The source DENIED return precedes its action construction. Reuse the
	// same admitted helper and actual route capabilities, not a guessed URL.
	if !present && source.Outcome == "DENIED" {
		view.Home = a.boundLink(source, "home", frontend.HomepagePath, map[string]string{"classid": "0"})
		present = true
	}
	if !present {
		return fail(errors.New("native UA source home action is absent or ambiguous"))
	}
	view.SourceReturn, present = nativeMemberUAFrontendAction(source, "source")
	if !present && source.Outcome == "DENIED" {
		if _, err := frontend.NativePageURL(source.BackURL); err != nil {
			return fail(err)
		}
		view.SourceReturn = frontend.BookListLink{Key: "source", Label: "source", URL: source.BackURL}
		present = true
	}
	if !present || view.SourceReturn.URL != source.BackURL {
		return fail(errors.New("native UA source return is absent, ambiguous or changed"))
	}
	pending := ""
	switch source.Outcome {
	case "READY_SOURCE":
		if source.Status != http.StatusOK {
			return fail(errors.New("native UA ready status differs"))
		}
		view.Outcome = frontend.MemberMobileUAForm
		if kind == frontend.MemberMobileUAViewKind {
			if source.Model == nil {
				return fail(errors.New("native UA detail lacks actual model"))
			}
			if source.SelectScreen == nil || source.SelectFullWidth == nil || source.TimerURL == "" {
				pending = "native UA source selection or timer capability is not bound"
				break
			}
			correct, ok := nativeMemberUAFrontendAction(source, "correct")
			if !ok {
				return fail(errors.New("native UA source correction action is absent or ambiguous"))
			}
			reselect, ok := nativeMemberUAFrontendAction(source, "reselect")
			if !ok {
				return fail(errors.New("native UA source reselect action is absent or ambiguous"))
			}
			model := source.Model
			view.Data = &frontend.MemberMobileUADetail{ID: strconv.FormatInt(model.ID, 10), Mode: model.Mode.String(), NameCN: model.NameCN.String(), NameEN: model.NameEN.String(), Series: model.Series.String(), OSystem: model.OSystem.String(), WidthPX: strconv.FormatInt(model.WidthPX, 10), HeightPX: strconv.FormatInt(model.HeightPX, 10), Version: model.Version.String(), SelectScreen: *source.SelectScreen, SelectFullWidth: *source.SelectFullWidth, Correct: correct, Reselect: reselect}
			// The original detail does not render Remark. Description stays
			// nil; no new rich-text or ToWML disclosure is introduced here.
			view.Timer = &frontend.MemberMobileUATimer{Seconds: source.TimerSeconds, URL: source.TimerURL}
		} else {
			view.Form, pending, err = nativeMemberUAFrontendForm(source)
			if err != nil {
				return fail(err)
			}
		}
	case "INVALID_PARAMETER":
		if kind != frontend.MemberMobileUAAddKind || source.Status != http.StatusOK {
			return fail(errors.New("native UA invalid result differs from original add branch"))
		}
		view.Outcome, view.Feedback.Code = frontend.MemberMobileUAInvalid, "ERR"
		view.Form, pending, err = nativeMemberUAFrontendForm(source)
		if err != nil {
			return fail(err)
		}
	case "COMMITTED":
		if kind != frontend.MemberMobileUAAddKind || source.Status != http.StatusOK || len(source.Receipts) != 1 {
			return fail(errors.New("native UA add success lacks unique actual command receipt"))
		}
		receipt := source.Receipts[0]
		if receipt.Stage != "native-ua-add" || !nativeUserInfoReceiptReturned(receipt) || receipt.Affected != 1 || receipt.InsertID <= 0 || receipt.InsertID > 2147483647 {
			return fail(errors.New("native UA add receipt does not prove inserted Int32 identity and readback"))
		}
		view.Outcome = frontend.MemberMobileUACommitted
		view.Receipt = &frontend.MemberMobileUAReceipt{InsertID: strconv.FormatInt(receipt.InsertID, 10), Committed: receipt.Committed, ReadBackVerified: receipt.ReadBackVerified}
	case "DENIED":
		if source.Status != http.StatusUnauthorized && source.Status != http.StatusForbidden {
			return fail(errors.New("native UA denied status differs"))
		}
		view.Outcome = frontend.MemberMobileUADenied
	case "NOT_FOUND":
		if kind != frontend.MemberMobileUAViewKind || source.Status != http.StatusNotFound {
			return fail(errors.New("native UA missing result differs from detail branch"))
		}
		view.Outcome = frontend.MemberMobileUAMissing
	case "PENDING":
		pending = source.PendingReason
		if pending == "" {
			pending = "native UA source result has not reached a display outcome"
		}
	default:
		return fail(errors.New("native UA source outcome is unknown"))
	}
	if pending != "" {
		view.Outcome = frontend.MemberMobileUAPending
		view.Data, view.Form, view.Receipt, view.Timer = nil, nil, nil, nil
		view.Feedback = frontend.MemberMobileUAFeedback{}
		if source.PendingReason != "" {
			pending = source.PendingReason
		}
	}
	if view.Outcome == frontend.MemberMobileUADenied || view.Outcome == frontend.MemberMobileUAMissing || view.Outcome == frontend.MemberMobileUAPending {
		view.Variant, view.TextTail, view.CustomLayout = frontend.MemberProfileViewHTML, nil, nil
	}
	if kind == frontend.MemberMobileUAAddKind && (view.Form != nil || view.Receipt != nil) {
		view.Parent = a.boundLink(source, "parent", NativeMemberUAListPath, map[string]string{"key": source.Key, "backurl": source.BackURL})
	}
	if err := frontend.ValidateMemberMobileUAView(view); err != nil {
		return fail(err)
	}
	out.Status, out.View = source.Status, view
	if pending != "" {
		out.Status = http.StatusServiceUnavailable
		if a.Report != nil {
			a.Report(nativeMemberUAFrontendError(source, errors.New(pending)))
		}
	}
	return out, nil
}

func nativeMemberUAFrontendForm(source NativeMemberUAResult) (*frontend.MemberMobileUAAddForm, string, error) {
	if source.Form == nil {
		return nil, "native UA source add form registrar is not bound", nil
	}
	if source.Model == nil {
		return nil, "", errors.New("native UA add form lacks reached source input model")
	}
	model := source.Model
	return &frontend.MemberMobileUAAddForm{
		ActionURL: source.Form.ActionURL, HiddenFields: slices.Clone(source.Form.HiddenFields),
		NameCN: model.NameCN.String(), NameEN: model.NameEN.String(), Mode: model.Mode.String(), Series: model.Series.String(), OSystem: model.OSystem.String(), Screen: strconv.FormatInt(model.WidthPX, 10) + "X" + strconv.FormatInt(model.HeightPX, 10), Version: model.Version.String(),
		Brands: nativeMemberUAFrontendOptions(source.Options.Brand), Platforms: nativeMemberUAFrontendOptions(source.Options.Platform), Screens: nativeMemberUAFrontendOptions(source.Options.Screen), Serials: nativeMemberUAFrontendOptions(source.Options.Series),
	}, "", nil
}
