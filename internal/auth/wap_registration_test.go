package auth

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPRegistrationConstructorOriginalOrder(t *testing.T) {
	keys := []string{"InstanceName", "KL_CheckIPTime", "KL_RegUser_CheckCode", "KL_SMS_ALLREG", "KL_SMS_ALLREG_ID"}
	stop := errors.New("configuration failure")
	for fail := 0; fail <= len(keys); fail++ {
		var seen []string
		s, err := NewWAPRegistrationState(func(key legacy.Text) (legacy.Text, error) {
			seen = append(seen, key.String())
			if len(seen) == fail {
				return nil, stop
			}
			if key.String() == "KL_SMS_ALLREG" {
				return nil, nil
			}
			return legacy.TextFromString("saved:" + key.String()), nil
		})
		if fail > 0 {
			if !errors.Is(err, stop) || !slices.Equal(seen, keys[:fail]) || s.WAPLoadBodyState != nil || s.INFO != nil {
				t.Fatal("constructor failed to retain its original prefix", fail, err, seen)
			}
			continue
		}
		if err != nil || !slices.Equal(seen, keys) || s.SMSAllReg != nil || s.Sex.String() != "0" || s.IsClose.String() != "0" {
			t.Fatal("constructor configuration/defaults", err, seen)
		}
		if s.WML == nil || s.Class == nil || s.CSS == nil || s.User == nil || s.Random != nil || len(s.R) != 0 || s.Body != nil || s.Children != nil || s.SMS != nil || s.RecentUsers != nil {
			t.Fatal("registration constructor loaded a page or acquired homepage state")
		}
		for _, value := range []legacy.Text{s.INFO, s.ERROR, s.EmailInfo, s.Action, s.License, s.Username, s.Nickname, s.Password, s.Mobile, s.Email, s.Code, s.CodeSource, s.Remark, s.RegCode, s.Filter, s.CheckCodeInfo} {
			if value == nil || len(value) != 0 {
				t.Fatal("original empty String became nil or nonempty")
			}
		}
	}
	if s, err := NewWAPRegistrationState(nil); !errors.Is(err, ErrWAPRegistrationPending) || s.WAPLoadBodyState != nil {
		t.Fatal("missing constructor binding fabricated a base frame", err)
	}
}

type registrationPageProbe struct {
	s       *WAPRegistrationState
	p       WAPRegistrationPageSteps
	events  []string
	values  map[string]legacy.Text
	sms     *WAPSMSRegModel
	stop    string
	failure error
}

