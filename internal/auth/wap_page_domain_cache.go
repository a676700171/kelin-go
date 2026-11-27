package auth

import (
	"errors"
	"fmt"
	"sync/atomic"

	"kelin-go/internal/legacy"
)

var ErrWAPPageDomainCachePending = errors.New("original PageWap domain cache dependency is pending")

const WAPPageDomainCacheSQL = "select id,domain from domainname "

// Independent field loads/stores preserve the original nontransactional lazy
// cache, without a loader-wide lock or mutable shared UTF16 slices.
type WAPPageDomainCache struct {
	d     atomic.Pointer[legacy.Text]
	other atomic.Pointer[legacy.Text]
}

func pageDomainText(slot *atomic.Pointer[legacy.Text]) legacy.Text {
	if value := slot.Load(); value != nil {
		return clonePageDomainText(*value)
	}
	return legacy.Text{}
}

func clonePageDomainText(value legacy.Text) legacy.Text {
	if value == nil {
		return nil
	}
	return append(legacy.Text{}, value...)
}

func storePageDomainText(slot *atomic.Pointer[legacy.Text], value legacy.Text) {
	copy := clonePageDomainText(value)
	slot.Store(&copy)
}

func (c *WAPPageDomainCache) DefaultDomain() legacy.Text {
	if c == nil {
		return nil
	}
	return pageDomainText(&c.d)
}

func (c *WAPPageDomainCache) OtherDomains() legacy.Text {
	if c == nil {
		return nil
	}
	return pageDomainText(&c.other)
}

func (c *WAPPageDomainCache) ResetDefaultDomain() error {
	if c == nil {
		return legacy.ErrCLRNullString
	}
	storePageDomainText(&c.d, legacy.Text{})
	return nil
}

type WAPPageDomainEnumerator interface {
	MoveNext() (bool, error)
	Current() (*WAPCountRow, error)
}

type WAPPageDomainCacheSteps struct {
	Config         func(legacy.Text) (legacy.Text, error)
	Connection     func(legacy.Text) (any, error)
	ExecuteDataset func(any, int32, legacy.Text) (*WAPCountDataset, error)
	Cell           func(*WAPCountRow, legacy.Text) (any, error)
	ToString       func(any) (legacy.Text, error)
	Lower          func(legacy.Text) (legacy.Text, error)
	GetEnumerator  func(*WAPCountRows) (WAPPageDomainEnumerator, error)
}

func pageDomainCacheNeed(ok bool, stage string) {
	if !ok {
		wapBookActionMust(false, fmt.Errorf("%w: %s", ErrWAPPageDomainCachePending, stage))
	}
}

func LoadWAPPageDomainCache(c *WAPPageDomainCache, p WAPPageDomainCacheSteps) (err error) {
	defer wapBookActionRecover(&err)
	if c == nil {
		return legacy.ErrCLRNullString
	}
	if !textEqual(c.DefaultDomain(), "") {
		return nil
	}
	storePageDomainText(&c.other, legacy.Text{})
	pageDomainCacheNeed(p.Config != nil, "current GetAppString(InstanceName)")
	instance := wapBookActionMust(p.Config(legacy.TextFromString("InstanceName")))
	pageDomainCacheNeed(p.Connection != nil, "current GetConnectionString")
	owner := wapBookActionMust(p.Connection(instance))
	pageDomainCacheNeed(p.ExecuteDataset != nil, "ExecuteDataset")
	data := wapBookActionMust(p.ExecuteDataset(owner, 1, legacy.TextFromString(WAPPageDomainCacheSQL)))
	rows := wapBookActionMust(wapDomainFirstRows(data))
	get := p.GetEnumerator
	if get == nil {
		get = func(rows *WAPCountRows) (WAPPageDomainEnumerator, error) {
			return &wapSiteTypeRowsEnumerator{rows: rows, index: -1}, nil
		}
	}
	e := wapBookActionMust(get(rows))
	if wapNullModelReference(e) {
		return legacy.ErrCLRNullString
	}
	defer func() {
		if disposable, ok := e.(interface{ Dispose() error }); ok {
			wapBookActionMust(true, disposable.Dispose())
		}
	}()
	cell := func(row *WAPCountRow, name string) legacy.Text {
		return wapBookActionMust(wapSiteTypeCell(row, name, WAPSiteTypeDatasetSteps{Cell: p.Cell, ToString: p.ToString}))
	}
	lower := p.Lower
	if lower == nil {
		lower = legacy.CLRLowerZhCN
	}
	for wapBookActionMust(e.MoveNext()) {
		row := wapBookActionMust(e.Current())
		if textEqual(cell(row, "id"), "1") {
			storePageDomainText(&c.d, wapBookActionMust(lower(cell(row, "domain"))))
		} else {
			// C# evaluates m_c before the domain getter/ToLower call.
			before := c.OtherDomains()
			value := wapBookActionMust(lower(cell(row, "domain")))
			storePageDomainText(&c.other, concatWAPGateText(before, value, legacy.TextFromString("|")))
		}
	}
	return nil
}
