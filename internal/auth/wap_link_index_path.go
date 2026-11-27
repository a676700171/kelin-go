package auth

import "kelin-go/internal/legacy"

// This finite getPath adapter admits only Link's plain index. The reference
// WapIndex omits SID in its ASPX Transfer; the older source includes it.
func NavigateWAPLinkIndexPath(s WAPIndexPathState, p WAPIndexPathSteps, reference bool) error {
	if s.Path == nil {
		return legacy.ErrCLRNullString
	}
	if p.Trim == nil || p.Lower == nil || p.StartsWith == nil {
		return wapIndexPending("Link getPath culture")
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
	x := legacy.TextFromString
	prefix := "http://"
	if reference {
		prefix = "http"
	}
	absolute, err := p.StartsWith(path, x(prefix))
	if err != nil {
		return err
	}
	if absolute {
		return wapIndexPending("Link getPath absolute navigation outside finite adapter")
	}
	if p.EndsWith == nil {
		return wapIndexPending("Link getPath suffix")
	}
	aspx, err := p.EndsWith(path, x(".aspx"))
	if err != nil {
		return err
	}
	if !aspx || !textEqual(path, "link/index.aspx") {
		return wapIndexPending("Link getPath module outside finite adapter")
	}
	if p.Server == nil {
		return wapIndexPending("Link getPath Server")
	}
	server, err := p.Server()
	if err != nil {
		return err
	}
	target := concatWAPGateText(x("/"), path, x("?siteid="), s.SiteID, x("&classid="), s.ClassID)
	if !reference {
		target = concatWAPGateText(target, x("&sid="), s.SID)
	}
	if server == nil {
		return legacy.ErrCLRNullString
	}
	if server.Transfer == nil {
		return wapIndexPending("Link getPath Transfer")
	}
	return server.Transfer(target)
}
