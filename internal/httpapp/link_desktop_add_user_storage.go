package httpapp

import (
	"errors"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type linkDesktopAddUserSaveControls struct {
	Title, URL       func() (*auth.LinkDesktopAddUserTextControl, error)
	Category         func() (*auth.LinkDesktopAddUserCategoryControl, error)
	Editor           func() (*auth.LinkDesktopFreeTextBoxControl, error)
	EditorText       auth.LinkDesktopFreeTextBoxGetTextSteps
	MessageBox       func(legacy.Text) error
	ExceptionMessage func(error) (legacy.Text, error)
}

func linkDesktopAddUserModel(value any) (*auth.WAPLinkModel, error) {
	model, ok := value.(*auth.WAPLinkModel)
	if !ok {
		return nil, auth.ErrLinkDesktopAddUserSavePending
	}
	if model == nil {
		return nil, &auth.LinkDesktopAddUserSaveException{TypeName: "System.NullReferenceException", Stage: "wap_link_Model property"}
	}
	return model, nil
}

func linkDesktopAddUserModelText(value any, property string) (legacy.Text, error) {
	model, err := linkDesktopAddUserModel(value)
	if err != nil {
		return nil, err
	}
	var text legacy.Text
	switch property {
	case "book_title":
		text = model.Title
	case "book_pub":
		text = model.Pub
	case "book_content":
		text = model.Content
	default:
		return nil, auth.ErrLinkDesktopAddUserPagePending
	}
	if text == nil {
		return nil, nil
	}
	return append(legacy.Text{}, text...), nil
}

func linkDesktopAddUserSetModelText(value any, property string, text legacy.Text) error {
	model, err := linkDesktopAddUserModel(value)
	if err != nil {
		return err
	}
	if text != nil {
		text = append(legacy.Text{}, text...)
	}
	switch property {
	case "book_title":
		model.Title = text
	case "book_pub":
		model.Pub = text
	case "book_author":
		model.Author = text
	case "book_content":
		model.Content = text
	default:
		return auth.ErrLinkDesktopAddUserSavePending
	}
	return nil
}

func linkDesktopAddUserSetModelInt64(value any, property string, number int64) error {
	model, err := linkDesktopAddUserModel(value)
	if err != nil {
		return err
	}
	switch property {
	case "id":
		model.ID = number
	case "userid":
		model.UserID = number
	case "book_classid":
		model.ClassID = number
	default:
		return auth.ErrLinkDesktopAddUserSavePending
	}
	return nil
}

func linkDesktopAddUserConvertToInt64(value legacy.Text) (int64, error) {
	if value == nil {
		return 0, nil
	}
	number, err := legacy.ParseCLRInt64ZhCN(value)
	if err == nil {
		return number, nil
	}
	name := "System.FormatException"
	if errors.Is(err, legacy.ErrCLROverflow) {
		name = "System.OverflowException"
	}
	return 0, &auth.LinkDesktopAddUserSaveException{TypeName: name, Stage: "Convert.ToInt64(string)", Cause: err}
}

func linkDesktopAddUserTrim(value legacy.Text) (legacy.Text, error) {
	if value == nil {
		return nil, &auth.LinkDesktopAddUserSaveException{TypeName: "System.NullReferenceException", Stage: "String.Trim"}
	}
	// Use the already witnessed CLR2 Trim table, not Go's current Unicode
	// categories (which differ at U+200B, U+202F, U+205F and U+FEFF).
	start, end := 0, len(value)
	for start < end {
		space, err := auth.WAPSigninCLR2TrimEmpty(value[start : start+1])
		if err != nil {
			return nil, err
		}
		if !space {
			break
		}
		start++
	}
	for end > start {
		space, err := auth.WAPSigninCLR2TrimEmpty(value[end-1 : end])
		if err != nil {
			return nil, err
		}
		if !space {
			break
		}
		end--
	}
	return append(legacy.Text{}, value[start:end]...), nil
}

func (f *LegacySiteRuntime) newLinkDesktopAddUserBLL(instance legacy.Text) (any, error) {
	if f == nil || f.WAPBLL == nil {
		return nil, auth.ErrLinkDesktopAddUserSavePending
	}
	return f.WAPBLL.NewLinkBLL(instance)
}

func linkDesktopAddUserGetModel(p *basePageHTTP, owner any, id int64) (any, error) {
	bll, ok := owner.(*repository.WAPLinkBLL)
	if !ok || bll == nil || p == nil || p.http == nil {
		return nil, auth.ErrLinkDesktopAddUserSavePending
	}
	return bll.GetModel(p.http.context.Request.Context(), id)
}

func (f *LegacySiteRuntime) linkDesktopAddUserExistingSteps(p *basePageHTTP, controls auth.LinkDesktopAddUserPageControls, exceptionMessage func(error) (legacy.Text, error)) auth.LinkDesktopAddUserExistingSteps {
	return auth.LinkDesktopAddUserExistingSteps{
		NewBLL:         f.newLinkDesktopAddUserBLL,
		ConvertToInt64: linkDesktopAddUserConvertToInt64,
		GetModel:       func(owner any, id int64) (any, error) { return linkDesktopAddUserGetModel(p, owner, id) },
		GetModelText:   linkDesktopAddUserModelText,
		GetModelInt64: func(value any, property string) (int64, error) {
			model, err := linkDesktopAddUserModel(value)
			if err != nil {
				return 0, err
			}
			if property != "book_classid" {
				return 0, auth.ErrLinkDesktopAddUserPagePending
			}
			return model.ClassID, nil
		},
		Int64ToString:    auth.WAPCounterFormattingZhCN().Int64Text,
		ExceptionMessage: exceptionMessage,
		Controls:         controls,
	}
}

func (f *LegacySiteRuntime) linkDesktopAddUserSaveSteps(p *basePageHTTP, controls linkDesktopAddUserSaveControls) auth.LinkDesktopAddUserSaveSteps {
	return auth.LinkDesktopAddUserSaveSteps{
		NewModel: func() (any, error) { return &auth.WAPLinkModel{}, nil },
		NewBLL:   f.newLinkDesktopAddUserBLL,
		GetModel: func(owner any, id int64) (any, error) { return linkDesktopAddUserGetModel(p, owner, id) },
		Add: func(owner, value any) (int32, error) {
			bll, ok := owner.(*repository.WAPLinkBLL)
			if !ok || bll == nil || p == nil || p.http == nil {
				return 0, auth.ErrLinkDesktopAddUserSavePending
			}
			model, err := linkDesktopAddUserModel(value)
			if err != nil {
				return 0, err
			}
			return bll.Add(p.http.context.Request.Context(), model)
		},
		Update: func(owner, value any) error {
			bll, ok := owner.(*repository.WAPLinkBLL)
			if !ok || bll == nil || p == nil || p.http == nil {
				return auth.ErrLinkDesktopAddUserSavePending
			}
			model, err := linkDesktopAddUserModel(value)
			if err != nil {
				return err
			}
			return bll.Update(p.http.context.Request.Context(), model)
		},
		TitleControl: controls.Title, URLControl: controls.URL, CategoryControl: controls.Category,
		EditorControl: func() (*auth.LinkDesktopAddUserTextControl, error) {
			if controls.Editor == nil {
				return nil, auth.ErrLinkDesktopAddUserSavePending
			}
			editor, err := controls.Editor()
			if err != nil {
				return nil, err
			}
			if editor == nil {
				return nil, nil
			}
			return &auth.LinkDesktopAddUserTextControl{Text: func() (legacy.Text, error) {
				return editor.GetText(controls.EditorText)
			}}, nil
		},
		Trim: linkDesktopAddUserTrim, ConvertToInt64: linkDesktopAddUserConvertToInt64,
		UserName: func() (legacy.Text, error) {
			if p == nil || p.session == nil {
				return nil, auth.ErrLinkDesktopAddUserSavePending
			}
			return p.readSessionProperty("Cache:UserName")
		},
		UserID: func() (legacy.Text, error) {
			if p == nil || p.session == nil {
				return nil, auth.ErrLinkDesktopAddUserSavePending
			}
			return p.readSessionProperty("Cache:UserID")
		},
		Now: func() (legacy.CLRDateTimeValue, error) {
			if f == nil || f.Now == nil {
				return legacy.CLRDateTimeValue{}, auth.ErrLinkDesktopAddUserSavePending
			}
			return legacy.CLRBusinessDateTime(f.Now().In(legacy.Shanghai()), 2)
		},
		SetModelText: linkDesktopAddUserSetModelText, SetModelInt64: linkDesktopAddUserSetModelInt64,
		SetModelDate: func(value any, date legacy.CLRDateTimeValue) error {
			model, err := linkDesktopAddUserModel(value)
			if err != nil {
				return err
			}
			model.BookDate = date
			return nil
		},
		ExceptionMessage: controls.ExceptionMessage,
		MessageBox:       controls.MessageBox,
		Response: func() (*auth.BasePageInputResponse, error) {
			if p == nil || p.http == nil {
				return nil, auth.ErrLinkDesktopAddUserSavePending
			}
			response, err := basePageInputResponse(p.http)()
			if err != nil {
				return nil, err
			}
			response.Redirect = func(target legacy.Text) error {
				if target != nil && strings.SplitN(target.String(), "?", 2)[0] == "userlist.aspx" {
					path, err := p.http.Path()
					if err != nil {
						return err
					}
					if !strings.EqualFold(path.String(), "/link/addUser.aspx") {
						return auth.ErrLinkDesktopAddUserSavePending
					}
					// ASP.NET resolves a relative Redirect within the current
					// page directory, retaining its original path casing.
					directory := path.String()[:strings.LastIndex(path.String(), "/")+1]
					target = append(legacy.TextFromString(directory), target...)
				}
				return p.http.Redirect(target)
			}
			return response, nil
		},
	}
}
