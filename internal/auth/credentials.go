package auth

import (
	"context"
	"errors"
	"strings"

	"kelin-go/internal/legacy"
)

type Info string

const (
	OK       Info = "OK"
	IDNull   Info = "IDNULL"
	PassNull Info = "PASSNULL"
	NotExist Info = "NOTEXIST"
	PassErr  Info = "PASSERR"
	UserLock Info = "USERLOCK"
	MaxLogin Info = "MAXLOGIN"
)

// These are original database field values, not a new user table or role model.
type Account struct {
	UserID             int64
	SiteID             int64
	Username           string
	Password           string
	ManagerLevel       string
	LockUser           int64
	MailServerUserName string
	SIDTimeOut         string
	Profile            *UserModel // Full original admin DAL model, nil for WAP's five-column query.
}

type Accounts interface {
	FindWAPByID(context.Context, int64, int64) (*Account, error)
	FindWAPByName(context.Context, int64, string) (*Account, error)
	FindAdminByName(context.Context, string) (*Account, error)
}

type Attempts interface {
	ReadFlag(context.Context, int64, int64, string) (string, error)
	WriteFlag(context.Context, int64, int64, string, string) error
}

// WAPInput contains values AFTER PageWap.GetRequestValue / ToHtm and name cleanup.
// Raw HTTP fields must never be passed here until that upstream pipeline is restored.
type WAPInput struct {
	SiteID        int64
	CurrentUserID int64
	IP            string
	LoginName     string
	Password      string
	LoginLimit    int
}

// Decision is a credential-stage outcome, not a completed login or HTTP response.
type Decision struct {
	Info    Info
	Account *Account
}

type Credentials struct {
	Accounts Accounts
	Attempts Attempts
}

func (s Credentials) CheckWAP(ctx context.Context, in WAPInput) (Decision, error) {
	if s.Accounts == nil || s.Attempts == nil {
		return Decision{}, errors.New("credential dependencies are missing")
	}
	// The original reads even with a disabled limit, and counts attempts before
	// empty-field checks. It does not reset the counter after a correct password.
	flag, err := s.Attempts.ReadFlag(ctx, in.SiteID, in.CurrentUserID, in.IP)
	if err != nil {
		return Decision{}, err
	}
	var info Info
	if in.LoginLimit > 0 {
		if strings.Count(flag, "~") >= in.LoginLimit {
			info = MaxLogin
		} else if err = s.Attempts.WriteFlag(ctx, in.SiteID, in.CurrentUserID, in.IP, flag+"~,"); err != nil {
			return Decision{}, err
		}
	}
	if in.LoginName == "" {
		info = IDNull
	}
	if in.Password == "" {
		info = PassNull
	}
	if info != "" {
		return Decision{Info: info}, nil
	}
	var account *Account
	if id, numeric := legacy.ParseNumeric(in.LoginName); numeric {
		account, err = s.Accounts.FindWAPByID(ctx, in.SiteID, id)
		if err != nil {
			return Decision{}, err
		}
	}
	if account == nil {
		account, err = s.Accounts.FindWAPByName(ctx, in.SiteID, in.LoginName)
		if err != nil {
			return Decision{}, err
		}
	}
	if account == nil {
		return Decision{Info: NotExist}, nil
	}
	info = OK
	if !legacy.WAPPasswordMatches(account.Password, in.Password) {
		info = PassErr
	}
	if account.LockUser == 1 {
		info = UserLock // Original lock result overrides a password mismatch.
	}
	if info != OK {
		return Decision{Info: info}, nil
	}
	return Decision{Info: OK, Account: account}, nil
}

// CheckAdmin stops BEFORE CAPTCHA, site-lock checks, Session writes and wap_log.
func (s Credentials) CheckAdmin(ctx context.Context, username, password string) (Decision, error) {
	if s.Accounts == nil {
		return Decision{}, errors.New("credential dependencies are missing")
	}
	a, err := s.Accounts.FindAdminByName(ctx, username)
	if err != nil {
		return Decision{}, err
	}
	if a == nil {
		return Decision{Info: NotExist}, nil
	}
	if !legacy.AdminPasswordMatches(a.Password, password) {
		return Decision{Info: PassErr}, nil
	}
	if a.LockUser == 1 {
		return Decision{Info: UserLock}, nil
	}
	return Decision{Info: OK, Account: a}, nil
}
