package auth

import (
	"errors"
	"fmt"
	"strings"

	"kelin-go/internal/legacy"
)

var ErrWAPUserInfoPending = errors.New("original user_Info dependency is pending")

var wapUserInfoTextNames = strings.Split("purpost,name,sex,age,CM,KG,city,birthday,nation,star,blood,education,profession,monthpay,religion,love,nature,looks,marriage,QQ,Email,speciality,condition,aphorism,loveClothes,loveStar,loveAnimal,loveFood,loveColor,loveMusic,other", ",")

// These are the original model's 33 property slots, not a new table or profile.
type WAPUserInfoModel struct {
	UserID, SiteID int64
	texts          [31]legacy.Text
}

func NewWAPUserInfoModel() *WAPUserInfoModel { return &WAPUserInfoModel{} }

func WAPUserInfoModelText(model *WAPUserInfoModel, name string) (legacy.Text, error) {
	if model == nil {
		return nil, legacy.ErrCLRNullString
	}
	for i, property := range wapUserInfoTextNames {
		if property == name {
			return model.texts[i], nil
		}
	}
	return nil, fmt.Errorf("%w: text property %s", ErrWAPUserInfoPending, name)
}

func SetWAPUserInfoModelText(model *WAPUserInfoModel, name string, value legacy.Text) error {
	if model == nil {
		return legacy.ErrCLRNullString
	}
	for i, property := range wapUserInfoTextNames {
		if property == name {
			model.texts[i] = value
			return nil
		}
	}
	return fmt.Errorf("%w: text property %s", ErrWAPUserInfoPending, name)
}

type WAPUserInfoMapOptions struct {
	NewModel func() *WAPUserInfoModel
	Observe  func(stage, name string, model *WAPUserInfoModel) error
}

// GetModel returns null for zero rows; DBNull.ToString is empty, not null.
// Each cell read re-acquires Tables[0].Rows[0], as in the original DAL.
func MapWAPUserInfoModel(dataset *WAPCounterDataset, options WAPUserInfoMapOptions) (*WAPUserInfoModel, error) {
	var model *WAPUserInfoModel
	if options.NewModel != nil {
		model = options.NewModel()
	} else {
		model = NewWAPUserInfoModel()
	}
	steps := WAPCounterDatasetSteps(WAPCounterFormattingZhCN())
	observe := func(stage, name string) error {
		if options.Observe != nil {
			return options.Observe(stage, name, model)
		}
		return nil
	}
	rows := func() (any, error) {
		tables, err := steps.Tables(dataset)
		if err != nil {
			return nil, err
		}
		table, err := steps.Table(tables, 0)
		if err != nil {
			return nil, err
		}
		return steps.Rows(table)
	}
	collection, err := rows()
	if err != nil {
		return nil, err
	}
	count, err := steps.Count(collection)
	if err != nil {
		return nil, err
	}
	if count <= 0 {
		return nil, nil
	}
	mapper := wapBBSListMapper{options: WAPBBSListDatasetOptions{Formatting: WAPCounterFormattingZhCN()}, steps: steps}
	cell := func(name string) (legacy.Text, error) {
		if err := observe("cell", name); err != nil {
			return nil, err
		}
		collection, err := rows()
		if err != nil {
			return nil, err
		}
		value, err := steps.Row(collection, 0)
		if err != nil {
			return nil, err
		}
		row, ok := value.(*WAPCounterRow)
		if !ok {
			return nil, fmt.Errorf("%w: typed profile row", ErrWAPUserInfoPending)
		}
		return mapper.cell(row, name)
	}
	for _, name := range []string{"userid", "siteid"} {
		text, err := cell(name)
		if err != nil {
			return nil, err
		}
		if text != nil && len(text) == 0 {
			continue
		}
		text, err = cell(name)
		if err != nil {
			return nil, err
		}
		value, err := legacy.ParseCLRInt64ZhCN(text)
		if err != nil {
			return nil, err
		}
		if err := observe("set", name); err != nil {
			return nil, err
		}
		if model == nil {
			return nil, legacy.ErrCLRNullString
		}
		if name == "userid" {
			model.UserID = value
		} else {
			model.SiteID = value
		}
	}
	for _, name := range wapUserInfoTextNames {
		text, err := cell(name)
		if err != nil {
			return nil, err
		}
		if err := observe("set", name); err != nil {
			return nil, err
		}
		if err := SetWAPUserInfoModelText(model, name, text); err != nil {
			return nil, err
		}
	}
	return model, nil
}
