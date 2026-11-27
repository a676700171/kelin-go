package auth

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/legacy"
)

type SIDWriter interface {
	SetUserSID(context.Context, int64, int64, string) error
}

// MobileUA maps the existing wap2_mobile_UA model, not a replacement schema.
// Version and IsModify retain the model's null default for empty/NULL columns.
// AddTime is the original wall-clock DateTime, interpreted in Asia/Shanghai.
type MobileUA struct {
	ID, WidthPX, HeightPX, IsCheck, UserID, SiteID, Rand, ShowIndex int64
	NameCN, NameEN, Mode, Series, OSystem, Remark                   string
	Version, IsModify                                               *string
	AddTime                                                         time.Time
}

type MobileUAs interface {
	FindMobileUA(context.Context, int64) (*MobileUA, error)
}

// WAPUserInput comes from an already restored PageWap context and account lookup.
// SiteID stays textual until the database call, preserving leading zeroes in SID.
type WAPUserInput struct {
	Account                                        *Account
	Password, SiteID, Host, SaveSID, Ver, CS, Lang string
}

// WAPUserState is a page-state snapshot, NOT a Session backend. SID1 is the
// existing Session["sid1"] value; other Session keys are outside this operation.
// Cookies holds this step's response changes with the observed default options.
// Applying these changes to a real ASP.NET-compatible session is still pending.
type WAPUserState struct {
	Info                                   Info
	SID, SID2, SessID, MyUA, Width, WMLSID string
	SID1                                   *string
	Cookies                                []legacy.SIDCookie
}

// WAPSessionStep ports only WapLogin.checkUser, not Page_Load or full login.
// Dependencies are explicit to preserve and test partial failures in order.
type WAPSessionStep struct {
	Writer SIDWriter
	UA     MobileUAs
	Nonce  func() int
	Now    func() time.Time
}

var ErrLegacySiteID = errors.New("legacy siteid Int64.Parse failure")

func (s WAPSessionStep) CheckUser(ctx context.Context, in WAPUserInput, state *WAPUserState) error {
	if state == nil || s.Writer == nil || s.UA == nil || s.Nonce == nil || s.Now == nil {
		return errors.New("WAP session-step dependencies are missing")
	}
	a := in.Account
	if a == nil {
		state.Info = NotExist
		return nil
	}
	if !legacy.WAPPasswordMatches(a.Password, in.Password) {
		state.Info = PassErr
	}
	if a.LockUser == 1 {
		state.Info = UserLock
	}
	if state.Info != "" {
		return nil
	}

	nonce := s.Nonce()
	if nonce < 5000 || nonce >= 99999 {
		return errors.New("WAP nonce source violated Random.Next bounds")
	}
	digest, err := legacy.WAPSessionDigest(a.UserID, a.Password)
	if err != nil {
		return err
	}
	state.SessID = digest
	token, err := legacy.EncodeSIDPayload(in.SiteID + "_" + strconv.Itoa(nonce) + "_" + strconv.FormatInt(a.UserID, 10) + "_0_" + digest)
	if err != nil {
		return err
	}
	siteID, numeric := legacy.ParseNumeric(in.SiteID)
	if !numeric {
		return ErrLegacySiteID
	}
	if err := s.Writer.SetUserSID(ctx, siteID, a.UserID, digest); err != nil {
		return err
	}
	// No transaction: the original SID write survives a subsequent UA failure.
	if id, numeric := legacy.ParseNumeric(a.MailServerUserName); numeric {
		ua, err := s.UA.FindMobileUA(ctx, id)
		if err != nil {
			return err
		}
		if ua != nil {
			state.MyUA = a.MailServerUserName
			state.Width = strconv.FormatInt(ua.WidthPX, 10)
		}
	}
	state.Info = OK
	state.SID2 = "-" + in.Ver + "-" + in.CS + "-" + in.Lang + "-" + state.MyUA + "-" + state.Width
	state.SID = token + state.SID2
	if in.SaveSID != "1" {
		expires, err := legacy.AddLegacyYear(s.Now())
		if err != nil {
			return err
		}
		state.Cookies = append(state.Cookies, legacy.SIDCookie{Name: "sid" + strings.SplitN(in.Host, ".", 2)[0], Value: state.SID, Expires: &expires})
		// Do not clear an existing Session["sid1"] in this branch.
	} else {
		state.Cookies = append(state.Cookies, legacy.SIDCookie{Name: "sid" + in.SiteID, Value: ""})
		state.SID1 = &token
		state.SID = state.SID2
	}
	state.WMLSID = state.SID
	state.Info = OK
	return nil
}
