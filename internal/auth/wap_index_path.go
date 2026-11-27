package auth

import (
	"errors"

	"kelin-go/internal/legacy"
)

type WAPIndexPathState struct {
	Path, SiteID, ClassID, SID, HTTPStart legacy.Text
}

type WAPIndexRedirect struct {
	Redirect func(target legacy.Text) error
}

type WAPIndexTransfer struct {
	Transfer func(target legacy.Text) error
}

type WAPIndexPathSteps struct {
	Trim, Lower func(legacy.Text) (legacy.Text, error)
	StartsWith  WAPCultureStartsWith
	EndsWith    func(source, value legacy.Text) (bool, error)
	Response    func() (*WAPIndexRedirect, error)
	Server      func() (*WAPIndexTransfer, error)
}

// NavigateWAPIndexPath is original getPath. Response.Redirect and
// Server.Transfer are different terminal boundaries, never interchangeable.
func NavigateWAPIndexPath(s WAPIndexPathState, p WAPIndexPathSteps) error {
	if s.Path == nil {
		return legacy.ErrCLRNullString
	}
	if p.Trim == nil || p.Lower == nil || p.StartsWith == nil {
		return errors.New("WAP homepage navigation culture dependencies are missing")
	}
	path, err := p.Trim(s.Path)
	if err != nil {
		return err
	}
	if path == nil {
		return legacy.ErrCLRNullString
	}
	path, err = p.Lower(path)
	if err != nil {
		return err
	}
	if path == nil {
		return legacy.ErrCLRNullString
	}
	text := legacy.TextFromString
	absolute, err := p.StartsWith(path, text("http://"))
	if err != nil {
		return err
	}
	if absolute {
		// Replacement order is observable when one replacement contains a later
		// placeholder. Do not URL-encode or lowercase the substituted SID again.
		path = replaceWAPTextUnits(path, text("[sid]"), s.SID)
		path = replaceWAPTextUnits(path, text("[siteid]"), s.SiteID)
		path = replaceWAPTextUnits(path, text("[classid]"), s.ClassID)
		if p.Response == nil {
			return errors.New("WAP homepage response acquisition dependency is missing")
		}
		response, err := p.Response()
		if err != nil {
			return err
		}
		path = replaceWAPTextUnits(path, text("&amp;"), text("&"))
		if response == nil {
			return legacy.ErrCLRNullString
		}
		if response.Redirect == nil {
			return errors.New("WAP homepage redirect dependency is missing")
		}
		return response.Redirect(path)
	}
	if p.EndsWith == nil {
		return errors.New("WAP homepage navigation suffix dependency is missing")
	}
	aspx, err := p.EndsWith(path, text(".aspx"))
	if err != nil {
		return err
	}
	if aspx {
		if p.Server == nil {
			return errors.New("WAP homepage server acquisition dependency is missing")
		}
		server, err := p.Server()
		if err != nil {
			return err
		}
		target := concatWAPGateText(text("/"), path, text("?siteid="), s.SiteID, text("&classid="), s.ClassID, text("&sid="), s.SID)
		if server == nil {
			return legacy.ErrCLRNullString
		}
		if server.Transfer == nil {
			return errors.New("WAP homepage transfer dependency is missing")
		}
		return server.Transfer(target)
	}
	if p.Response == nil {
		return errors.New("WAP homepage response acquisition dependency is missing")
	}
	response, err := p.Response()
	if err != nil {
		return err
	}
	target := concatWAPGateText(s.HTTPStart, path, text("?siteid="), s.SiteID, text("&classid="), s.ClassID, text("&sid="), s.SID)
	if response == nil {
		return legacy.ErrCLRNullString
	}
	if response.Redirect == nil {
		return errors.New("WAP homepage redirect dependency is missing")
	}
	return response.Redirect(target)
}
