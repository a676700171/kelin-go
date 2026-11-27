package auth

import (
	"errors"
	"fmt"
	"strconv"

	"kelin-go/internal/legacy"
)

type AdminLayoutTipState struct {
	ClassID, Top legacy.Text
}

// A nil cell is a CLR null object; DBNull is a non-null object whose
// ToString returns empty. A normal string retains raw UTF-16 units.
type AdminLayoutTipCell struct {
	Text   legacy.Text
	DBNull bool
}

type AdminLayoutTipDataset struct {
	Tables [][]map[string]*AdminLayoutTipCell
}

type AdminLayoutTipSteps struct {
	GetRequestValue func(legacy.Text) (legacy.Text, error)
	URLtoWAP        func(legacy.Text) (legacy.Text, error)
	CheckManager    func(legacy.Text) error
	SiteID          func() (legacy.Text, error)
	ExecuteDataset  func(legacy.Text) (*AdminLayoutTipDataset, error)
	ExecuteNonQuery func(legacy.Text) (int64, error)
	Write           func(legacy.Text) error
	// Optional observations of the original field/property reads, after SQL
	// construction and after the UPDATE respectively. Neither ends the page.
	Connection func() (legacy.Text, error)
	Response   func() error
}

var (
	ErrAdminLayoutTipPending = errors.New("original Admin layout tip dependency is pending")
	ErrAdminLayoutTipIndex   = errors.New("original Admin layout tip DataSet index out of range")
	ErrAdminLayoutTipColumn  = errors.New("original Admin layout tip DataSet column was not found")
)

func adminLayoutTipPending(name string) error {
	return fmt.Errorf("%w: %s", ErrAdminLayoutTipPending, name)
}

// AdminLayoutURLtoWAP is the original native leaf, including its placeholder
// collision. It does not decode URL escapes or HTML-encode other characters.
func AdminLayoutURLtoWAP(value legacy.Text) (legacy.Text, error) {
	if value == nil {
		return legacy.Text{}, nil
	}
	return value.Replace("&amp;", "\uff3e").Replace("&", "\uff3e").Replace("\uff3e", "&amp;"), nil
}

// LoadAdminLayoutTip is the original complete AddTop/AddDown Page_Load, not
// the BasePage lifecycle or ASPX rendering. Action is case-sensitive; even a
// zero-row UPDATE writes the original success script and returns normally.
func LoadAdminLayoutTip(s *AdminLayoutTipState, p AdminLayoutTipSteps, down bool) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	if p.GetRequestValue == nil {
		return adminLayoutTipPending("GetRequestValue")
	}
	action, err := p.GetRequestValue(legacy.TextFromString("Action"))
	if err != nil {
		return err
	}
	classID, err := p.GetRequestValue(legacy.TextFromString("classid"))
	if err != nil {
		return err
	}
	s.ClassID = classID
	top, err := p.GetRequestValue(legacy.TextFromString("top"))
	if err != nil {
		return err
	}
	s.Top = top
	if p.URLtoWAP == nil {
		return adminLayoutTipPending("URLtoWAP")
	}
	top, err = p.URLtoWAP(s.Top)
	if err != nil {
		return err
	}
	s.Top = top
	if p.CheckManager == nil {
		return adminLayoutTipPending("CheckManagerLvl(01)")
	}
	if err := p.CheckManager(legacy.TextFromString("01")); err != nil {
		return err
	}
	root, saving := textEqual(s.ClassID, "0"), textEqual(action, "add")
	table, column := "[user]", "siteuptip"
	if down {
		column = "sitedowntip"
	}
	where := legacy.TextFromString(" where userid=")
	if !root {
		table = "[class]"
		if !down {
			column = "introduce"
		}
		id, err := legacy.ParseCLRInt64ZhCN(s.ClassID)
		if err != nil {
			return err
		}
		where = legacy.TextFromString(" where classid=" + strconv.FormatInt(id, 10) + " and userid=")
	}
	if p.SiteID == nil {
		return adminLayoutTipPending("SiteId")
	}
	siteID, err := p.SiteID()
	if err != nil {
		return err
	}
	var query legacy.Text
	if saving {
		query = concatWAPGateText(legacy.TextFromString("update "+table+" set "+column+"='"), s.Top, legacy.TextFromString("'"), where, siteID)
	} else {
		query = concatWAPGateText(legacy.TextFromString("select "+column+" as topdata from "+table), where, siteID)
	}
	if p.Connection != nil {
		if _, err := p.Connection(); err != nil {
			return err
		}
	}
	if saving {
		if p.ExecuteNonQuery == nil {
			return adminLayoutTipPending("ExecuteNonQuery")
		}
		if _, err := p.ExecuteNonQuery(query); err != nil {
			return err
		}
		if p.Response != nil {
			if err := p.Response(); err != nil {
				return err
			}
		}
		if p.Write == nil {
			return adminLayoutTipPending("Response.Write")
		}
		return p.Write(legacy.TextFromString("<script>alert('\u66f4\u65b0\u6210\u529f!!!');window.parent.preview1.location.reload();</script>"))
	}
	if p.ExecuteDataset == nil {
		return adminLayoutTipPending("ExecuteDataset")
	}
	data, err := p.ExecuteDataset(query)
	if err != nil || data == nil {
		return err
	}
	if len(data.Tables) == 0 {
		return ErrAdminLayoutTipIndex
	}
	if len(data.Tables[0]) == 0 {
		return nil
	}
	cell, exists := data.Tables[0][0]["topdata"]
	if !exists {
		return ErrAdminLayoutTipColumn
	}
	if cell != nil {
		if cell.DBNull {
			s.Top = legacy.Text{}
		} else {
			s.Top = cell.Text
		}
	}
	return nil
}
