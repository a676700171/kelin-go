package auth

import (
	"errors"
	"slices"
	"time"

	"kelin-go/internal/legacy"
)

// WAPCSSBuffer preserves StringBuilder mutation and null-object semantics.
// The CSS owner, not this stage, determines whether the buffer is shared.
type WAPCSSBuffer struct{ Text legacy.Text }

type WAPResponsePrepareState = WAPLoadBodyState

// WAPResponseProperty is one ordered HttpResponse setter operation, not a raw
// header. ExpiresAbsolute.Number is .NET wall-clock ticks in Asia/Shanghai,
// retaining even a nonexistent wall hour across a historical DST transition.
// The response adapter must restore ASP.NET cache semantics before HTTP use.
type WAPResponseProperty struct {
	Name   string
	Text   legacy.Text
	Number int64
}

type WAPResponsePrepare struct {
	LookupCSS func(site, cs legacy.Text) (*WAPCSSBuffer, error)
	Now       func() time.Time
	Set       func(WAPResponseProperty) error
	// The full interval supplies actual receiver and fallible clock boundaries.
	// Set remains the isolated-setter facade, without receiver evidence.
	Acquire func() (*WAPPageResponse, error)
	Clock   func() (time.Time, error)
	// Only the reference lifecycle moves CSS behind class/page-mode selection.
	deferReferenceCSS bool
}

var (
	ErrWAPCSSNull   = errors.New("legacy response CSS StringBuilder was null")
	ErrWAPDateRange = errors.New("legacy response DateTime.AddDays out of range")
)

// Prepare ends immediately after the first sid=sid1+sid2 assignment, before
// reading c or invoking site/account gates. It does not authenticate the SID.
func (p WAPResponsePrepare) Prepare(state *WAPResponsePrepareState) error {
	if state == nil || state.SIDReadState == nil {
		return errors.New("WAP response preparation dependencies are missing")
	}
	if p.Acquire == nil && (p.LookupCSS == nil || p.Now == nil || p.Set == nil) {
		return errors.New("WAP response preparation dependencies are missing")
	}
	acquire := func() (*WAPPageResponse, error) {
		if p.Acquire != nil {
			return p.Acquire()
		}
		if p.Set == nil {
			return nil, wapLoadBodyPending("HttpResponse setters")
		}
		return &WAPPageResponse{Set: p.Set}, nil
	}
	assign := func(response *WAPPageResponse, property WAPResponseProperty) error {
		if response == nil {
			return legacy.ErrCLRNullString
		}
		if response.Set == nil {
			return wapLoadBodyPending("HttpResponse " + property.Name)
		}
		return response.Set(property)
	}
	contentType := "text/vnd.wap.wml; charset=utf-8"
	if !textEqual(state.Ver, "1") && !p.deferReferenceCSS {
		if p.LookupCSS == nil {
			return wapLoadBodyPending("getSiteCSS")
		}
		css, err := p.LookupCSS(state.SiteID, state.CS)
		if err != nil {
			return err
		}
		state.CSS = css
		if css == nil {
			return ErrWAPCSSNull
		}
		width := state.Width
		if textEqual(width, "0") {
			width = legacy.TextFromString("100%")
		}
		css.Text = replaceCSSWidth(css.Text, width)
	}
	if !textEqual(state.Ver, "1") {
		contentType = "text/html; charset=utf-8"
	}
	for _, property := range []WAPResponseProperty{
		{Name: "ContentType", Text: legacy.TextFromString(contentType)},
		{Name: "Buffer", Number: 1},
		{Name: "Expires", Number: -1},
	} {
		response, err := acquire()
		if err != nil {
			return err
		}
		if err := assign(response, property); err != nil {
			return err
		}
	}
	// Setter receiver precedes Now/AddDays. Null still evaluates the argument.
	response, err := acquire()
	if err != nil {
		return err
	}
	var now time.Time
	if p.Clock != nil {
		now, err = p.Clock()
	} else if p.Now != nil {
		now = p.Now()
	} else {
		return wapLoadBodyPending("DateTime.Now")
	}
	if err != nil {
		return err
	}
	ticks, err := previousBusinessDayTicks(now)
	if err != nil {
		return err
	}
	if err := assign(response, WAPResponseProperty{Name: "ExpiresAbsolute", Number: ticks}); err != nil {
		return err
	}
	for _, property := range []WAPResponseProperty{
		{Name: "Expires", Number: 0},
		{Name: "CacheControl", Text: legacy.TextFromString("no-cache")},
	} {
		response, err := acquire()
		if err != nil {
			return err
		}
		if err := assign(response, property); err != nil {
			return err
		}
	}
	state.SID2 = legacy.Text{}
	for _, value := range []legacy.Text{state.Ver, state.CS, state.Lang, state.MyUA, state.Width} {
		state.SID2 = append(state.SID2, '-')
		state.SID2 = append(state.SID2, value...)
	}
	// C# null != "" is true, so null TJ still adds a trailing separator.
	if !textEqual(state.TJ, "") {
		state.SID2 = append(state.SID2, '-')
		state.SID2 = append(state.SID2, state.TJ...)
	}
	state.SID = append(append(legacy.Text{}, state.SID1...), state.SID2...)
	return nil
}

func replaceCSSWidth(text, width legacy.Text) legacy.Text {
	pattern := legacy.TextFromString("[width]")
	result := make(legacy.Text, 0, len(text))
	for i := 0; i < len(text); {
		if i+len(pattern) <= len(text) && slices.Equal(text[i:i+len(pattern)], pattern) {
			result = append(result, width...)
			i += len(pattern)
		} else {
			result = append(result, text[i])
			i++
		}
	}
	return result
}

func previousBusinessDayTicks(now time.Time) (int64, error) {
	now = now.In(legacy.Shanghai())
	if now.Year() < 1 || now.Year() > 9999 {
		return 0, ErrWAPDateRange
	}
	// UTC is only a neutral container for wall fields. DateTime.AddDays works
	// on calendar ticks, not elapsed time, and does not normalize a DST gap.
	wall := time.Date(now.Year(), now.Month(), now.Day(), now.Hour(), now.Minute(), now.Second(), 0, time.UTC)
	ticks := (wall.Unix()+62135596800)*10000000 + int64(now.Nanosecond()/100) - 864000000000
	if ticks < 0 {
		return 0, ErrWAPDateRange
	}
	return ticks, nil
}
