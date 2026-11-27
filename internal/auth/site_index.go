package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrSiteIndexPending = errors.New("site entry dependency is pending")

type SiteIndexState[T any] struct {
	Version, HTTPStart, SiteID legacy.Text
	Messages                   *[]T
}

type SiteIndexResponse struct {
	Write    func(legacy.Text) error
	End      func() error
	Redirect func(legacy.Text) error
}

type SiteIndexMessageQuery struct {
	Size, Page, Maximum, Mode int64
	Filter, Fields, Order     legacy.Text
}

type SiteIndexMessageBLL[T any] struct {
	List func(SiteIndexMessageQuery) (*[]T, error)
}

type SiteIndexSteps[T any] struct {
	IsPostBack    func() (bool, error)
	GetDomainName func() error
	ExceptionText func(error) (legacy.Text, error)
	Response      func() (*SiteIndexResponse, error)
	Config        func(legacy.Text) (legacy.Text, error)
	NewMessageBLL func(instance legacy.Text) (*SiteIndexMessageBLL[T], error)
}

func siteIndexPending(name string) error {
	return fmt.Errorf("%w: %s", ErrSiteIndexPending, name)
}

// LoadSiteIndex is the original Index.Page_Load stage, not BasePage.Load or
// an HTTP endpoint. Message lists retain CLR null/reference identity.
func LoadSiteIndex[T any](s *SiteIndexState[T], p SiteIndexSteps[T]) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	response := func() (*SiteIndexResponse, error) {
		if p.Response == nil {
			return nil, siteIndexPending("Response")
		}
		return p.Response()
	}
	text := legacy.TextFromString
	if textEqual(s.Version, "2") || textEqual(s.Version, "3") {
		r, err := response()
		if err != nil {
			return err
		}
		target := concatWAPGateText(s.HTTPStart, text("wapindex.aspx?siteid="), s.SiteID)
		if r == nil {
			return legacy.ErrCLRNullString
		}
		if r.Redirect == nil {
			return siteIndexPending("Redirect")
		}
		return r.Redirect(target)
	}
	if p.IsPostBack == nil {
		return siteIndexPending("IsPostBack")
	}
	postback, err := p.IsPostBack()
	if err != nil {
		return err
	}
	if !postback {
		if p.GetDomainName == nil {
			return siteIndexPending("GetDomainName")
		}
		if domainErr := p.GetDomainName(); domainErr != nil {
			// Missing adapters are not CLR domain exceptions: never render their
			// diagnostic as an apparently successful original error page.
			if errors.Is(domainErr, ErrSiteIndexPending) {
				return domainErr
			}
			r, err := response()
			if err != nil {
				return err
			}
			if p.ExceptionText == nil {
				return siteIndexPending("Exception.ToString")
			}
			message, err := p.ExceptionText(domainErr)
			if err != nil {
				return err
			}
			if message == nil {
				return legacy.ErrCLRNullString
			}
			message = replaceWAPTextUnits(message, text("\n"), text("<br/>"))
			if r == nil {
				return legacy.ErrCLRNullString
			}
			if r.Write == nil {
				return siteIndexPending("Write")
			}
			if err = r.Write(message); err != nil {
				return err
			}
			r, err = response()
			if err != nil {
				return err
			}
			if r == nil {
				return legacy.ErrCLRNullString
			}
			if r.End == nil {
				return siteIndexPending("End")
			}
			if err = r.End(); err != nil {
				return err
			}
			// The original continues to the message query if End returns.
		}
	}
	if p.Config == nil {
		return siteIndexPending("GetAppString")
	}
	instance, err := p.Config(text("InstanceName"))
	if err != nil {
		return err
	}
	if p.NewMessageBLL == nil {
		return siteIndexPending("sys_wap_message_BLL constructor")
	}
	bll, err := p.NewMessageBLL(instance)
	if err != nil {
		return err
	}
	if bll == nil {
		return legacy.ErrCLRNullString
	}
	if bll.List == nil {
		return siteIndexPending("GetListVo")
	}
	rows, err := bll.List(SiteIndexMessageQuery{Size: 20, Page: 1, Filter: text(""), Fields: text("*"), Order: text("id"), Maximum: 20, Mode: 1})
	if err == nil {
		s.Messages = rows
	}
	return err
}
