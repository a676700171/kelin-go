package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPStyleList01Pending = errors.New("original Style_List01 dependency is pending")

type WAPStyleList01State struct {
	*WAPLoadBodyState
	Instance, Action, Info, Error legacy.Text
	Model                         *WAP2StyleModel
	Styles                        []*WAP2StyleModel
	BLL                           any
}

func NewWAPStyleList01State(config func(legacy.Text) (legacy.Text, error)) (*WAPStyleList01State, error) {
	if config == nil {
		return nil, ErrWAPStyleList01Pending
	}
	instance, err := config(legacy.TextFromString("InstanceName"))
	if err != nil {
		return nil, err
	}
	return &WAPStyleList01State{
		WAPLoadBodyState: newWAPBaseState(), Instance: instance,
		Action: legacy.Text{}, Info: legacy.Text{}, Error: legacy.Text{},
		Model: &WAP2StyleModel{}, Styles: []*WAP2StyleModel{},
	}, nil
}

type WAPStyleList01PageSteps struct {
	RequestValue       func(legacy.Text) (legacy.Text, error)
	UserText           func(any, string) (legacy.Text, error)
	URLQuery           func() (legacy.Text, error)
	IsCheckUserManager func(legacy.Text, legacy.Text, legacy.Text, legacy.Text) error
	NewBLL             func(legacy.Text) (any, error)
	GetStyleList       func(any, *WAP2StyleModel) ([]*WAP2StyleModel, error)
	SetDefault         func(any, int64, int64) error
	ExceptionText      func(error) (legacy.Text, error)
}

func LoadWAPStyleList01(s *WAPStyleList01State, base WAPHomepageSteps, page WAPStyleList01PageSteps) error {
	if s == nil || s.WAPLoadBodyState == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPStyleList01Page(s, page)
}

func LoadWAPStyleList01Page(s *WAPStyleList01State, p WAPStyleList01PageSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	if p.RequestValue == nil || p.URLQuery == nil || p.IsCheckUserManager == nil || p.NewBLL == nil {
		return ErrWAPStyleList01Pending
	}
	var err error
	s.Action, err = p.RequestValue(legacy.TextFromString("action"))
	if err != nil {
		return err
	}
	userText := p.UserText
	if userText == nil {
		userText = WAPUserModelAccessors().UserText
	}
	level, err := userText(s.User, "managerlvl")
	if err != nil {
		return err
	}
	back, err := p.URLQuery()
	if err != nil {
		return err
	}
	if err := p.IsCheckUserManager(s.UserID, level, legacy.Text{}, back); err != nil {
		return err
	}
	s.BLL, err = p.NewBLL(s.Instance)
	if err != nil {
		return err
	}
	switch s.Action.String() {
	case "setdefault":
		value, err := p.RequestValue(legacy.TextFromString("id"))
		if err != nil {
			return err
		}
		id, err := legacy.ParseCLRInt64ZhCN(value)
		if err != nil {
			return err
		}
		site, err := legacy.ParseCLRInt64ZhCN(s.SiteID)
		if err != nil {
			return err
		}
		if p.SetDefault == nil {
			return ErrWAPStyleList01Pending
		}
		if err := p.SetDefault(s.BLL, id, site); err != nil {
			return err
		}
		s.Info = legacy.TextFromString("SETOK")
	case "daoru", "godel":
		return fmt.Errorf("%w: %s", ErrWAPStyleList01Pending, s.Action.String())
	}
	return showWAPStyleList01(s, p)
}

// Only showclass catches exceptions; a failed default write must not report SETOK.
func showWAPStyleList01(s *WAPStyleList01State, p WAPStyleList01PageSteps) error {
	site, err := legacy.ParseCLRInt64ZhCN(s.SiteID)
	if err == nil && s.Model == nil {
		err = legacy.ErrCLRNullString
	}
	if err == nil {
		s.Model.SiteID = site
		if p.GetStyleList == nil {
			return ErrWAPStyleList01Pending
		}
		s.Styles, err = p.GetStyleList(s.BLL, s.Model)
	}
	if err == nil {
		return nil
	}
	if p.ExceptionText == nil {
		return fmt.Errorf("%w: showclass Exception.ToString: %w", ErrWAPStyleList01Pending, err)
	}
	s.Error, err = p.ExceptionText(err)
	return err
}
