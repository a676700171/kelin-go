package auth

import "kelin-go/internal/legacy"

// These are five independent original commands, not a transaction. Production
// does not bind them until every command's DAL and storage semantics are ready.
type WAPBookViewPurchaseSteps struct {
	Charge    WAPBookViewChargeSteps
	UpdateSQL func(any, legacy.Text) (int64, error)
	FormatNow func(legacy.Text) (legacy.Text, error)
}

// LoadWAPBookViewPurchase begins at the already-observed first SQL. Successful
// commands ignore their affected-row count; later errors do not undo earlier
// commands. Missing required SQL/clock callbacks are rejected before the first
// command; callback availability does not prove the complete DAL is ready.
func LoadWAPBookViewPurchase(s *WAPBookViewState, user, ad any, next WAPBookViewPurchaseContinuation, p WAPBookViewPurchaseSteps) (err error) {
	defer func() {
		if caught := recover(); caught != nil {
			if f, ok := caught.(wapBookViewFailure); ok {
				err = f.err
			} else {
				panic(caught)
			}
		}
	}()
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	if p.UpdateSQL == nil || next.CompleteFirst == nil || next.Resume == nil || next.RMB && p.FormatNow == nil {
		return wapBookViewPending("all original post purchase commands and continuation")
	}
	if wapNullModelReference(next.FirstBLL) {
		return legacy.ErrCLRNullString
	}
	rows := wapBookViewMust(p.UpdateSQL(next.FirstBLL, next.FirstSQL))
	wapBookViewMust(true, next.CompleteFirst(rows))
	r, t := &wapBookViewChargeRun{s: s, p: p.Charge, user: user, ad: ad}, legacy.TextFromString
	price := func() legacy.Text {
		if next.Hidden {
			return next.TextPrice
		}
		return wapBookViewChargeNumber(r.bookNumber("viewmoney"))
	}
	write := func(build func() legacy.Text) {
		// The original receiver is loaded before evaluating the SQL's getters.
		main := s.BLL
		sql := build()
		wapBookViewChargeOp(r.p, "write-sql", "", []any{main, sql}, func() (int64, error) {
			if wapNullModelReference(main) {
				return 0, legacy.ErrCLRNullString
			}
			return p.UpdateSQL(main, sql)
		})
	}
	currency := "money"
	if next.RMB {
		currency = "rmb"
	}
	write(func() legacy.Text {
		return concatWAPGateText(t("update [user] set "+currency+"="+currency+"-"), price(), t(" where userid="), wapBookViewChargeNumber(r.number("userid")))
	})
	write(func() legacy.Text {
		return concatWAPGateText(t("update [user] set "+currency+"="+currency+"+"), price(), t(" where userid="), r.pub())
	})
	if next.RMB {
		format := t("yyyyMMddhhmmss")
		date := wapBookViewChargeOp(r.p, "format-now", "", []any{format}, func() (legacy.Text, error) {
			return p.FormatNow(format)
		})
		order := concatWAPGateText(date, t("-"), r.field("userid", &s.UserID))
		write(func() legacy.Text {
			return concatWAPGateText(t("insert into [chinabank_wap_order](siteid,userid,orderid,amount,cardno,cardpwd,frpid,code,codeinfo,banktype)values('"),
				r.field("siteid", &s.SiteID), t("',"), r.field("userid", &s.UserID), t(",'"), order, t("',-"), price(),
				t(",'','','','1','"), r.field("userid", &s.UserID), t("RMB\u8d2d\u4e70\u8d34\u6d88\u8d39ID"), wapBookViewChargeNumber(r.bookNumber("id")), t("',-5)"))
		})
		write(func() legacy.Text {
			sign := "-"
			if next.Hidden {
				sign = ""
			}
			return concatWAPGateText(t("insert into [chinabank_wap_order](siteid,userid,orderid,amount,cardno,cardpwd,frpid,code,codeinfo,banktype)values('"),
				r.field("siteid", &s.SiteID), t("',"), r.pub(), t(",'"), order, t("',"+sign), price(),
				t(",'','','','1','"), r.field("userid", &s.UserID), t("RMB\u8d2d\u4e70\u8d34\u5165\u6b3eID"), wapBookViewChargeNumber(r.bookNumber("id")), t("',5)"))
		})
	} else {
		write(func() legacy.Text {
			return concatWAPGateText(t("insert into wap_banklog(siteid,userid,remark,money)values("), r.field("siteid", &s.SiteID),
				t(","), wapBookViewChargeNumber(r.number("userid")), t(",'\u8d2d\u4e70\u67e5\u770b\u8d34\u5b50ID"), r.field("id", &s.ID), t("','-"), price(), t("')"))
		})
		write(func() legacy.Text {
			return concatWAPGateText(t("insert into wap_banklog(siteid,userid,remark,money)values("), r.field("siteid", &s.SiteID),
				t(","), r.pub(), t(",'"), r.modelText("user", "nickname"), t("(ID:"), wapBookViewChargeNumber(r.number("userid")),
				t(")\u8d2d\u4e70\u4e86\u4f60\u7684\u8d34\u5b50ID"), r.field("id", &s.ID), t("','"), price(), t("')"))
		})
	}
	return next.Resume()
}
