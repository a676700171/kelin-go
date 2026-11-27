package auth

import "kelin-go/internal/legacy"

// Reference forum display only. All earlier UBB/login predicates and all other
// converter stages remain unchanged; this never imports an account template.
func (p WAPRenderSteps) WithReferenceLoginHint() WAPRenderSteps {
	if p.UBB.LoginDeniedMessage == nil {
		p.UBB.LoginDeniedMessage = WAPReferenceLoginDeniedMessage
	}
	return p
}

func WAPReferenceLoginDeniedMessage(w *WAPWMLContext) (legacy.Text, error) {
	if w == nil {
		return nil, legacy.ErrCLRNullString
	}
	t := legacy.TextFromString
	if textEqual(w.Ver, "0") {
		return t("<span class=\"infoTip\">\u6b64\u5904\u5185\u5bb9\u987b\u767b\u9646\u540e\u624d\u80fd\u6d4f\u89c8</span>"), nil
	}
	return concatWAPGateText(t("<span class=\"infoTip\">\u6d4f\u89c8\u6b64\u5904\u5185\u5bb9\u9700\u8981\u5148\u767b\u5f55\uff0c<a href=\""),
		w.HTTPStart, t("waplogin.aspx?siteid="), w.SiteID, t("&amp;classid=0&amp;sid"), w.SID,
		t("\">\u70b9\u51fb\u6b64\u767b\u9646</a>\u3002</span>")), nil
}
