package auth

import (
	"strconv"

	"kelin-go/internal/legacy"
)

type WAPClassCountSteps struct {
	Request   func() (*WAPLoadInputRequest, error)
	IndexOf   WAPCultureIndexOf
	UpdateSQL func(bll any, sql legacy.Text) (int64, error)
	// Observer follows the original property call's receiver/null ordering.
	ClassID func(*WAPClassModel) (int64, error)
}

// CountWAPClass retains the complete ClassCount leaf, not a root-only success
// callback. A reached non-root write remains pending without its saved DAL.
func CountWAPClass(s *WAPLoadBodyState, p WAPClassCountSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	classID := func() (int64, error) {
		model := s.Class
		if model == nil {
			return 0, legacy.ErrCLRNullString
		}
		if p.ClassID != nil {
			return p.ClassID(model)
		}
		return model.ClassID, nil
	}
	id, err := classID()
	if err != nil || id == 0 {
		return err
	}
	if p.Request == nil {
		return wapLoadTailPending("ClassCount Request")
	}
	r, err := p.Request()
	if err != nil {
		return err
	}
	if r == nil {
		return legacy.ErrCLRNullString
	}
	if r.ServerVariables == nil {
		return wapLoadTailPending("ClassCount ServerVariables")
	}
	variables, err := r.ServerVariables()
	if err != nil {
		return err
	}
	if variables == nil {
		return legacy.ErrCLRNullString
	}
	if variables.Get == nil {
		return wapLoadTailPending("ClassCount Path_Info")
	}
	path, err := variables.Get(legacy.TextFromString("Path_Info"))
	if err != nil {
		return err
	}
	if path == nil {
		return legacy.ErrCLRNullString
	}
	if p.IndexOf == nil {
		return wapLoadTailPending("ClassCount culture IndexOf")
	}
	index, err := p.IndexOf(path, legacy.TextFromString("wapindex"))
	if err != nil || index <= 0 {
		return err
	}
	// CLR loads MainBll before evaluating the concatenated SQL argument.
	// SiteID is captured before the second, possibly mutating class getter.
	bll, site := s.BLL, s.SiteID
	id, err = classID()
	if err != nil {
		return err
	}
	sql := concatWAPGateText(legacy.TextFromString("update [class] set hits=hits+1 where userid="), site,
		legacy.TextFromString(" and classid="), legacy.TextFromString(strconv.FormatInt(id, 10)))
	if wapNullModelReference(bll) {
		return legacy.ErrCLRNullString
	}
	if p.UpdateSQL == nil {
		return wapLoadTailPending("ClassCount saved user_DAL hit update")
	}
	_, err = p.UpdateSQL(bll, sql)
	return err
}
