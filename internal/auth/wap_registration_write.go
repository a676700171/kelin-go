package auth

import "kelin-go/internal/legacy"

type WAPRegistrationWriteSteps struct {
	MD5                        func(legacy.Text) (legacy.Text, error)
	SiteText                   func(any, string) (legacy.Text, error)
	SiteNumber                 func(any, string) (int64, error)
	ArrayPart                  func(legacy.Text, uint16, int) (legacy.Text, error)
	FormatInt64                func(int64) (legacy.Text, error)
	Connection                 func(legacy.Text) (any, error)
	ExecuteScalar              func(any, int32, legacy.Text) (any, error)
	ConvertInt64               func(any) (int64, error)
	ShowTipInfo                func(legacy.Text, legacy.Text) error
	IsNumeric                  func(legacy.Text) (bool, error)
	MoneyRegular, LevelRegular func(legacy.Text, int32) (int64, error)
	UpdateSQL                  func(any, legacy.Text) (int64, error)
}

type wapRegistrationWriteRun struct {
	s *WAPRegistrationState
	p WAPRegistrationWriteSteps
}

func (r wapRegistrationWriteRun) need(ok bool, edge string) {
	if !ok {
		panic(wapBookActionFailure{registrationPending(edge)})
	}
}

func (r wapRegistrationWriteRun) siteText(name string) legacy.Text {
	owner := r.s.Site
	if wapNullModelReference(owner) {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
	get := r.p.SiteText
	if get == nil {
		get = WAPUserModelAccessors().UserText
	}
	return wapBookActionMust(get(owner, name))
}

func (r wapRegistrationWriteRun) siteNumber(name string) int64 {
	owner := r.s.Site
	if wapNullModelReference(owner) {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
	get := r.p.SiteNumber
	if get == nil {
		get = WAPUserModelAccessors().UserNumber
	}
	return wapBookActionMust(get(owner, name))
}

func (r wapRegistrationWriteRun) number(value int64) legacy.Text {
	format := r.p.FormatInt64
	if format == nil {
		format = legacy.FormatCLRMembershipInt64ZhCN
	}
	return wapBookActionMust(format(value))
}

func (r wapRegistrationWriteRun) regular(level bool) int64 {
	name, read := "moneyregular", r.p.MoneyRegular
	if level {
		name, read = "lvlRegular", r.p.LevelRegular
	}
	value := r.siteText(name)
	if read == nil {
		return legacy.CLRVisitLevelRegularZhCN(value, 4)
	}
	return wapBookActionMust(read(value, 4))
}

func (r wapRegistrationWriteRun) update(owner any, sql legacy.Text) {
	// The receiver is captured before building SQL; callvirt's null check is
	// after argument evaluation, including any site getters/number formatting.
	if wapNullModelReference(owner) {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
	r.need(r.p.UpdateSQL != nil, "MainBll.UpdateSQL")
	wapBookActionMust(r.p.UpdateSQL(owner, sql))
}

// Original try body, with raw non-N SQL and live page/model reads. The caller
// ProcessWAPRegistrationSubmission owns catch/INFO=OK; it must classify any
// adapter-specific Pending errors. No transaction, retry, mail or Load occurs.
func WriteWAPRegistration(s *WAPRegistrationState, p WAPRegistrationWriteSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	r := wapRegistrationWriteRun{s, p}
	t, cat := legacy.TextFromString, concatWAPGateText
	md5 := p.MD5
	if md5 == nil {
		md5 = legacy.MD5Text
	}
	password := wapBookActionMust(md5(s.Password))
	version := r.siteText("Version")
	var remark legacy.Text
	if p.ArrayPart == nil {
		remark = BasePageArrayPart(version, '|', 29)
	} else {
		remark = wapBookActionMust(p.ArrayPart(version, '|', 29))
	}
	if textEqual(remark, "") {
		remark = t("\u8fd9\u5bb6\u4f19\u5f88\u61d2\uff0c\u4ec0\u4e48\u90fd\u6ca1\u7559\u4e0b\uff01")
	}
	// Keep each completed concatenation before the next live getter. Capturing
	// an entire site/input snapshot would move later reads ahead of the INSERT.
	sql := cat(t("insert into [user] (siteid,username,nickname,password,managerlvl,sex,mobile,email,money,lastloginip,maxperpage_content,remark)values("),
		s.SiteID, t(",'"), s.Username, t("','"), s.Nickname, t("','"), password,
		t("','02','"), s.Sex, t("','"), s.Mobile, t("','"), s.Email, t("','"))
	moneyText := r.siteText("MailServerPassWord")
	sql = cat(sql, moneyText, t("','"), s.IP, t("','"))
	maxPerPage := r.number(r.siteNumber("MaxPerPage_Content"))
	sql = cat(sql, maxPerPage, t("','"), remark, t("');select @@IDENTITY"))
	r.need(p.Connection != nil, "PubConstant.GetConnectionString")
	connection := wapBookActionMust(p.Connection(s.RegistrationInstanceName))
	r.need(p.ExecuteScalar != nil, "DbHelperSQL.ExecuteScalar")
	scalar := wapBookActionMust(p.ExecuteScalar(connection, 1, sql))
	var id int64
	textScalar, isText := scalar.(legacy.Text)
	if wapNullModelReference(scalar) || isText && textScalar == nil {
		r.need(p.ShowTipInfo != nil, "ShowTipInfo(ERROR)")
		if err := p.ShowTipInfo(t("ERROR"), t("")); err != nil {
			return err
		}
	} else {
		// SqlClient @@IDENTITY is boxed Decimal. Its conversion is a required
		// storage/CLR binding, not a positive-ID check or an int64 type assertion.
		r.need(p.ConvertInt64 != nil, "Convert.ToInt64(identity)")
		id = wapBookActionMust(p.ConvertInt64(scalar))
	}
	s.UserID = r.number(id)
	mail := r.siteText("MailServer")
	if !textEqual(wapBookActionMust(wapPersonalEditTrim(mail)), "") {
		owner := s.BLL
		sql = cat(t("insert into wap_message(siteid,userid,nickname,title,content,touserid,issystem)values("), s.SiteID, t(","), s.SiteID, t(",'"))
		nickname := r.siteText("nickname")
		sql = cat(sql, nickname, t("','"))
		siteName := r.siteText("sitename")
		sql = cat(sql, siteName, t(" \u6b22\u8fce\u60a8\uff01','"))
		body := r.siteText("MailServer")
		sql = cat(sql, body, t("',"), s.UserID, t(",1)"))
		r.update(owner, sql)
	}
	isNumeric := p.IsNumeric
	if isNumeric == nil {
		isNumeric = legacy.CLRIsNumericZhCN
	}
	if wapBookActionMust(isNumeric(s.TJ)) {
		money := r.regular(false)
		level := r.regular(true)
		if money != 0 {
			owner := s.BLL
			moneyText = r.number(money)
			sql = cat(t("update [user] set money=money+"), moneyText, t(",expR=expR+"))
			levelText := r.number(level)
			sql = cat(sql, levelText, t(" where userid="), s.TJ)
			r.update(owner, sql)

			owner = s.BLL
			sql = cat(t("insert into wap_friends(siteid,userid,frienduserid,friendusername,friendnickname,rank,addtime,friendtype)values("),
				s.SiteID, t(","), s.TJ, t(","), s.UserID, t(",'','"), s.Nickname, t("',0,getdate(),5)"))
			r.update(owner, sql)

			owner = s.BLL
			sql = cat(t("insert into wap_message(siteid,userid,nickname,title,content,touserid,issystem)values("), s.SiteID, t(","), s.SiteID, t(",'"))
			nickname := r.siteText("nickname")
			sql = cat(sql, nickname, t("','\u65b0\u4f1a\u5458 "), s.Nickname, t(" \u6ce8\u518c\u6210\u529f\uff0c\u4f60\u83b7\u5f97"))
			moneyText = r.number(money)
			sql = cat(sql, moneyText, t("\u4e2a"))
			moneyName := r.siteText("sitemoneyname")
			sql = cat(sql, moneyName, t("\u5956\u52b1\uff01\u7ecf\u9a8c\u83b7\u5f97\uff1a"))
			levelText = r.number(level)
			sql = cat(sql, levelText, t("','\u63a8\u8350\u6210\u529f',"), s.TJ, t(",1)"))
			r.update(owner, sql)
		}
	}
	if textEqual(s.IsClose, "4") {
		owner := s.BLL
		sql = cat(t("update user_regcode set userid="), s.UserID, t(" where siteid="), s.SiteID, t(" and regcode='"), s.RegCode, t("'"))
		r.update(owner, sql)
	}
	return nil
}
