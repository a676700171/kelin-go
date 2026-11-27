package auth

import (
	"errors"
	"fmt"
	"time"

	"kelin-go/internal/legacy"
)

var ErrWAPGamesIndexPending = errors.New("original games index dependency is pending")

type WAPGamesConfigModel struct {
	ID, SiteID, TodayTimes, TodayMoney, HangBiaoShi int64
	GameEn, GameCn, Config                          legacy.Text
	UpdateTime, AddTime                             time.Time
}

type WAPGamesIndexState struct {
	*WAPLoadBodyState
	InstanceName, ERROR legacy.Text
	Ad                  *WAPAdShowModel
	ConfigList          []*WAPGamesConfigModel
}

func NewWAPGamesIndexState(instance legacy.Text) *WAPGamesIndexState {
	return &WAPGamesIndexState{WAPLoadBodyState: newWAPBaseState(), InstanceName: instance,
		ERROR: legacy.TextFromString(""), Ad: NewWAPAdShowModel(), ConfigList: []*WAPGamesConfigModel{}}
}

type WAPGamesIndexSteps struct {
	NewAd     func(legacy.Text) (any, error)
	GetAd     func(any, legacy.Text) (*WAPAdShowModel, error)
	NewConfig func(legacy.Text) (any, error)
	GetList   func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int64) ([]*WAPGamesConfigModel, error)
}

func LoadWAPGamesIndex(s *WAPGamesIndexState, base WAPHomepageSteps, p WAPGamesIndexSteps) error {
	if s == nil || s.WAPLoadBodyState == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPGamesIndexBody(s, p)
}

func LoadWAPGamesIndexBody(s *WAPGamesIndexState, p WAPGamesIndexSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	if p.NewAd == nil || p.GetAd == nil {
		return ErrWAPGamesIndexPending
	}
	ad, err := p.NewAd(s.InstanceName)
	if err != nil {
		return err
	}
	adModel, err := p.GetAd(ad, concatWAPGateText(legacy.TextFromString(" and systype='games' and siteid="), s.SiteID))
	if err != nil {
		return err
	}
	s.Ad = adModel
	if p.NewConfig == nil {
		return ErrWAPGamesIndexPending
	}
	config, err := p.NewConfig(s.InstanceName)
	if err != nil {
		return err
	}
	// S parses siteid after constructing the config BLL, unlike the old F body.
	site, err := legacy.ParseCLRInt64ZhCN(s.SiteID)
	if err != nil {
		return err
	}
	if p.GetList == nil {
		return ErrWAPGamesIndexPending
	}
	list, err := p.GetList(config, 100, 1, legacy.TextFromString(fmt.Sprintf(" siteid=%d", site)), legacy.TextFromString("*"), legacy.TextFromString("id"), 100, 1)
	if err != nil {
		return err
	}
	s.ConfigList = list
	if textEqual(s.ClassID, "0") {
		if s.Class == nil {
			return legacy.ErrCLRNullString
		}
		s.Class.Name = legacy.TextFromString("\u6e38\u620f\u5927\u5385")
		s.Class.Introduce = legacy.TextFromString("")
		s.Class.DownTip = legacy.TextFromString("")
	}
	return nil
}

func (s *WAPGamesIndexState) GetTodayState(gameEn, showType string) (legacy.Text, error) {
	if s == nil {
		return nil, legacy.ErrCLRNullString
	}
	for _, model := range s.ConfigList {
		if model == nil {
			return nil, legacy.ErrCLRNullString
		}
		if textEqual(model.GameEn, gameEn) {
			switch showType {
			case "1":
				return legacy.TextFromString(fmt.Sprint(model.TodayTimes)), nil
			case "2":
				return legacy.TextFromString(fmt.Sprint(model.TodayMoney)), nil
			}
		}
	}
	return legacy.TextFromString("0"), nil
}
