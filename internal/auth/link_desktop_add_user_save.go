package auth

import (
	"errors"
	"fmt"
	"reflect"
	"sync/atomic"

	"kelin-go/internal/legacy"
)

var ErrLinkDesktopAddUserSavePending = errors.New("original desktop addUser save dependency is pending")

func linkDesktopAddUserSavePending(stage string) error {
	return fmt.Errorf("%w: %s", ErrLinkDesktopAddUserSavePending, stage)
}

// Marks an ordinary original System.Exception, not a Go/tool/profile failure.
// Error is diagnostic only; the original Message must come from ExceptionMessage.
type LinkDesktopAddUserSaveException struct {
	TypeName, Stage string
	Cause           error
}

func (e *LinkDesktopAddUserSaveException) Error() string {
	if e == nil {
		return "null original desktop addUser exception adapter"
	}
	return "original desktop addUser exception: " + e.TypeName + ": " + e.Stage
}

func (e *LinkDesktopAddUserSaveException) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

func linkDesktopAddUserSaveNull(stage string) error {
	return &LinkDesktopAddUserSaveException{TypeName: "System.NullReferenceException", Stage: stage}
}

func linkDesktopAddUserSaveCaught(err error) bool {
	if errors.Is(err, ErrLinkDesktopAddUserSavePending) {
		return false
	}
	var original *LinkDesktopAddUserSaveException
	return errors.As(err, &original) && original != nil
}

func cloneLinkDesktopAddUserSaveText(value legacy.Text) legacy.Text {
	if value == nil {
		return nil
	}
	out := make(legacy.Text, len(value))
	copy(out, value)
	return out
}

// One owner per original addUser type/application lifetime, separate from
// viewUser. Only individual immutable string references are read atomically.
type LinkDesktopAddUserStatics struct {
	bookID, classID atomic.Pointer[legacy.Text]
}

func NewLinkDesktopAddUserStatics() *LinkDesktopAddUserStatics {
	s := &LinkDesktopAddUserStatics{}
	book, class := legacy.Text{}, legacy.Text{}
	s.bookID.Store(&book)
	s.classID.Store(&class)
	return s
}

func readLinkDesktopAddUserStatic(field *atomic.Pointer[legacy.Text]) (legacy.Text, error) {
	value := field.Load()
	if value == nil {
		return nil, linkDesktopAddUserSavePending("uninitialized type static")
	}
	return cloneLinkDesktopAddUserSaveText(*value), nil
}

func (s *LinkDesktopAddUserStatics) ReadBookID() (legacy.Text, error) {
	if s == nil {
		return nil, linkDesktopAddUserSavePending("bookid type owner")
	}
	return readLinkDesktopAddUserStatic(&s.bookID)
}

func (s *LinkDesktopAddUserStatics) WriteBookID(value legacy.Text) error {
	if s == nil {
		return linkDesktopAddUserSavePending("bookid type owner")
	}
	value = cloneLinkDesktopAddUserSaveText(value)
	s.bookID.Store(&value)
	return nil
}

func (s *LinkDesktopAddUserStatics) ReadClassID() (legacy.Text, error) {
	if s == nil {
		return nil, linkDesktopAddUserSavePending("classid type owner")
	}
	return readLinkDesktopAddUserStatic(&s.classID)
}

func (s *LinkDesktopAddUserStatics) WriteClassID(value legacy.Text) error {
	if s == nil {
		return linkDesktopAddUserSavePending("classid type owner")
	}
	value = cloneLinkDesktopAddUserSaveText(value)
	s.classID.Store(&value)
	return nil
}

type LinkDesktopAddUserSaveState struct {
	InstanceName legacy.Text
	Statics      *LinkDesktopAddUserStatics
}

type LinkDesktopAddUserTextControl struct {
	Text func() (legacy.Text, error)
}

type LinkDesktopAddUserCategoryControl struct {
	SelectedValue func() (legacy.Text, error)
}

