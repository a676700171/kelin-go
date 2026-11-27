package auth

import (
	"errors"
	"strconv"

	"kelin-go/internal/legacy"
)

var ErrWAPReferenceAjaxPending = errors.New("reference forum AJAX dependency pending")

type WAPReferenceAjaxState struct {
	InstanceName legacy.Text
	Book         *WAPBBSModel
}

type WAPReferenceAjaxSteps struct {
	Query         func(legacy.Text) (legacy.Text, error)
	NewBBS        func(legacy.Text) (any, error)
	BookModel     func(any, int64) (*WAPBBSModel, error)
	UpdateXiNuHan func(any, legacy.Text, legacy.Text, legacy.Text) error
	NewClass      func(legacy.Text) (any, error)
	ClassModel    func(any, int64, int64) (*WAPClassModel, error)
	Face          func(*WAPClassModel) (legacy.Text, error)
	ParseInt64    func(legacy.Text) (int64, error)
	Write         func(legacy.Text) error
	WriteNumber   func(int64) error
}

func NewWAPReferenceAjaxState(config func(legacy.Text) (legacy.Text, error)) (*WAPReferenceAjaxState, error) {
	if config == nil {
		return nil, ErrWAPReferenceAjaxPending
	}
	instance, err := config(legacy.TextFromString("InstanceName"))
	if err != nil {
		return nil, err
	}
	return &WAPReferenceAjaxState{InstanceName: instance, Book: NewWAPBBSModel()}, nil
}

// ajax inherits Page, not PageWap: no site/login/Visit lifecycle is introduced.
// QueryString is read even for unknown types; forms cannot override it.
func LoadWAPReferenceAjax(s *WAPReferenceAjaxState, p WAPReferenceAjaxSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	if p.Query == nil {
		return ErrWAPReferenceAjaxPending
	}
	x := legacy.TextFromString
	typ, err := p.Query(x("type"))
	if err != nil {
		return err
	}
	id, err := p.Query(x("id"))
	if err != nil {
		return err
	}
	parse := p.ParseInt64
	if parse == nil {
		parse = legacy.ParseCLRInt64ZhCN
	}
	write := func(value legacy.Text) error {
		if p.Write == nil {
			return ErrWAPReferenceAjaxPending
		}
		return p.Write(value)
	}
	switch typ.String() {
	case "good", "bad":
		if p.NewBBS == nil {
			return ErrWAPReferenceAjaxPending
		}
		owner, err := p.NewBBS(s.InstanceName)
		if err != nil {
			return err
		}
		n, err := parse(id)
		if err != nil {
			return err
		}
		if wapNullModelReference(owner) {
			return legacy.ErrCLRNullString
		}
		if p.BookModel == nil {
			return ErrWAPReferenceAjaxPending
		}
		book, err := p.BookModel(owner, n)
		if err != nil {
			return err
		}
		s.Book = book
		if s.Book == nil {
			return write(x(""))
		}
		count, kind := s.Book.Suport+1, "1"
		if typ.String() == "bad" {
			count, kind = s.Book.Oppose+1, "2"
		}
		if p.UpdateXiNuHan == nil {
			return ErrWAPReferenceAjaxPending
		}
		if err := p.UpdateXiNuHan(owner, x(strconv.FormatInt(s.Book.UserID, 10)), id, x(kind)); err != nil {
			return err
		}
		if p.WriteNumber == nil {
			return ErrWAPReferenceAjaxPending
		}
		// The returned number is computed before UPDATE, not re-read afterward.
		return p.WriteNumber(count)
	case "face":
		class, err := p.Query(x("classid"))
		if err != nil {
			return err
		}
		site, err := p.Query(x("siteid"))
		if err != nil {
			return err
		}
		if p.NewClass == nil {
			return ErrWAPReferenceAjaxPending
		}
		owner, err := p.NewClass(s.InstanceName)
		if err != nil {
			return err
		}
		siteID, err := parse(site)
		if err != nil {
			return err
		}
		classID, err := parse(class)
		if err != nil {
			return err
		}
		if wapNullModelReference(owner) {
			return legacy.ErrCLRNullString
		}
		if p.ClassModel == nil {
			return ErrWAPReferenceAjaxPending
		}
		model, err := p.ClassModel(owner, siteID, classID)
		if err != nil {
			return err
		}
		if model == nil {
			return legacy.ErrCLRNullString
		}
		if p.Face == nil {
			return ErrWAPReferenceAjaxPending
		}
		body, err := p.Face(model)
		if err != nil {
			return err
		}
		return write(body)
	default:
		return nil
	}
}