func newRegistrationPageProbe(t *testing.T) *registrationPageProbe {
	t.Helper()
	x := legacy.TextFromString
	s, err := NewWAPRegistrationState(func(legacy.Text) (legacy.Text, error) { return x("saved"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.SiteID, s.R, s.SID, s.HTTPStart = x("1000"), x("54321"), x("member-5-266-0-0-320"), x("/root/")
	s.SMSAllReg, s.RegUserCheckCode = x(""), x("0")
	main := &struct{ name string }{"main"}
	s.BLL = main
	q := &registrationPageProbe{s: s, sms: &WAPSMSRegModel{IsClose: 0, Remark: x("database remark")}, values: map[string]legacy.Text{}, failure: errors.New("page dependency failure")}
	domainOwner, smsOwner := &struct{ name string }{"domain"}, &struct{ name string }{"sms"}
	hit := func(event string) error {
		q.events = append(q.events, event)
		if q.stop == event {
			return q.failure
		}
		return nil
	}
	q.p = WAPRegistrationPageSteps{
		NewDomainBLL: func(instance legacy.Text) (any, error) {
			if instance.String() != "saved" {
				t.Fatal("domain instance changed")
			}
			return domainOwner, hit("new-domain")
		},
		Domain: func(owner any, id int64) (*WAPAdminDomainModel, error) {
			if owner != domainOwner || id != 1 {
				t.Fatal("domain receiver/key changed")
			}
			return &WAPAdminDomainModel{Length: 3, Filter: x("root|system")}, hit("domain")
		},
		NewSMSBLL: func(instance legacy.Text) (any, error) {
			if instance.String() != "saved" {
				t.Fatal("sms instance changed")
			}
			return smsOwner, hit("new-sms")
		},
		SMS: func(owner any, site legacy.Text) (*WAPSMSRegModel, error) {
			if owner != smsOwner || site.String() != "1000" {
				t.Fatal("sms receiver/key changed")
			}
			return q.sms, hit("sms")
		},
		FormatInt64: func(value int64) (legacy.Text, error) { return x(fmt.Sprint(value)), hit("format") },
		RequestValue: func(name legacy.Text) (legacy.Text, error) {
			v, exists := q.values[name.String()]
			if !exists {
				v = x("")
			}
			return v, hit("request:" + name.String())
		},
		ProcessSubmission: func(current *WAPRegistrationState) error {
			if current != s {
				t.Fatal("submission lost live frame")
			}
			s.INFO = x("CHECKERR")
			return hit("submission")
		},
		RecentUsers: func(owner any, top, page int64, where, fields, key legacy.Text, size, order int64) ([]*WAPUserModel, error) {
			if owner != main || top != 8 || page != 1 || where.String() != "siteid=1000" || fields.String() != "*" || key.String() != "userid" || size != 8 || order != 1 {
				t.Fatal("original GetUserListVo arguments changed")
			}
			return []*WAPUserModel{{UserID: 77}}, hit("recent")
		},
	}
	return q
}

// Source-contract cases, not new C# runtime receipts or registration writes.
func TestWAPRegistrationPageOriginalInitializationAndTail(t *testing.T) {
	for _, mode := range []int64{-1, 0, 1, 2, 3, 4} {
		for _, global := range []string{"", "all"} {
			for _, image := range []bool{false, true} {
				q := newRegistrationPageProbe(t)
				q.sms.IsClose, q.s.SMSAllReg = mode, legacy.TextFromString(global)
				if image {
					q.s.RegUserCheckCode, q.s.R = legacy.TextFromString("1"), nil
				}
				frame, wml, css, sid, r := q.s.WAPLoadBodyState, q.s.WML, q.s.CSS, q.s.SID, q.s.R
				if err := LoadWAPRegistrationPage(q.s, q.p); err != nil {
					t.Fatal(mode, global, image, err)
				}
				wantEvents := []string{"new-domain", "domain", "new-sms", "sms", "format", "request:action", "request:lice"}
				recent := mode == 1 || mode == 3 || global != ""
				if recent {
					wantEvents = append(wantEvents, "recent")
				}
				if !slices.Equal(q.events, wantEvents) || (q.s.RecentUsers != nil) != recent || q.s.MinimumLength != 3 || q.s.Filter.String() != "root|system" || q.s.SMS != q.sms || q.s.IsClose.String() != fmt.Sprint(mode) || q.s.Remark.String() != "database remark" {
					t.Fatal("configuration/order/recent mismatch", mode, q.events)
				}
				wantCode := "5432"
				if image {
					wantCode = `<img src="/root/admin/CreatImage.aspx?r=" alt="."/>`
				}
				if q.s.CheckCodeInfo.String() != wantCode || q.s.WAPLoadBodyState != frame || q.s.WML != wml || q.s.CSS != css || !slices.Equal(q.s.SID, sid) || !reflect.DeepEqual(q.s.R, r) {
					t.Fatal("tail fabricated state or changed the base random")
				}
			}
		}
	}
	q := newRegistrationPageProbe(t)
	q.sms, q.s.SMSAllReg = nil, nil
	if err := LoadWAPRegistrationPage(q.s, q.p); err != nil {
		t.Fatal(err)
	}
	if q.s.IsClose.String() != "0" || q.s.Remark.String() != "" || q.s.SMS.IsClose != 1 || q.s.SMS.FirstName.String() != "\u65b0\u4f1a\u5458" || q.s.SMS.Remark != nil || q.s.RecentUsers != nil || q.s.SMSAllReg == nil || slices.Contains(q.events, "format") {
		t.Fatal("absent SMS row was confused with page defaults", q.s)
	}
}

func TestWAPRegistrationPageSubmissionPrefixAndErrors(t *testing.T) {
	fields := []string{"action", "lice", "tousername", "tonickname", "topassword", "tomobile", "tosex", "toemail", "codecheck", "codechecks", "regcode"}
	for _, stop := range append([]string{"", "submission", "recent"}, func() []string {
		out := []string{}
		for _, f := range fields {
			out = append(out, "request:"+f)
		}
		return out
	}()...) {
		q := newRegistrationPageProbe(t)
		q.sms.IsClose, q.stop = 1, stop
		for _, f := range fields {
			q.values[f] = legacy.TextFromString(f)
		}
		q.values["action"] = legacy.TextFromString("goadd")
		q.values["tonickname"] = legacy.Text{0xd800, 0, 0xdc00}
		err := LoadWAPRegistrationPage(q.s, q.p)
		want := []string{"new-domain", "domain", "new-sms", "sms", "format"}
		for _, f := range fields {
			want = append(want, "request:"+f)
		}
		want = append(want, "submission", "recent")
		if stop != "" {
			want = want[:slices.Index(want, stop)+1]
		}
		if !slices.Equal(q.events, want) || (stop == "" && err != nil) || (stop != "" && !errors.Is(err, q.failure)) {
			t.Fatal(stop, err, q.events, want)
		}
		if stop == "request:lice" && (q.s.Action.String() != "goadd" || q.s.License.String() != "") {
			t.Fatal("action assignment was delayed until after lice")
		}
		if stop == "submission" && (q.s.INFO.String() != "CHECKERR" || len(q.s.CheckCodeInfo) != 0) {
			t.Fatal("submission error rolled back state or continued into tail")
		}
		if stop == "" && !slices.Equal(q.s.Nickname, q.values["tonickname"]) {
			t.Fatal("form values lost UTF-16 units")
		}
	}
	q := newRegistrationPageProbe(t)
	q.values["action"], q.p.ProcessSubmission = legacy.TextFromString("goadd"), nil
	if err := LoadWAPRegistrationPage(q.s, q.p); !errors.Is(err, ErrWAPRegistrationPending) || q.s.CheckCodeInfo.String() != "" {
		t.Fatal("unbound submission fabricated an ordinary response", err)
	}
	for _, value := range []legacy.Text{nil, legacy.TextFromString("123")} {
		q = newRegistrationPageProbe(t)
		q.s.R, q.sms.IsClose = value, 1
		err := LoadWAPRegistrationPage(q.s, q.p)
		if err == nil || slices.Contains(q.events, "recent") {
			t.Fatal("substring failure reached recent list")
		}
		if value == nil && !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
		if value != nil {
			var typed *WAPBookViewContentError
			if !errors.As(err, &typed) || typed.CLRType() != "System.ArgumentOutOfRangeException" || typed.Parameter != "length" {
				t.Fatal(err)
			}
		}
	}
}

func TestWAPRegistrationLifecycleStopsBeforeDerivedEvent(t *testing.T) {
	for _, closed := range []bool{false, true} {
		q := newRegistrationPageProbe(t)
		base := WAPHomepageSteps{}
		ends := 0
		if closed {
			base.Bootstrap.CloseTip = func() (legacy.Text, error) { return legacy.TextFromString("closed"), nil }
			base.Body.Response = func() (*WAPPageResponse, error) {
				return &WAPPageResponse{Set: func(WAPResponseProperty) error { return nil }, Write: func(legacy.Text) error { return nil }, End: func() error { ends++; return nil }}, nil
			}
		}
		err := LoadWAPRegistration(q.s, base, q.p)
		if closed && (err != nil || ends != 1) || !closed && !errors.Is(err, ErrWAPBootstrapPending) || len(q.events) != 0 {
			t.Fatal("base error/terminal success entered derived registration", closed, ends, err, q.events)
		}
	}
}
