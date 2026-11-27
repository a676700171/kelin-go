package httpapp

import (
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

// Bind pure presentation operations only. users reads the prepared request
// list; neither binding nor rendering this list invokes a DAL or Page_Load.
func (f LegacyFlow) bindReferenceBookProfile(s *auth.WAPBookViewState, users func() ([]*auth.WAPUserModel, error), p render.WAPReferenceBookViewRenderSteps) render.WAPReferenceBookViewRenderSteps {
	culture := auth.NewWAPCultureSteps(f.Culture)
	nickname := auth.WAPLayoutNicknameSteps{
		Lower: legacy.CLRLowerZhCN, IndexOf: culture.IndexOf, GetLang: auth.GetWAPLang,
		Now: func() (legacy.CLRDateTimeValue, error) {
			if f.Now == nil {
				return legacy.CLRDateTimeValue{}, auth.ErrWAPLayoutNicknamePending
			}
			return legacy.CLRBusinessDateTime(f.Now(), 2)
		},
		FormatDays: legacy.FormatCLRMembershipDoubleZhCN,
	}
	head := func(start, value legacy.Text) (legacy.Text, error) {
		return auth.RenderWAPReferenceHeadImage(start, value, auth.WAPReferenceHeadImageSteps{
			IndexOf: culture.IndexOf, StartsWith: culture.StartsWith, OrdinalIgnoreCaseStartsWith: referenceHeadOrdinalPrefix,
		})
	}
	if p.Author.HeadImage == nil {
		p.Author.HeadImage = head
	}
	if p.Author.ColorNickname == nil {
		p.Author.ColorNickname = func(id, value, lang, ver legacy.Text) (legacy.Text, error) {
			return auth.RenderWAPReferenceNickname(id, value, lang, ver, nickname)
		}
	}
	if p.Author.Medal == nil {
		p.Author.Medal = func(id, name, limit legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
			return auth.RenderWAPReferenceMedal(id, name, limit, w, auth.WAPReferenceMedalSteps{
				IsNumeric: legacy.CLRIsNumericZhCN, ParseInt: referenceProfileParseInt32,
				IndexOf: culture.IndexOf, StartsWith: culture.StartsWith,
			})
		}
	}
	if p.Replies.HeadImage == nil {
		p.Replies.HeadImage = head
	}
	if p.Replies.ColorNickname == nil {
		p.Replies.ColorNickname = func(id, value legacy.Text) (legacy.Text, error) {
			return referenceReplyNickname(s, id, value, users, nickname)
		}
	}
	return p
}

func referenceProfileParseInt32(value legacy.Text) (int32, error) {
	n, err := legacy.ParseCLRInt64ZhCN(value)
	if err != nil {
		return 0, err
	}
	if n < -2147483648 || n > 2147483647 {
		return 0, legacy.ErrCLROverflow
	}
	return int32(n), nil
}

// Book_View.ShowNickName_color searches the prepared list and uses the
// five-argument overload only for its first matching user. Null is a valid
// prepared list, whereas an absent getter is an unbound dependency.
func referenceReplyNickname(s *auth.WAPBookViewState, id, value legacy.Text, users func() ([]*auth.WAPUserModel, error), p auth.WAPLayoutNicknameSteps) (legacy.Text, error) {
	if users == nil {
		return nil, auth.ErrWAPBookViewPending
	}
	userID, err := legacy.ParseCLRInt64ZhCN(id)
	if err != nil {
		return nil, err
	}
	list, err := users()
	if err != nil {
		return nil, err
	}
	if list == nil {
		return value, nil
	}
	row := func(index int) (*auth.WAPUserModel, error) {
		list, err := users()
		if err != nil {
			return nil, err
		}
		if list == nil {
			return nil, legacy.ErrCLRNullString
		}
		if index >= len(list) {
			return nil, &render.WAPBookViewReplyRenderError{Kind: "System.ArgumentOutOfRangeException"}
		}
		if list[index] == nil {
			return nil, legacy.ErrCLRNullString
		}
		return list[index], nil
	}
	for index := 0; ; index++ {
		list, err = users()
		if err != nil {
			return nil, err
		}
		if list == nil {
			break
		}
		list, err = users()
		if err != nil {
			return nil, err
		}
		if list == nil {
			return nil, legacy.ErrCLRNullString
		}
		if index >= len(list) {
			break
		}
		user, err := row(index)
		if err != nil {
			return nil, err
		}
		if user.UserID != userID {
			continue
		}
		user, err = row(index)
		if err != nil {
			return nil, err
		}
		idname := user.IDName
		if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
			return nil, legacy.ErrCLRNullString
		}
		lang, ver := s.Lang, s.Ver
		user, err = row(index)
		if err != nil {
			return nil, err
		}
		end, err := legacy.CLRBusinessDateTime(user.EndTime, 0)
		if err != nil {
			return nil, err
		}
		return auth.RenderWAPLayoutNickname(idname, value, lang, ver, end, p)
	}
	return value, nil
}

// Only the fixed ASCII scheme needles used by the reference avatar helper
// are qualified here. Unknown case mappings stay pending, not false matches.
func referenceHeadOrdinalPrefix(source, value legacy.Text) (bool, error) {
	if source == nil {
		return false, legacy.ErrCLRNullString
	}
	if value == nil {
		return false, auth.ErrWAPCultureValueNull
	}
	supported := false
	for _, scheme := range []string{"javascript:", "data:", "http://", "https://", "http://qzapp.qlogo.cn/"} {
		if slices.Equal(value, legacy.TextFromString(scheme)) {
			supported = true
			break
		}
	}
	if !supported {
		return false, auth.ErrWAPReferenceProfilePending
	}
	if len(source) < len(value) {
		return false, nil
	}
	for i, want := range value {
		unit := source[i]
		if unit > 127 {
			return false, auth.ErrWAPReferenceProfilePending
		}
		if unit >= 'A' && unit <= 'Z' {
			unit += 'a' - 'A'
		}
		if unit != want {
			return false, nil
		}
	}
	return true, nil
}
