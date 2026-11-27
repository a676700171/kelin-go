package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPRegistrationPending = errors.New("original WapReg dependency is pending")

type WAPRegistrationState struct {
	*WAPLoadBodyState
	RegistrationInstanceName, CheckIPTime, RegUserCheckCode, SMSAllReg, SMSAllRegID legacy.Text
	INFO, ERROR, EmailInfo, Action, License                                         legacy.Text
	Username, Nickname, Password, Mobile, Sex, Email, Code, CodeSource              legacy.Text
	IsClose, Remark, RegCode, Filter, CheckCodeInfo                                 legacy.Text
	RegCodeUserID, MinimumLength                                                    int64
	SMS                                                                             *WAPSMSRegModel
	RecentUsers                                                                     []*WAPUserModel
}

func registrationPending(edge string) error {
	return fmt.Errorf("%w: %s", ErrWAPRegistrationPending, edge)
}

func NewWAPRegistrationState(config func(legacy.Text) (legacy.Text, error)) (*WAPRegistrationState, error) {
	s := &WAPRegistrationState{}
	if config == nil {
		return s, registrationPending("constructor configuration")
	}
	for _, field := range []struct {
		key string
		out *legacy.Text
	}{
		{"InstanceName", &s.RegistrationInstanceName}, {"KL_CheckIPTime", &s.CheckIPTime},
		{"KL_RegUser_CheckCode", &s.RegUserCheckCode}, {"KL_SMS_ALLREG", &s.SMSAllReg},
		{"KL_SMS_ALLREG_ID", &s.SMSAllRegID},
	} {
		value, err := config(legacy.TextFromString(field.key))
		if err != nil {
			return s, err
		}
		*field.out = value
	}
	for _, field := range []*legacy.Text{&s.INFO, &s.ERROR, &s.EmailInfo, &s.Action, &s.License,
		&s.Username, &s.Nickname, &s.Password, &s.Mobile, &s.Email, &s.Code, &s.CodeSource,
		&s.Remark, &s.RegCode, &s.Filter, &s.CheckCodeInfo} {
		*field = legacy.TextFromString("")
	}
	s.Sex, s.IsClose = legacy.TextFromString("0"), legacy.TextFromString("0")
	s.WAPLoadBodyState = newWAPBaseState()
	return s, nil
}

type WAPRegistrationPageSteps struct {
	NewDomainBLL func(legacy.Text) (any, error)
	Domain       func(any, int64) (*WAPAdminDomainModel, error)
	NewSMSBLL    func(legacy.Text) (any, error)
	SMS          func(any, legacy.Text) (*WAPSMSRegModel, error)
	FormatInt64  func(int64) (legacy.Text, error)
	RequestValue func(legacy.Text) (legacy.Text, error)
	// Owns the original invitation/validation/write sequence and its limited
	// write catch. An unbound submission must fail, not call the partial facade.
	ProcessSubmission func(*WAPRegistrationState) error
	RecentUsers       func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int64) ([]*WAPUserModel, error)
}

// Base Load creates the sole R, CSS, WML and SID before the derived event.
// A close-page return is not permission to continue registration Page_Load.
func LoadWAPRegistration(s *WAPRegistrationState, base WAPHomepageSteps, page WAPRegistrationPageSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPRegistrationPage(s, page)
}

// This event never reloads PageWap, creates a second random, visits, logs in,
// renders chrome or sends mail. Submission binding is separately required.
func LoadWAPRegistrationPage(s *WAPRegistrationState, p WAPRegistrationPageSteps) (err error) {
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
	if s.SMSAllReg == nil {
		s.SMSAllReg = t("")
	}
	need(p.NewDomainBLL != nil, "new DomainName_BLL")
	domainOwner := wapBookActionMust(p.NewDomainBLL(s.RegistrationInstanceName))
	if wapNullModelReference(domainOwner) {
		return legacy.ErrCLRNullString
	}
	need(p.Domain != nil, "DomainName.GetModel")
	domain := wapBookActionMust(p.Domain(domainOwner, 1))
	if domain == nil {
		return legacy.ErrCLRNullString
	}
	s.MinimumLength, s.Filter = domain.Length, domain.Filter
	need(p.NewSMSBLL != nil, "new wap_sms_reg_BLL")
	smsOwner := wapBookActionMust(p.NewSMSBLL(s.RegistrationInstanceName))
	if wapNullModelReference(smsOwner) {
		return legacy.ErrCLRNullString
	}
	need(p.SMS != nil, "wap_sms_reg.GetModel")
	s.SMS = wapBookActionMust(p.SMS(smsOwner, s.SiteID))
	if s.SMS != nil {
		format := p.FormatInt64
		if format == nil {
			format = legacy.FormatCLRMembershipInt64ZhCN
		}
		s.IsClose = wapBookActionMust(format(s.SMS.IsClose))
		if s.SMS == nil {
			return legacy.ErrCLRNullString
		}
		s.Remark = s.SMS.Remark
	}
	if s.SMS == nil {
		// The original absent-row branch does not update page isclose/remark.
		s.SMS = &WAPSMSRegModel{IsClose: 1, CheckCode: t(""), FirstName: t("\u65b0\u4f1a\u5458"), MyOrder: t("")}
	}
	request := func(name string) legacy.Text {
		need(p.RequestValue != nil, "GetRequestValue "+name)
		return wapBookActionMust(p.RequestValue(t(name)))
	}
	s.Action = request("action")
	s.License = request("lice")
	if textEqual(s.Action, "goadd") {
		for _, field := range []struct {
			name string
			out  *legacy.Text
		}{{"tousername", &s.Username}, {"tonickname", &s.Nickname}, {"topassword", &s.Password},
			{"tomobile", &s.Mobile}, {"tosex", &s.Sex}, {"toemail", &s.Email},
			{"codecheck", &s.Code}, {"codechecks", &s.CodeSource}, {"regcode", &s.RegCode}} {
			*field.out = request(field.name)
		}
		need(p.ProcessSubmission != nil, "original submission")
		if err := p.ProcessSubmission(s); err != nil {
			return err
		}
	}
	if textEqual(s.RegUserCheckCode, "1") {
		s.CheckCodeInfo = concatWAPGateText(t(`<img src="`), s.HTTPStart, t("admin/CreatImage.aspx?r="), s.R, t(`" alt="."/>`))
	} else {
		s.CheckCodeInfo = wapBookActionMust(wapBookViewContentSubstring(s.R, 0, 4))
	}
	if textEqual(s.IsClose, "1") || textEqual(s.IsClose, "3") || !textEqual(s.SMSAllReg, "") {
		owner := s.BLL
		if wapNullModelReference(owner) {
			return legacy.ErrCLRNullString
		}
		need(p.RecentUsers != nil, "MainBll.GetUserListVo")
		s.RecentUsers = wapBookActionMust(p.RecentUsers(owner, 8, 1, concatWAPGateText(t("siteid="), s.SiteID), t("*"), t("userid"), 8, 1))
	}
	return nil
}