type LinkDesktopAddUserSaveSteps struct {
	// Model/BLL objects must retain the complete original defaults/fetched fields.
	NewModel func() (any, error)
	NewBLL   func(legacy.Text) (any, error)
	GetModel func(bll any, id int64) (any, error)
	Add      func(bll, model any) (int32, error)
	Update   func(bll, model any) error

	TitleControl, URLControl, EditorControl func() (*LinkDesktopAddUserTextControl, error)
	CategoryControl                         func() (*LinkDesktopAddUserCategoryControl, error)
	Trim                                    func(legacy.Text) (legacy.Text, error)
	// This is Convert.ToInt64(string), including null -> 0, not Int64.Parse(null).
	ConvertToInt64 func(legacy.Text) (int64, error)
	UserName       func() (legacy.Text, error)
	UserID         func() (legacy.Text, error)
	Now            func() (legacy.CLRDateTimeValue, error)
	SetModelText   func(model any, property string, value legacy.Text) error
	SetModelInt64  func(model any, property string, value int64) error
	SetModelDate   func(model any, value legacy.CLRDateTimeValue) error

	// Overrides are SOURCE seams; normal requests share State.Statics.
	ReadBookID, ReadClassID func() (legacy.Text, error)
	ExceptionMessage        func(error) (legacy.Text, error)
	MessageBox              func(legacy.Text) error
	Response                func() (*BasePageInputResponse, error)
}

func linkDesktopAddUserSaveNullObject(value any) bool {
	if value == nil {
		return true
	}
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return v.IsNil()
	}
	return false
}

func readLinkDesktopAddUserBookID(s *LinkDesktopAddUserSaveState, p LinkDesktopAddUserSaveSteps) (legacy.Text, error) {
	if p.ReadBookID != nil {
		value, err := p.ReadBookID()
		return cloneLinkDesktopAddUserSaveText(value), err
	}
	return s.Statics.ReadBookID()
}

func readLinkDesktopAddUserControl(get func() (*LinkDesktopAddUserTextControl, error), name string) (legacy.Text, error) {
	if get == nil {
		return nil, linkDesktopAddUserSavePending(name + " field")
	}
	control, err := get()
	if err != nil {
		return nil, err
	}
	if control == nil {
		return nil, linkDesktopAddUserSaveNull(name + ".Text")
	}
	if control.Text == nil {
		return nil, linkDesktopAddUserSavePending(name + ".Text")
	}
	value, err := control.Text()
	return cloneLinkDesktopAddUserSaveText(value), err
}

func trimLinkDesktopAddUserText(value legacy.Text, p LinkDesktopAddUserSaveSteps) (legacy.Text, error) {
	if value == nil {
		return nil, linkDesktopAddUserSaveNull("String.Trim")
	}
	if p.Trim == nil {
		return nil, linkDesktopAddUserSavePending("String.Trim")
	}
	value, err := p.Trim(cloneLinkDesktopAddUserSaveText(value))
	return cloneLinkDesktopAddUserSaveText(value), err
}

func convertLinkDesktopAddUserInt64(value legacy.Text, p LinkDesktopAddUserSaveSteps) (int64, error) {
	if p.ConvertToInt64 == nil {
		return 0, linkDesktopAddUserSavePending("Convert.ToInt64(string)")
	}
	return p.ConvertToInt64(cloneLinkDesktopAddUserSaveText(value))
}

func linkDesktopAddUserExceptionMessage(err error, p LinkDesktopAddUserSaveSteps) (legacy.Text, error) {
	if p.ExceptionMessage == nil {
		return nil, linkDesktopAddUserSavePending("Exception.Message")
	}
	value, messageErr := p.ExceptionMessage(err)
	if messageErr != nil {
		return nil, messageErr
	}
	if value == nil {
		return nil, linkDesktopAddUserSaveNull("Exception.Message.ToString")
	}
	// String.ToString returns the same immutable string, not Exception.ToString.
	return cloneLinkDesktopAddUserSaveText(value), nil
}

