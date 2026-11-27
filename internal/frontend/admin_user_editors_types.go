package frontend

import (
	"context"
	"net/http"
)

const (
	AdminUserModifyPath     = "/admin/user-modify.html"
	AdminUserAddPath        = "/admin/add-user.html"
	AdminUserEditorsCSSPath = "/Template/unified/kelin-admin-user-editors.css"
	AdminUserEditorsJSPath  = "/Template/unified/kelin-admin-user-editors.js"
	AdminUserEditorsVersion = "20261117-original-user-editors-v1"
)

type AdminUserEditorOption struct{ Value, Label string }

// Values are the real OpenData -> LoadCard projection, not a user/card merge
// guessed by the renderer. Passwords are never read from stored user records.
type AdminUserModifyFields struct {
	UserID, Username, Nickname                                                     string
	Role, Identity, AccessExpiry, ChangeDate                                       string
	RMB, Money, Experience, BankMoney, Medals                                      string
	Sex, Age, Height, Weight, Constellation, Hobby, MaritalStatus                  string
	City, QQ, Remark, PhoneModel                                                   string
	Company, RealName, Occupation, Telephone, Mobile, Email                        string
	Website, Address, PostalCode, BusinessScope, IdentityNumber, Bank, BankAccount string
	RegisteredAt, LastLoginAt, LastLoginIP, LoginSeconds, LockState                string
}

type AdminUserModifyView struct {
	SiteID, ClassID, CSRF, UpdateMode string
	Fields                            AdminUserModifyFields
	Identities                        []AdminUserEditorOption
	RenameURL, IdentityManagementURL  string
	Message, ExecutionMilliseconds    string
	ShowAlert                         bool
}

type AdminUserModifyResult struct {
	Status      int
	View        AdminUserModifyView
	SetCookies  []string
	RedirectURL string
}

// This service owns GET/POST admission, target lookup, exact CheckUserRight,
// server validation, expiry/user/card partial writes, receipts and navigation.
// Submit names bt_ok and bt_return retain the original independent branches.
type AdminUserModifyPageService interface {
	LoadAdminUserModifyPage(context.Context, *http.Request) (AdminUserModifyResult, error)
}

type AdminUserAddOutcome string

const (
	AdminUserAddPasswordRequired AdminUserAddOutcome = "PASSWORD_REQUIRED"
	AdminUserAddPasswordRejected AdminUserAddOutcome = "PASSWORD_REJECTED"
	AdminUserAddForm             AdminUserAddOutcome = "FORM"
	AdminUserAddCreated          AdminUserAddOutcome = "OK"
	AdminUserAddWaiting          AdminUserAddOutcome = "WAITING"
	AdminUserAddRequired         AdminUserAddOutcome = "NULL"
	AdminUserAddCaptchaError     AdminUserAddOutcome = "CHECKERR"
	AdminUserAddUsernameFormat   AdminUserAddOutcome = "NOTENORNUM"
	AdminUserAddUsernameLength   AdminUserAddOutcome = "MAXLEN"
	AdminUserAddUsernameExists   AdminUserAddOutcome = "HASEXISTUSERNAME"
	AdminUserAddNicknameExists   AdminUserAddOutcome = "HASEXISTNICKNAME"
)

// Password is only the current admin submission. The original admin control
// is text, unlike public WapReg. Never populate it from a persisted credential.
type AdminUserAddFormFields struct {
	SiteID, Username, Nickname, Password, Email, Sex string
	VerificationCode, Challenge, CSRF, Referral      string
	CaptchaText                                      string
	CaptchaImage                                     *BookViewImage
}

// CreatedPassword is a one-response receipt of the current successful admin
// submission, never an existing account password/hash. MailResult is the real
// mail outcome; renderers do not dispatch mail or imply successful delivery.
type AdminUserAddReceipt struct {
	Username, UserID, CreatedPassword, Email, MailResult string
	SiteName, SiteURL                                    string
}

type AdminUserAddView struct {
	PageContext
	Outcome                               AdminUserAddOutcome
	ErrorText                             string
	WaitingSeconds, MinimumUsernameLength string
	RegisterOwnerURL                      string
	PasswordPrompt                        *MemberPasswordPrompt
	Form                                  *AdminUserAddFormFields
	Receipt                               *AdminUserAddReceipt
	CustomLayout                          *NativePageLayout
}

type AdminUserAddResult struct {
	Status      int
	View        AdminUserAddView
	SetCookies  []string
	RedirectURL string
}

// The backend explicitly supplies RegisterOwnerURL only for the actual
// managerlvl 00 / version 0 or 1 branch. No display-side role inference.
type AdminUserAddPageService interface {
	LoadAdminUserAddPage(context.Context, *http.Request) (AdminUserAddResult, error)
}
