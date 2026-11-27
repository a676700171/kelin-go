package auth

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"kelin-go/internal/legacy"
)

type WAP2StyleModel struct {
	ID, SiteID int64
	Style      legacy.Text
	StyleType  int64
	StyleName  legacy.Text
	CreateUser int64
	CreateTime legacy.CLRDateTimeValue
	Rank       int64
	StyleColor legacy.Text
	IsSystem   int64
}

type SitePreviewState[Owner any] struct {
	StyleList     []*WAP2StyleModel
	Model         *WAP2StyleModel
	CommandResult legacy.Text
	StyleBLL      Owner
}

var (
	ErrSitePreviewPending     = errors.New("original SitePreview dependency pending")
	ErrSitePreviewStyleColumn = errors.New("original style DataRow column was not found")
)

type SitePreviewInitSteps[Owner any] struct {
	Config          func(legacy.Text) (legacy.Text, error)
	NewStyleBLL     func(legacy.Text) (Owner, error)
	BaseConstructor func() error
}

// The derived field initializers run before BasePage's constructor.
func InitSitePreview[Owner any](state *SitePreviewState[Owner], steps SitePreviewInitSteps[Owner]) error {
	if state == nil {
		return legacy.ErrCLRNullString
	}
	state.StyleList = []*WAP2StyleModel{}
	state.Model = &WAP2StyleModel{}
	state.CommandResult = legacy.Text{}
	if steps.Config == nil || steps.NewStyleBLL == nil {
		return ErrSitePreviewPending
	}
	instance, err := steps.Config(legacy.TextFromString("InstanceName"))
	if err != nil {
		return err
	}
	owner, err := steps.NewStyleBLL(instance)
	if err != nil {
		return err
	}
	state.StyleBLL = owner
	if steps.BaseConstructor == nil {
		return ErrSitePreviewPending
	}
	return steps.BaseConstructor()
}

type SitePreviewLoadSteps[Owner any] struct {
	CheckManager func(legacy.Text) error
	SiteID       func() (legacy.Text, error)
	GetStyleList func(Owner, *WAP2StyleModel) ([]*WAP2StyleModel, error)
}

func LoadSitePreview[Owner any](state *SitePreviewState[Owner], steps SitePreviewLoadSteps[Owner]) error {
	if state == nil {
		return legacy.ErrCLRNullString
	}
	if steps.CheckManager == nil {
		return ErrSitePreviewPending
	}
	if err := steps.CheckManager(legacy.TextFromString("01")); err != nil {
		return err
	}
	// IL loads the model receiver before evaluating SiteId/Parse; a null model
	// throws only at the setter, after SiteId and Int64.Parse have executed.
	model := state.Model
	if steps.SiteID == nil {
		return ErrSitePreviewPending
	}
	site, err := steps.SiteID()
	if err != nil {
		return err
	}
	id, err := legacy.ParseCLRInt64ZhCN(site)
	if err != nil {
		return err
	}
	if model == nil {
		return legacy.ErrCLRNullString
	}
	model.SiteID = id
	if steps.GetStyleList == nil {
		return ErrSitePreviewPending
	}
	list, err := steps.GetStyleList(state.StyleBLL, state.Model)
	if err != nil {
		return err
	}
	state.StyleList = list
	return nil
}

type SitePreviewDomainSteps struct {
	Version, Domain, UserName func() (legacy.Text, error)
}

func SitePreviewMyDomain(steps SitePreviewDomainSteps) (legacy.Text, error) {
	if steps.Version == nil {
		return nil, ErrSitePreviewPending
	}
	version, err := steps.Version()
	if err != nil {
		return nil, err
	}
	plain := textEqual(version, "2")
	if !plain {
		version, err = steps.Version()
		if err != nil {
			return nil, err
		}
		plain = textEqual(version, "3")
	}
	if plain {
		if steps.Domain == nil {
			return nil, ErrSitePreviewPending
		}
		return steps.Domain()
	}
	if steps.UserName == nil {
		return nil, ErrSitePreviewPending
	}
	user, err := steps.UserName()
	if err != nil {
		return nil, err
	}
	if steps.Domain == nil {
		return nil, ErrSitePreviewPending
	}
	domain, err := steps.Domain()
	if err != nil {
		return nil, err
	}
	return concatWAPGateText(user, legacy.TextFromString("."), domain), nil
}