func saveLinkDesktopAddUserBody(s *LinkDesktopAddUserSaveState, p LinkDesktopAddUserSaveSteps) (legacy.Text, error) {
	if p.NewModel == nil {
		return nil, linkDesktopAddUserSavePending("wap_link_Model constructor")
	}
	model, err := p.NewModel()
	if err != nil {
		return nil, err
	}
	if linkDesktopAddUserSaveNullObject(model) {
		return nil, linkDesktopAddUserSavePending("model constructor returned no original object")
	}
	if p.NewBLL == nil {
		return nil, linkDesktopAddUserSavePending("wap_link_BLL constructor")
	}
	bll, err := p.NewBLL(cloneLinkDesktopAddUserSaveText(s.InstanceName))
	if err != nil {
		return nil, err
	}
	if linkDesktopAddUserSaveNullObject(bll) {
		return nil, linkDesktopAddUserSavePending("BLL constructor returned no original object")
	}
	book, err := readLinkDesktopAddUserBookID(s, p)
	if err != nil {
		return nil, err
	}
	// CLR null != empty is true. Keep all later decisions as separate reads.
	if !textEqual(book, "") {
		savedBLL := bll
		book, err = readLinkDesktopAddUserBookID(s, p)
		if err != nil {
			return nil, err
		}
		id, err := convertLinkDesktopAddUserInt64(book, p)
		if err != nil {
			return nil, err
		}
		if p.GetModel == nil {
			return nil, linkDesktopAddUserSavePending("wap_link_BLL.GetModel")
		}
		model, err = p.GetModel(savedBLL, id)
		if err != nil {
			return nil, err
		}
	}
	setText := func(property string, rhs func() (legacy.Text, error)) error {
		target := model
		value, err := rhs()
		if err != nil {
			return err
		}
		if linkDesktopAddUserSaveNullObject(target) {
			return linkDesktopAddUserSaveNull("wap_link_Model.set_" + property)
		}
		if p.SetModelText == nil {
			return linkDesktopAddUserSavePending("model text setter " + property)
		}
		return p.SetModelText(target, property, cloneLinkDesktopAddUserSaveText(value))
	}
	setInt64 := func(property string, rhs func() (int64, error)) error {
		target := model
		value, err := rhs()
		if err != nil {
			return err
		}
		if linkDesktopAddUserSaveNullObject(target) {
			return linkDesktopAddUserSaveNull("wap_link_Model.set_" + property)
		}
		if p.SetModelInt64 == nil {
			return linkDesktopAddUserSavePending("model integer setter " + property)
		}
		return p.SetModelInt64(target, property, value)
	}
	trimControl := func(get func() (*LinkDesktopAddUserTextControl, error), name string) (legacy.Text, error) {
		value, err := readLinkDesktopAddUserControl(get, name)
		if err != nil {
			return nil, err
		}
		return trimLinkDesktopAddUserText(value, p)
	}
	if err := setText("book_title", func() (legacy.Text, error) { return trimControl(p.TitleControl, "tb_title") }); err != nil {
		return nil, err
	}
	url, err := trimControl(p.URLControl, "tb_pub")
	if err != nil {
		return nil, err
	}
	if !textEqual(url, "") {
		if err := setText("book_pub", func() (legacy.Text, error) { return trimControl(p.URLControl, "tb_pub") }); err != nil {
			return nil, err
		}
	}
	if err := setText("book_author", func() (legacy.Text, error) {
		if p.UserName == nil {
			return nil, linkDesktopAddUserSavePending("BasePage.UserName")
		}
		return p.UserName()
	}); err != nil {
		return nil, err
	}
	selected := func() (legacy.Text, error) {
		if p.CategoryControl == nil {
			return nil, linkDesktopAddUserSavePending("ddl_type field")
		}
		control, err := p.CategoryControl()
		if err != nil {
			return nil, err
		}
		if control == nil {
			return nil, linkDesktopAddUserSaveNull("ddl_type.SelectedValue")
		}
		if control.SelectedValue == nil {
			return nil, linkDesktopAddUserSavePending("ddl_type.SelectedValue")
		}
		value, err := control.SelectedValue()
		return cloneLinkDesktopAddUserSaveText(value), err
	}
	category, err := selected()
	if err != nil {
		return nil, err
	}
	category, err = trimLinkDesktopAddUserText(category, p)
	if err != nil {
		return nil, err
	}
	if !textEqual(category, "") {
		if err := setInt64("book_classid", func() (int64, error) {
			value, err := selected()
			if err != nil {
				return 0, err
			}
			return convertLinkDesktopAddUserInt64(value, p)
		}); err != nil {
			return nil, err
		}
	}
	if err := setText("book_content", func() (legacy.Text, error) { return readLinkDesktopAddUserControl(p.EditorControl, "FreeTextBox1") }); err != nil {
		return nil, err
	}
	dateTarget := model
	if p.Now == nil {
		return nil, linkDesktopAddUserSavePending("DateTime.Now")
	}
	date, err := p.Now()
	if err != nil {
		return nil, err
	}
	if linkDesktopAddUserSaveNullObject(dateTarget) {
		return nil, linkDesktopAddUserSaveNull("wap_link_Model.set_book_date")
	}
	if p.SetModelDate == nil {
		return nil, linkDesktopAddUserSavePending("model book_date setter")
	}
	if err := p.SetModelDate(dateTarget, date); err != nil {
		return nil, err
	}
	if err := setInt64("userid", func() (int64, error) {
		if p.UserID == nil {
			return 0, linkDesktopAddUserSavePending("BasePage.UserID")
		}
		value, err := p.UserID()
		if err != nil {
			return 0, err
		}
		return convertLinkDesktopAddUserInt64(value, p)
	}); err != nil {
		return nil, err
	}
	book, err = readLinkDesktopAddUserBookID(s, p)
	if err != nil {
		return nil, err
	}
	if !textEqual(book, "") {
		if err := setInt64("id", func() (int64, error) {
			value, err := readLinkDesktopAddUserBookID(s, p)
			if err != nil {
				return 0, err
			}
			return convertLinkDesktopAddUserInt64(value, p)
		}); err != nil {
			return nil, err
		}
	}
	book, err = readLinkDesktopAddUserBookID(s, p)
	if err != nil {
		return nil, err
	}
	if textEqual(book, "") {
		if p.Add == nil {
			return nil, linkDesktopAddUserSavePending("wap_link_BLL.Add")
		}
		if _, err := p.Add(bll, model); err != nil {
			return nil, err
		}
	} else {
		if p.Update == nil {
			return nil, linkDesktopAddUserSavePending("wap_link_BLL.Update")
		}
		if err := p.Update(bll, model); err != nil {
			return nil, err
		}
	}
	return legacy.TextFromString("\u6210\u529f\u4fdd\u5b58\u6570\u636e\uff01"), nil
}

