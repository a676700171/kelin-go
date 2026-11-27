package httpapp

import (
	"context"
	"errors"
	"fmt"
	"mime"
	"sync"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func (f WAPHomepageRuntime) ServeWAPLinkReturn(c *gin.Context) error {
	if f.WAPSettings == nil {
		return auth.ErrWAPLinkPending
	}
	instance, err := f.WAPSettings.GetAppString(legacy.TextFromString("InstanceName"))
	if err != nil {
		return err
	}
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	r, err := h.incoming()
	if err != nil {
		return err
	}
	// Session ownership spans the whole Server.Transfer request. The target
	// reuses it without reacquiring the same non-reentrant request lock.
	return f.withLinkReturnSession(h, func() error {
		state := auth.NewWAPLinkReturnState(instance)
		state.LinkPaths = f.WAPLinkPaths
		result := auth.LoadWAPLinkReturn(state, f.bindLinkReturnHTTP(r.Context(), h, auth.WAPLinkReturnSteps{}))
		return f.dispatchLinkReturnTransfer(h, result)
	})
}

func (f LegacyFlow) withLinkReturnSession(h *WAPHomepageHTTP, load func() error) error {
	if h == nil || load == nil {
		return auth.ErrWAPLinkPending
	}
	cookie, err := h.RequestCookie(legacy.TextFromString(ASPNETSessionCookieName))
	if err != nil {
		return err
	}
	var value *string
	if cookie != nil {
		if cookie.Value == nil {
			return auth.ErrWAPLinkPending
		}
		text, err := cookie.Value()
		if err != nil {
			return err
		}
		decoded := text.String()
		value = &decoded
	}
	h.linkReturnSession = true
	session, emit, err := f.openReferenceLayoutSession(h, value, false)
	if err != nil {
		return err
	}
	unlock := session.LockRequest()
	h.linkReturnSessionLocked = true
	defer func() {
		h.linkReturnSessionLocked = false
		unlock()
	}()
	if emit {
		header, err := ASPNETSessionCookieHeader(session.ID())
		if err != nil {
			return err
		}
		h.context.Writer.Header().Add("Set-Cookie", header)
	}
	return load()
}

func linkReturnQueryGet(h *WAPHomepageHTTP) func(legacy.Text) (legacy.Text, error) {
	var once sync.Once
	var values legacy.RequestValues
	var readErr error
	return func(name legacy.Text) (legacy.Text, error) {
		if name == nil || name.String() != "id" {
			return nil, auth.ErrWAPLinkPending
		}
		once.Do(func() {
			r, err := h.incoming()
			if err != nil {
				readErr = err
				return
			}
			if r.URL == nil {
				readErr = legacy.ErrCLRNullString
				return
			}
			charset := h.options.RequestEncoding
			if charset == "" {
				charset = "utf-8"
			}
			if contentType := r.Header.Get("Content-Type"); contentType != "" {
				_, parameters, err := mime.ParseMediaType(contentType)
				if err != nil {
					readErr = wapHomepageHTTPPending("malformed Content-Type/charset")
					return
				}
				if value, exists := parameters["charset"]; exists {
					charset = value
				}
			}
			if _, err := legacy.DecodeBytes(nil, charset); err != nil {
				readErr = fmt.Errorf("%w: ContentEncoding: %w", ErrWAPHomepageHTTPPending, err)
				return
			}
			// Do not call Values/ContentEncoding: those consume Form before the
			// original counter writes. Form remains lazy until Server.Transfer.
			values, readErr = legacy.ParseRequestValues(r.URL.RawQuery, nil, charset)
			if readErr != nil {
				return
			}
			for _, parameter := range values.Query {
				for _, unit := range parameter.Name {
					if unit > 127 {
						readErr = wapHomepageHTTPPending("non-ASCII query-name comparer")
						return
					}
				}
			}
		})
		if readErr != nil {
			return nil, readErr
		}
		return values.Query.Get(name.String()), nil
	}
}

func linkReturnCultureIndexOf(index auth.WAPCultureIndexOf) auth.WAPCultureIndexOf {
	if index == nil {
		return nil
	}
	return func(source, value legacy.Text) (int, error) {
		result, err := index(source, value)
		if err != nil && !errors.Is(err, legacy.ErrCLRNullString) && !errors.Is(err, auth.ErrWAPCultureValueNull) && !errors.Is(err, auth.ErrWAPCultureStartIndex) {
			return 0, fmt.Errorf("%w: culture search: %w", auth.ErrWAPLinkPending, err)
		}
		return result, err
	}
}

func (f LegacyFlow) bindLinkReturnHTTP(ctx context.Context, h *WAPHomepageHTTP, p auth.WAPLinkReturnSteps) auth.WAPLinkReturnSteps {
	if p.QueryGet == nil {
		p.QueryGet = linkReturnQueryGet(h)
	}
	if p.ServerVariable == nil {
		p.ServerVariable = h.ServerVariable
	}
	if p.IsNumeric == nil {
		p.IsNumeric = func(value legacy.Text) (bool, error) {
			if err := f.WAPCache.Ensure(); err != nil {
				return false, err
			}
			// F WapTool uses only Int64.Parse/catch, unlike S's negative-prefix gate.
			return legacy.CLRIsNumericZhCN(value)
		}
	}
	if p.GetFlag == nil {
		p.GetFlag = func(site, user, ip legacy.Text) (legacy.Text, error) {
			return f.homepageFcountFlag(ctx, site, user, ip)
		}
	}
	if p.IndexOf == nil {
		p.IndexOf = linkReturnCultureIndexOf(auth.NewWAPCultureSteps(f.Culture).IndexOf)
	}
	if p.Connection == nil {
		p.Connection = func(instance legacy.Text) (any, error) {
			if f.WAPBLL == nil || f.WAPBLL.Resolve == nil {
				return nil, auth.ErrWAPLinkPending
			}
			return f.WAPBLL.Resolve(instance)
		}
	}
	if p.ExecuteQuery == nil {
		p.ExecuteQuery = func(owner any, source legacy.Text) (int64, error) {
			connection, ok := owner.(*repository.WAPBLLConnection)
			if !ok || connection == nil {
				return 0, legacy.ErrCLRNullString
			}
			return connection.ExecuteWAPLinkReturnQuery(ctx, source)
		}
	}
	if p.ExecuteDataset == nil {
		p.ExecuteDataset = func(owner any, command int32, source legacy.Text) (any, error) {
			connection, ok := owner.(*repository.WAPBLLConnection)
			if !ok || connection == nil {
				return nil, legacy.ErrCLRNullString
			}
			return connection.QueryWAPLinkReturnClass(ctx, command, source)
		}
	}
	d := auth.WAPCounterDatasetSteps(auth.WAPCounterFormattingZhCN())
	if p.Dataset.Tables == nil {
		p.Dataset.Tables = d.Tables
	}
	if p.Dataset.Table == nil {
		p.Dataset.Table = d.Table
	}
	if p.Dataset.Rows == nil {
		p.Dataset.Rows = d.Rows
	}
	if p.Dataset.Count == nil {
		p.Dataset.Count = d.Count
	}
	if p.Dataset.Row == nil {
		p.Dataset.Row = d.Row
	}
	if p.Dataset.ToString == nil {
		p.Dataset.ToString = d.ToString
	}
	if p.Dataset.Cell == nil {
		p.Dataset.Cell = func(value any, name legacy.Text) (any, error) {
			row, ok := value.(*auth.WAPCounterRow)
			if !ok {
				return nil, auth.ErrWAPLinkPending
			}
			if row == nil {
				return nil, legacy.ErrCLRNullString
			}
			if name == nil || name.String() != "classid" && name.String() != "smallimg" {
				return nil, auth.ErrWAPLinkPending
			}
			cell, found := row.Cells[name.String()]
			if !found {
				return nil, &auth.WAPCounterDataColumnError{Name: name}
			}
			return cell, nil
		}
	}
	if p.SiteDefault == nil {
		p.SiteDefault = func(value legacy.Text, slot int64) (legacy.Text, error) {
			if err := f.WAPCache.Ensure(); err != nil {
				return nil, err
			}
			if slot != 5 {
				return nil, auth.ErrWAPLinkPending
			}
			return legacy.WAPSiteDefault(value, 5), nil
		}
	}
	if p.ClearCookie == nil {
		p.ClearCookie = func(name legacy.Text) error {
			cookie, err := h.responseCookie(name)
			if err != nil {
				return err
			}
			return cookie.SetValue(legacy.TextFromString(""))
		}
	}
	if p.Transfer == nil {
		p.Transfer = func(target legacy.Text) error {
			return newWAPLinkReturnTransfer(target, f.WAPLinkPaths.URL(legacy.TextFromString("/"), f.WAPLinkPaths.HomePagePath()).String())
		}
	}
	prior := p.IsPending
	p.IsPending = func(err error) bool {
		return bookEndDownPending(err, auth.ErrWAPLinkPending, auth.ErrWAPLinkPending, prior)
	}
	return p
}