func SitePreviewStyleSQL(model *WAP2StyleModel) (legacy.Text, error) {
	if model == nil {
		return nil, legacy.ErrCLRNullString
	}
	query := "select ID,siteid,style,style_type,style_name,create_user,create_time,rank,style_color,isSystem  FROM wap2_style where 1=1 "
	if model.SiteID != 0 {
		query += " and siteid= " + strconv.FormatInt(model.SiteID, 10)
	}
	if model.IsSystem == 1 {
		query += " and isSystem=1 "
	} else {
		query += " and isSystem<>1 "
	}
	return legacy.TextFromString(query + " order by rank asc "), nil
}

type SitePreviewStyleCell struct {
	Text   legacy.Text
	DBNull bool
}

type SitePreviewStyleDataset struct {
	Tables [][]map[string]*SitePreviewStyleCell
}

type SitePreviewStyleMapSteps struct {
	ParseDate func(legacy.Text) (legacy.CLRDateTimeValue, error)
	Observe   func(string) error
}

type SitePreviewStyleColumnError struct {
	Column string
	Cause  error
}

func (e *SitePreviewStyleColumnError) Error() string {
	return "original style model conversion failed at " + e.Column
}
func (e *SitePreviewStyleColumnError) Unwrap() error { return e.Cause }

func MapSitePreviewStyleDataset(dataset *SitePreviewStyleDataset, steps SitePreviewStyleMapSteps) ([]*WAP2StyleModel, error) {
	if dataset == nil || len(dataset.Tables) == 0 || len(dataset.Tables[0]) == 0 {
		return nil, nil
	}
	list := []*WAP2StyleModel{}
	for _, row := range dataset.Tables[0] {
		model := &WAP2StyleModel{}
		for _, field := range []struct {
			name string
			dest any
		}{
			{"ID", &model.ID}, {"siteid", &model.SiteID}, {"style", &model.Style}, {"style_type", &model.StyleType}, {"style_name", &model.StyleName},
			{"create_user", &model.CreateUser}, {"create_time", &model.CreateTime}, {"rank", &model.Rank}, {"style_color", &model.StyleColor}, {"isSystem", &model.IsSystem},
		} {
			if steps.Observe != nil {
				if err := steps.Observe("cell:" + field.name); err != nil {
					return nil, err
				}
			}
			cell, exists := row[field.name]
			if !exists {
				for name, value := range row {
					if strings.EqualFold(name, field.name) {
						if exists {
							return nil, &SitePreviewStyleColumnError{Column: field.name, Cause: fmt.Errorf("ambiguous DataRow column")}
						}
						cell, exists = value, true
					}
				}
			}
			if !exists {
				return nil, &SitePreviewStyleColumnError{Column: field.name, Cause: ErrSitePreviewStyleColumn}
			}
			if cell == nil {
				return nil, &SitePreviewStyleColumnError{Column: field.name, Cause: legacy.ErrCLRNullString}
			}
			value := cell.Text
			if cell.DBNull {
				value = legacy.Text{}
			}
			var err error
			switch dest := field.dest.(type) {
			case *legacy.Text:
				*dest = value
			case *int64:
				*dest, err = legacy.ParseCLRInt64ZhCN(value)
			case *legacy.CLRDateTimeValue:
				if steps.ParseDate == nil {
					err = ErrSitePreviewPending
				} else {
					*dest, err = steps.ParseDate(value)
				}
			}
			if err != nil {
				return nil, &SitePreviewStyleColumnError{Column: field.name, Cause: err}
			}
		}
		list = append(list, model)
	}
	return list, nil
}