// Retains a()'s catch only. It does not show a message, redirect, refresh a
// static id, validate nonempty title/content, or roll back prior side effects.
func SaveLinkDesktopAddUser(s *LinkDesktopAddUserSaveState, p LinkDesktopAddUserSaveSteps) (legacy.Text, error) {
	if s == nil {
		return nil, linkDesktopAddUserSavePending("addUser instance")
	}
	value, err := saveLinkDesktopAddUserBody(s, p)
	if err != nil && linkDesktopAddUserSaveCaught(err) {
		return linkDesktopAddUserExceptionMessage(err, p)
	}
	return value, err
}

func ClickLinkDesktopAddUserSave(s *LinkDesktopAddUserSaveState, p LinkDesktopAddUserSaveSteps) error {
	value, err := SaveLinkDesktopAddUser(s, p)
	if err != nil && linkDesktopAddUserSaveCaught(err) {
		value, err = linkDesktopAddUserExceptionMessage(err, p)
	}
	if err != nil {
		return err
	}
	if p.MessageBox == nil {
		return linkDesktopAddUserSavePending("MessageBox.Show")
	}
	// This call is outside both original catches.
	return p.MessageBox(cloneLinkDesktopAddUserSaveText(value))
}

func ClickLinkDesktopAddUserBack(s *LinkDesktopAddUserSaveState, p LinkDesktopAddUserSaveSteps) error {
	if s == nil {
		return linkDesktopAddUserSavePending("addUser instance")
	}
	if p.Response == nil {
		return linkDesktopAddUserSavePending("Response")
	}
	response, err := p.Response()
	if err != nil {
		return err
	}
	var class legacy.Text
	if p.ReadClassID != nil {
		class, err = p.ReadClassID()
	} else {
		class, err = s.Statics.ReadClassID()
	}
	if err != nil {
		return err
	}
	target := append(legacy.TextFromString("userlist.aspx?classid="), class...)
	if response == nil {
		return linkDesktopAddUserSaveNull("HttpResponse.Redirect")
	}
	if response.Redirect == nil {
		return linkDesktopAddUserSavePending("Response.Redirect")
	}
	return response.Redirect(target)
}
