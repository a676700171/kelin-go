package auth

import (
	"errors"

	"kelin-go/internal/legacy"
)

var ErrWAPArticleAjaxPending = errors.New("native article reaction dependency pending")

// All fields read by latest wap_book_DAL.GetModel, with original defaults.
type WAPArticleAjaxModel struct {
	ID, UserID, ClassID, Re, Click, SysID, IsCheck, Xi, Nu, Han                         int64
	Title, Author, Pub, Content, File, FileInfo, MakerID, Image, Keywords, Descriptions legacy.Text
	Date                                                                                legacy.CLRDateTimeValue
}

type WAPArticleAjaxState struct {
	Instance legacy.Text
	Book     *WAPArticleAjaxModel
}
type WAPArticleAjaxSteps struct {
	Query         func(legacy.Text) (legacy.Text, error)
	NewArticle    func(legacy.Text) (any, error)
	GetModel      func(any, int64) (*WAPArticleAjaxModel, error)
	IncrementGood func(any, legacy.Text, legacy.Text) error
	Write         func(legacy.Text) error
	WriteNumber   func(int64) error
}

func LoadWAPArticleAjax(s *WAPArticleAjaxState, p WAPArticleAjaxSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	if p.Query == nil {
		return ErrWAPArticleAjaxPending
	}
	x := legacy.TextFromString
	kind, err := p.Query(x("type"))
	if err != nil {
		return err
	}
	id, err := p.Query(x("id"))
	if err != nil {
		return err
	}
	if !textEqual(kind, "good") {
		return nil
	}
	if p.NewArticle == nil {
		return ErrWAPArticleAjaxPending
	}
	owner, err := p.NewArticle(s.Instance)
	if err != nil {
		return err
	}
	n, err := legacy.ParseCLRInt64ZhCN(id)
	if err != nil {
		return err
	}
	if wapNullModelReference(owner) {
		return legacy.ErrCLRNullString
	}
	if p.GetModel == nil {
		return ErrWAPArticleAjaxPending
	}
	book, err := p.GetModel(owner, n)
	if err != nil {
		return err
	}
	s.Book = book
	if book == nil {
		if p.Write == nil {
			return ErrWAPArticleAjaxPending
		}
		return p.Write(legacy.Text{})
	}
	count := book.Xi + 1
	if p.IncrementGood == nil {
		return ErrWAPArticleAjaxPending
	}
	site, err := legacy.FormatCLRMembershipInt64ZhCN(book.UserID)
	if err != nil {
		return err
	}
	if err := p.IncrementGood(owner, site, id); err != nil {
		return err
	}
	if p.WriteNumber == nil {
		return ErrWAPArticleAjaxPending
	}
	return p.WriteNumber(count)
}

// Preserve the full 21-field GetModel mapping and repeated optional reads.
// Malformed fields outside xi/userid still fail before the reaction UPDATE.
func MapWAPArticleAjaxDataset(d *WAPCounterDataset, p WAPLinkListMapperSteps) (*WAPArticleAjaxModel, error) {
	if d == nil || d.Tables == nil || len(d.Tables.Values) == 0 || d.Tables.Values[0] == nil || d.Tables.Values[0].Rows == nil {
		return nil, legacy.ErrCLRNullString
	}
	rows := d.Tables.Values[0].Rows.Values
	if len(rows) == 0 {
		return nil, nil
	}
	row := rows[0]
	read := func(name string) (legacy.Text, error) {
		if p.Cell == nil || p.ToString == nil {
			return nil, ErrWAPArticleAjaxPending
		}
		v, e := p.Cell(row, name)
		if e != nil {
			return nil, e
		}
		return p.ToString(v)
	}
	m := &WAPArticleAjaxModel{}
	fields := []struct {
		name     string
		number   *int64
		text     *legacy.Text
		date     *legacy.CLRDateTimeValue
		optional bool
	}{
		{"id", &m.ID, nil, nil, false}, {"userid", &m.UserID, nil, nil, false}, {"book_classid", &m.ClassID, nil, nil, false},
		{"book_title", nil, &m.Title, nil, false}, {"book_author", nil, &m.Author, nil, false}, {"book_pub", nil, &m.Pub, nil, false}, {"book_content", nil, &m.Content, nil, false},
		{"book_re", &m.Re, nil, nil, true}, {"book_click", &m.Click, nil, nil, true}, {"book_date", nil, nil, &m.Date, true}, {"sysid", &m.SysID, nil, nil, true}, {"ischeck", &m.IsCheck, nil, nil, true}, {"xi", &m.Xi, nil, nil, true}, {"nu", &m.Nu, nil, nil, true}, {"han", &m.Han, nil, nil, true},
		{"book_file", nil, &m.File, nil, false}, {"book_fileINFO", nil, &m.FileInfo, nil, false}, {"makerid", nil, &m.MakerID, nil, false}, {"book_img", nil, &m.Image, nil, false}, {"keywords", nil, &m.Keywords, nil, false}, {"descriptions", nil, &m.Descriptions, nil, false},
	}
	for _, f := range fields {
		v, e := read(f.name)
		if e != nil {
			return nil, e
		}
		if f.optional {
			if textEqual(v, "") {
				continue
			}
			v, e = read(f.name)
			if e != nil {
				return nil, e
			}
		}
		switch {
		case f.number != nil:
			if p.ParseInt64 == nil {
				return nil, ErrWAPArticleAjaxPending
			}
			n, e := p.ParseInt64(v)
			if e != nil {
				return nil, e
			}
			*f.number = n
		case f.date != nil:
			if p.ParseDate == nil {
				return nil, ErrWAPArticleAjaxPending
			}
			date, e := p.ParseDate(v)
			if e != nil {
				return nil, e
			}
			*f.date = date
		default:
			*f.text = v
		}
	}
	return m, nil
}
