package auth

import (
	"fmt"

	"kelin-go/internal/legacy"
)

// All original DomainName_DAL.GetModel(long) columns are retained: a malformed
// numeric column must still fail even when GetAdminSuperInfo only needs text.
type WAPAdminDomainModel struct {
	ID, Length, IsJump, SiteID, SiteSpace, IsUseDNS, SiteDates, IsCheck, IsClose int64
	HangBiaoShi                                                                  int64
	Domain, RealPath, Filter, Title, SiteImg, SiteBanner, Email, Tel             legacy.Text
	Copyright, Remark, InfoLock, InfoClose, InfoDomainName                       legacy.Text
}

const WAPAdminDomainColumns = "ID,domain,realpath,length,isJump,filter,title,siteimg,sitebanner,email,tel,copyright,siteid,sitespace,isUseDNS,siteDates,isCheck,isclose,remark,infolock,infoclose,infodomainname"

type WAPAdminDomainColumnError struct {
	Column string
	Cause  error
}

func (e *WAPAdminDomainColumnError) Error() string {
	return "original DomainName model conversion failed at " + e.Column
}
func (e *WAPAdminDomainColumnError) Unwrap() error { return e.Cause }

// SQL DBNull.ToString() is empty; callers preserve that before mapping. The
// original mapper only parses nonempty numbers and assigns in this order.
func MapWAPAdminDomain(values [22]legacy.Text) (*WAPAdminDomainModel, error) {
	m := &WAPAdminDomainModel{}
	fields := []struct {
		name string
		out  any
	}{
		{"ID", &m.ID}, {"domain", &m.Domain}, {"realpath", &m.RealPath},
		{"length", &m.Length}, {"isJump", &m.IsJump}, {"filter", &m.Filter},
		{"title", &m.Title}, {"siteimg", &m.SiteImg}, {"sitebanner", &m.SiteBanner},
		{"email", &m.Email}, {"tel", &m.Tel}, {"copyright", &m.Copyright},
		{"siteid", &m.SiteID}, {"sitespace", &m.SiteSpace}, {"isUseDNS", &m.IsUseDNS},
		{"siteDates", &m.SiteDates}, {"isCheck", &m.IsCheck}, {"isclose", &m.IsClose},
		{"remark", &m.Remark}, {"infolock", &m.InfoLock}, {"infoclose", &m.InfoClose},
		{"infodomainname", &m.InfoDomainName},
	}
	for i, field := range fields {
		switch out := field.out.(type) {
		case *legacy.Text:
			*out = values[i]
		case *int64:
			if len(values[i]) != 0 {
				value, err := legacy.ParseInt64(values[i].String())
				if err != nil {
					return nil, &WAPAdminDomainColumnError{Column: field.name, Cause: err}
				}
				*out = value
			}
		}
	}
	return m, nil
}

func GetWAPAdminSuperInfo(kind legacy.Text, lookup func(int64) (*WAPAdminDomainModel, error)) (legacy.Text, error) {
	if lookup == nil {
		return nil, fmt.Errorf("%w: DomainName.GetModel", ErrWAPLoadBodyPending)
	}
	model, err := lookup(1)
	if err != nil {
		return nil, err
	}
	text := legacy.Text{}
	switch {
	case textEqual(kind, "infolock"):
		if model == nil {
			return nil, legacy.ErrCLRNullString
		}
		text = model.InfoLock
	case textEqual(kind, "infoclose"):
		if model == nil {
			return nil, legacy.ErrCLRNullString
		}
		text = model.InfoClose
	case textEqual(kind, "infodomainname"):
		if model == nil {
			return nil, legacy.ErrCLRNullString
		}
		text = model.InfoDomainName
	}
	if textEqual(text, "") {
		if model == nil {
			return nil, legacy.ErrCLRNullString
		}
		text = concatWAPGateText(legacy.TextFromString("Contact Me!<b>TEL:"), model.Tel,
			legacy.TextFromString("<br/>Email:"), model.Email, legacy.TextFromString("</b>"))
	}
	return text, nil
}
