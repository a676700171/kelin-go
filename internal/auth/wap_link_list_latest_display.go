package auth

import (
	"fmt"

	"kelin-go/internal/legacy"
)

type WAPLinkListLatestDisplay struct {
	Layout, Width, Height, ShowRank, WMLLayout, DownLink, FirstAction, PagerStyle legacy.Text
}

type WAPLinkListLatestConfigSteps struct {
	RequestValue func(legacy.Text) (legacy.Text, error)
	IsNumeric    func(legacy.Text) (bool, error)
	SessionRead  func(legacy.Text) (legacy.Text, bool, error)
	SessionWrite func(legacy.Text, legacy.Text) error
}

// ResolveWAPLinkListLatestDisplay requires the real request/session owners.
func ResolveWAPLinkListLatestDisplay(class, smallimg legacy.Text, p WAPLinkListLatestConfigSteps) (*WAPLinkListLatestDisplay, error) {
	if class == nil || smallimg == nil && !textEqual(class, "0") || p.RequestValue == nil || p.IsNumeric == nil || p.SessionRead == nil || p.SessionWrite == nil {
		return nil, fmt.Errorf("%w: latest Link display config/session owner", ErrWAPLinkPending)
	}
	// The real root class has no SmallImg slots. ArrayPart already implements
	// the original empty-slot fallback; it is not a missing request/session owner.
	part := func(n int) legacy.Text { value, _ := WAPLinkListArrayPart(smallimg, '|', n); return value }
	d := &WAPLinkListLatestDisplay{Layout: part(10), Width: legacy.TextFromString("0"), Height: legacy.TextFromString("0"), ShowRank: part(12), WMLLayout: part(13), DownLink: part(6).Trim(), FirstAction: part(4), PagerStyle: part(8)}
	if len(d.Layout) == 0 {
		d.Layout = legacy.TextFromString("0")
	}
	requested, err := p.RequestValue(legacy.TextFromString("buju"))
	if err != nil {
		return nil, err
	}
	numeric, err := p.IsNumeric(requested)
	if err != nil {
		return nil, err
	}
	key := legacy.TextFromString("buju_" + class.String())
	if numeric {
		if err := p.SessionWrite(key, requested); err != nil {
			return nil, err
		}
		d.Layout = append(legacy.Text{}, requested...)
	} else {
		saved, exists, err := p.SessionRead(key)
		if err != nil {
			return nil, err
		}
		if exists {
			ok, err := p.IsNumeric(saved)
			if err != nil {
				return nil, err
			}
			if ok {
				d.Layout = append(legacy.Text{}, saved...)
			}
		}
	}
	size := part(9).Trim()
	asterisk := -1
	for i, c := range size {
		if c == '*' {
			asterisk = i
			break
		}
	}
	if asterisk > 0 {
		d.Width = append(legacy.Text{}, size[:asterisk]...)
		rest := size[asterisk+1:]
		for i, c := range rest {
			if c == '*' {
				rest = rest[:i]
				break
			}
		}
		d.Height = append(legacy.Text{}, rest...)
		for _, target := range []*legacy.Text{&d.Width, &d.Height} {
			ok, err := p.IsNumeric(*target)
			if err != nil {
				return nil, err
			}
			if !ok {
				*target = legacy.TextFromString("120")
			}
		}
	}
	return d, nil
}

type WAPLinkLatestLayoutItem struct {
	Title, Content, BookRe, BookClick, ClassName, ClassNameURL, Time, Num, ImageURL, LinkURL legacy.Text
	// These model properties start null in Book_List and are mutated by the
	// actual Page_Layout branches; keep them on the shared object for later calls.
	ContentLen, Keywords, Descriptions legacy.Text
}

// Unknown integers reach Page_Layout's real default branch.
func (d *WAPLinkListLatestDisplay) LayoutNumber() (int, error) {
	if d == nil {
		return 0, fmt.Errorf("%w: latest Link layout config", ErrWAPLinkPending)
	}
	n, err := ParseWAPLinkListInt32(d.Layout)
	return int(n), err
}
