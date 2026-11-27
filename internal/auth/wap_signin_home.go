package auth

import (
	"context"
	"slices"

	"kelin-go/internal/legacy"
)

type WAPSigninHomeState struct {
	FaceSelect, AllNew, NewDay, AllHot legacy.Text
	ErrorText                          legacy.Text
}

func signinHomeSplit(text legacy.Text, separator uint16) []legacy.Text {
	var out []legacy.Text
	start := 0
	for i, unit := range text {
		if unit == separator {
			out = append(out, append(legacy.Text{}, text[start:i]...))
			start = i + 1
		}
	}
	return append(out, append(legacy.Text{}, text[start:]...))
}

// F IL19A1..20D0: only Action=index's producer, after any submit branch.
// The unused first TotalSignins2 read is observable and must not be removed.
func LoadWAPSigninHome(ctx context.Context, prefix *WAPSigninPrefixState, p WAPSigninRenderSteps) (s *WAPSigninHomeState, err error) {
	s = &WAPSigninHomeState{AllNew: legacy.Text{}, NewDay: legacy.Text{}, AllHot: legacy.Text{}, ErrorText: legacy.Text{}}
	defer func() {
		if failure := recover(); failure != nil {
			if stopped, ok := failure.(signinRenderFailure); ok {
				err = stopped.err
			} else {
				panic(failure)
			}
		}
	}()
	if prefix == nil {
		return s, legacy.ErrCLRNullString
	}
	s.FaceSelect = prefix.FaceSelect
	x := legacy.TextFromString
	strings := func(parts ...legacy.Text) legacy.Text {
		signinRenderRequire(p.StringConcat != nil)
		return signinRenderValue(p.StringConcat(parts))
	}
	objects := func(parts ...any) legacy.Text {
		signinRenderRequire(p.ObjectConcat != nil)
		return signinRenderValue(p.ObjectConcat(parts))
	}
	face := prefix.Settings.Face
	if face == nil || !slices.Equal(face, legacy.Text{}) {
		if face == nil {
			return s, legacy.ErrCLRNullString
		}
		parts := signinHomeSplit(face, '_')
		labels := signinHomeSplit(parts[0], '|')
		if len(parts) < 2 {
			return s, ErrWAPSigninHomeFaceIndex
		}
		images := signinHomeSplit(parts[1], '|')
		for i := 0; i < min(len(labels), len(images)); i++ {
			s.FaceSelect = strings(s.FaceSelect, x("<option value=\""), images[i], x("\">"), labels[i], x("</option>"))
		}
		s.FaceSelect = strings(s.FaceSelect, x("</select>"))
	}
	item := func(list func() []*WAPSigninModel, i int32) *WAPSigninModel {
		signinRenderRequire(p.ListItem != nil)
		model := signinRenderValue(p.ListItem(list(), i))
		if model == nil {
			panic(signinRenderFailure{legacy.ErrCLRNullString})
		}
		return model
	}
	user := func(id int64) *WAPSigninUserModel {
		signinRenderRequire(p.Duser != nil)
		model := signinRenderValue(p.Duser(ctx, id))
		if model == nil {
			panic(signinRenderFailure{legacy.ErrCLRNullString})
		}
		return model
	}
	total := func(id int64) *WAPSigninTotalModel {
		signinRenderRequire(p.TotalSignins2 != nil)
		model := signinRenderValue(p.TotalSignins2(ctx, id))
		if model == nil {
			panic(signinRenderFailure{legacy.ErrCLRNullString})
		}
		return model
	}
	iterate := func(list func() []*WAPSigninModel, row func(int32)) {
		for i := int32(0); list() != nil; i++ {
			signinRenderRequire(p.ListCount != nil)
			if i >= signinRenderValue(p.ListCount(list())) {
				break
			}
			row(i)
		}
	}
	allNew := func() []*WAPSigninModel { return prefix.AllNew }
	iterate(allNew, func(i int32) {
		_ = &WAPSigninTotalModel{}
		signinRenderRequire(p.TotalSignins2 != nil)
		// This first read does not dereference the returned model.
		signinRenderValue(p.TotalSignins2(ctx, item(allNew, i).UserID))
		parts := []any{s.AllNew, x("<a href=\"/bbs/userinfo.aspx?siteid="), prefix.SiteID, x("&amp;touserid="), item(allNew, i).UserID,
			x("&amp;sid="), prefix.SID, x("\">"), user(item(allNew, i).UserID).Nickname, x("</a>("), total(item(allNew, i).UserID).IDNum,
			x("\u5929):"), nil, x("<br/>")}
		signinRenderRequire(p.ImgUBB != nil)
		parts[12] = signinRenderValue(p.ImgUBB(item(allNew, i).Content))
		s.AllNew = objects(parts...)
	})
	if prefix.AllNew == nil {
		s.AllNew = x("\u6682\u65e0\u7b7e\u5230\u8bb0\u5f55\uff01<br/>")
	}
	newDay := func() []*WAPSigninModel { return prefix.NewDay }
	iterate(newDay, func(i int32) {
		s.NewDay = objects(s.NewDay, x("Top"), i+1, x(".<a href=\"/bbs/userinfo.aspx?siteid="), prefix.SiteID, x("&amp;touserid="),
			item(newDay, i).UserID, x("&amp;sid="), prefix.SID, x("\">"), user(item(newDay, i).UserID).Nickname,
			x("</a>("), item(newDay, i).Date, x(")<br/>"))
	})
	if prefix.NewDay == nil {
		s.NewDay = x("\u6682\u65e0\u7b7e\u5230\u8bb0\u5f55\uff01<br/>")
	}
	allHot := func() []*WAPSigninModel { return prefix.AllHot }
	iterate(allHot, func(i int32) {
		s.AllHot = objects(s.AllHot, x("Top"), i+1, x(".<a href=\"/bbs/userinfo.aspx?siteid="), prefix.SiteID, x("&amp;touserid="),
			item(allHot, i).UserID, x("&amp;sid="), prefix.SID, x("\">"), user(item(allHot, i).UserID).Nickname,
			x("</a>(\u8fde\u7eed"), item(allHot, i).Total, x("\u5929)<br/>"))
	})
	if prefix.AllHot == nil {
		s.AllHot = x("\u6682\u65e0\u7b7e\u5230\u8bb0\u5f55\uff01<br/>")
	}
	return s, nil
}

type wapSigninHomeFaceIndexError struct{}

func (*wapSigninHomeFaceIndexError) Error() string {
	return "original signin Face split index was out of range"
}
func (*wapSigninHomeFaceIndexError) CLRType() string { return "System.IndexOutOfRangeException" }

var ErrWAPSigninHomeFaceIndex = &wapSigninHomeFaceIndexError{}
