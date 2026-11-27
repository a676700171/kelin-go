package auth

import (
	"errors"

	"kelin-go/internal/legacy"
)

type WAPRegistrationSubmissionSteps struct {
	NewInviteBLL   func(legacy.Text) (any, error)
	InviteUserID   func(any, legacy.Text) (int64, error)
	ParseInt64     func(legacy.Text) (int64, error)
	CheckIPTime    func(int64) (bool, error)
	Session        func() (*WAPLoadTailSession, error)
	IsNotChinese   func(legacy.Text) (bool, error)
	IndexOf        WAPCultureIndexOf
	UsernameExists func(any, legacy.Text) (bool, error)
	NicknameExists func(any, legacy.Text, legacy.Text) (bool, error)
	// Write must bind the original try body, including its partial mutations.
	// The incomplete registration facade is not an equivalent implementation.
	Write         func(*WAPRegistrationState) error
	ExceptionText func(error) (legacy.Text, error)
	ErrorToString func(legacy.Text) (legacy.Text, error)
	IsPending     func(error) bool
}

// Called only after Page_Load has read the nine fields for exact action goadd.
// Validation failures return normally to the captcha/recent-users page tail;
// validation exceptions escape instead of entering the later write catch.
func ProcessWAPRegistrationSubmission(s *WAPRegistrationState, p WAPRegistrationSubmissionSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	need := func(ok bool, edge string) {
		if !ok {
			panic(wapBookActionFailure{registrationPending(edge)})
		}
	}
	t := legacy.TextFromString
	if textEqual(s.IsClose, "4") {
		need(p.NewInviteBLL != nil, "new user_regcode_BLL")
		owner := wapBookActionMust(p.NewInviteBLL(s.RegistrationInstanceName))
		if wapNullModelReference(owner) {
			return legacy.ErrCLRNullString
		}
		need(p.InviteUserID != nil, "user_regcode.GetUserid")
		s.RegCodeUserID = wapBookActionMust(p.InviteUserID(owner, s.RegCode))
	}
	if !textEqual(s.SMSAllReg, "") || !(textEqual(s.IsClose, "0") || textEqual(s.IsClose, "3") || textEqual(s.IsClose, "4")) {
		s.INFO = t("CLOSE")
		return nil
	}
	if textEqual(s.IsClose, "4") && s.RegCodeUserID != 0 {
		s.INFO = t("REGCODEERR")
		return nil
	}
	parse := p.ParseInt64
	if parse == nil {
		parse = legacy.ParseCLRInt64ZhCN
	}
	interval := wapBookActionMust(parse(s.CheckIPTime))
	need(p.CheckIPTime != nil, "isCheckIPTime")
	if wapBookActionMust(p.CheckIPTime(interval)) {
		s.INFO = t("WAITING")
		return nil
	}
	for _, field := range []legacy.Text{s.Username, s.Nickname, s.Password, s.Email, s.Code} {
		if textEqual(wapBookActionMust(wapPersonalEditTrim(field)), "") {
			s.INFO = t("NULL")
			return nil
		}
	}
	if !textEqual(s.RegUserCheckCode, "1") {
		prefix := wapBookActionMust(wapBookViewContentSubstring(s.CodeSource, 0, 4))
		if !wapPersonalEditEqual(s.Code, prefix) {
			s.INFO = t("CHECKERR")
			return nil
		}
	} else {
		getCode := func() *WAPLoadTailObject {
			need(p.Session != nil, "Page.Session")
			session := wapBookActionMust(p.Session())
			if session == nil {
				panic(wapBookActionFailure{legacy.ErrCLRNullString})
			}
			need(session.Get != nil, "Session[CheckCode]")
			return wapBookActionMust(session.Get(t("CheckCode")))
		}
		if getCode() == nil {
			s.INFO = t("CHECKERR")
			return nil
		}
		// The second indexer evaluation is intentional, not a cached first read.
		code := getCode()
		if code == nil {
			return legacy.ErrCLRNullString
		}
		need(code.ToString != nil, "Session[CheckCode].ToString")
		if !wapPersonalEditEqual(wapBookActionMust(code.ToString()), s.Code) {
			s.INFO = t("CHECKERR")
			return nil
		}
	}
	if s.MinimumLength > 0 {
		if s.Username == nil {
			return legacy.ErrCLRNullString
		}
		if int64(len(s.Username)) < s.MinimumLength {
			s.INFO = t("MAXLEN")
			return nil
		}
	}
	isNotChinese := p.IsNotChinese
	if isNotChinese == nil {
		isNotChinese = legacy.CLRIsNotChineseZhCN
	}
	if !wapBookActionMust(isNotChinese(s.Username)) {
		s.INFO = t("NOTENORNUM")
		return nil
	}
	need(p.IndexOf != nil, "culture filter.IndexOf")
	if wapBookActionMust(p.IndexOf(concatWAPGateText(t("|"), s.Filter, t("|")), concatWAPGateText(t("|"), s.Username, t("|")))) >= 0 {
		s.INFO = t("HASEXISTUSERNAME")
		return nil
	}
	owner := s.BLL
	if wapNullModelReference(owner) {
		return legacy.ErrCLRNullString
	}
	need(p.UsernameExists != nil, "MainBll.isHasExistUsername")
	if wapBookActionMust(p.UsernameExists(owner, s.Username)) {
		s.INFO = t("HASEXISTUSERNAME")
		return nil
	}
	owner = s.BLL
	if wapNullModelReference(owner) {
		return legacy.ErrCLRNullString
	}
	need(p.NicknameExists != nil, "MainBll.isHasExistNickname")
	if wapBookActionMust(p.NicknameExists(owner, s.SiteID, s.Nickname)) {
		s.INFO = t("HASEXISTNICKNAME")
		return nil
	}
	need(p.Write != nil, "original registration write body")
	writeErr := func() (err error) {
		defer wapBookActionRecover(&err)
		return p.Write(s)
	}()
	if writeErr == nil {
		s.INFO = t("OK")
		return nil
	}
	if errors.Is(writeErr, ErrWAPRegistrationPending) || (p.IsPending != nil && p.IsPending(writeErr)) {
		return writeErr
	}
	need(p.ExceptionText != nil, "catch Exception.ToString")
	exception := wapBookActionMust(p.ExceptionText(writeErr))
	need(p.ErrorToString != nil, "catch WapTool.ErrorToString")
	s.ERROR = wapBookActionMust(p.ErrorToString(exception))
	return nil
}
