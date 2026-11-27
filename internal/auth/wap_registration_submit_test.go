package auth

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

// Controlled source-contract tests, not native Page_Load or database receipts.
type registrationSubmitProbe struct {
	s                *WAPRegistrationState
	p                WAPRegistrationSubmissionSteps
	events           []string
	fail             string
	failure          error
	inviteOwner      any
	mainOwner        any
	inviteID         int64
	waiting          bool
	characters       bool
	filterIndex      int
	usernameExists   bool
	nicknameExists   bool
	sessionReads     int
	sessionObjects   [2]*WAPLoadTailObject
	exception, error legacy.Text
}

func newRegistrationSubmitProbe(t *testing.T) *registrationSubmitProbe {
	t.Helper()
	x := legacy.TextFromString
	s, err := NewWAPRegistrationState(func(legacy.Text) (legacy.Text, error) { return x("instance"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.SiteID, s.UserID, s.SID = x("1000"), x("old-user"), x("old-sid")
	s.IsClose, s.SMSAllReg, s.CheckIPTime, s.RegUserCheckCode = x("0"), x(""), x("0"), x("0")
	s.Username, s.Nickname, s.Password = x("RawName9"), x(" raw nickname "), x(" raw password ")
	s.Email, s.Code, s.CodeSource = x(" raw email "), x("1234"), x("1234suffix")
	s.Mobile, s.Sex, s.RegCode, s.Filter = nil, nil, x(" raw invite "), x("blocked|other")
	s.INFO, s.ERROR = x("before-info"), x("before-error")
	q := &registrationSubmitProbe{s: s, failure: errors.New("submission dependency failure"), characters: true, filterIndex: -1,
		inviteOwner: &struct{ name string }{"invite"}, mainOwner: &struct{ name string }{"main"},
		exception: legacy.Text{0xd800, 0, 0xdc00}, error: legacy.Text{0xdc00, 0, 0xd800}}
	s.BLL = q.mainOwner
	q.sessionObjects[0] = &WAPLoadTailObject{ToString: func() (legacy.Text, error) {
		t.Fatal("first Session object must not be converted")
		return nil, nil
	}}
	q.sessionObjects[1] = &WAPLoadTailObject{ToString: func() (legacy.Text, error) {
		return s.Code, q.hit("session-string")
	}}
	q.p = WAPRegistrationSubmissionSteps{
		NewInviteBLL: func(instance legacy.Text) (any, error) {
			if instance.String() != "instance" {
				t.Fatal("invitation constructor lost the derived instance")
			}
			return q.inviteOwner, q.hit("new-invite")
		},
		InviteUserID: func(owner any, code legacy.Text) (int64, error) {
			if owner != q.inviteOwner || !reflect.DeepEqual(code, s.RegCode) {
				t.Fatal("invitation receiver or raw argument changed")
			}
			return q.inviteID, q.hit("invite")
		},
		ParseInt64: func(value legacy.Text) (int64, error) {
			if err := q.hit("parse"); err != nil {
				return 0, err
			}
			return legacy.ParseCLRInt64ZhCN(value)
		},
		CheckIPTime: func(value int64) (bool, error) {
			want, err := legacy.ParseCLRInt64ZhCN(s.CheckIPTime)
			if err != nil || value != want {
				t.Fatal("CheckIPTime did not receive the parsed original value")
			}
			return q.waiting, q.hit("ip")
		},
		Session: func() (*WAPLoadTailSession, error) {
			q.sessionReads++
			n := q.sessionReads
			if n > 2 {
				t.Fatal("extra Session property read")
			}
			if err := q.hit("session:" + string(rune('0'+n))); err != nil {
				return nil, err
			}
			return &WAPLoadTailSession{Get: func(key legacy.Text) (*WAPLoadTailObject, error) {
				if key.String() != "CheckCode" {
					t.Fatal("wrong Session key")
				}
				return q.sessionObjects[n-1], q.hit("session-get:" + string(rune('0'+n)))
			}}, nil
		},
		IsNotChinese: func(value legacy.Text) (bool, error) {
			if !reflect.DeepEqual(value, s.Username) {
				t.Fatal("character helper received rewritten username")
			}
			return q.characters, q.hit("characters")
		},
		IndexOf: func(source, value legacy.Text) (int, error) {
			if !reflect.DeepEqual(source, concatWAPGateText(x("|"), s.Filter, x("|"))) || !reflect.DeepEqual(value, concatWAPGateText(x("|"), s.Username, x("|"))) {
				t.Fatal("culture filter received split, trimmed or lowercased text")
			}
			return q.filterIndex, q.hit("filter")
		},
		UsernameExists: func(owner any, value legacy.Text) (bool, error) {
			if owner != q.mainOwner || !reflect.DeepEqual(value, s.Username) {
				t.Fatal("global username lookup receiver/argument changed")
			}
			return q.usernameExists, q.hit("username")
		},
		NicknameExists: func(owner any, site, name legacy.Text) (bool, error) {
			if owner != q.mainOwner || !reflect.DeepEqual(site, s.SiteID) || !reflect.DeepEqual(name, s.Nickname) {
				t.Fatal("site nickname lookup receiver/arguments changed")
			}
			return q.nicknameExists, q.hit("nickname")
		},
		Write: func(current *WAPRegistrationState) error {
			if current != s {
				t.Fatal("Write lost the live registration frame")
			}
			s.UserID = x("77")
			return q.hit("write")
		},
		ExceptionText: func(err error) (legacy.Text, error) {
			if !errors.Is(err, q.failure) {
				t.Fatal("catch received a substituted exception")
			}
			return q.exception, q.hit("exception")
		},
		ErrorToString: func(value legacy.Text) (legacy.Text, error) {
			if !reflect.DeepEqual(value, q.exception) {
				t.Fatal("exception text lost its raw UTF-16 units")
			}
			return q.error, q.hit("error-text")
		},
	}
	return q
}

func (q *registrationSubmitProbe) hit(event string) error {
	q.events = append(q.events, event)
	if q.fail == event {
		return q.failure
	}
	return nil
}

func (q *registrationSubmitProbe) assert(t *testing.T, info string, events ...string) {
	t.Helper()
	if err := ProcessWAPRegistrationSubmission(q.s, q.p); err != nil {
		t.Fatal(err)
	}
	if q.s.INFO.String() != info || !slices.Equal(q.events, events) {
		t.Fatal("branch or operation order", q.s.INFO.String(), q.events, info, events)
	}
}

func registrationSubmitFields(s *WAPRegistrationState) []legacy.Text {
	out := []legacy.Text{s.Username, s.Nickname, s.Password, s.Mobile, s.Sex, s.Email, s.Code, s.CodeSource, s.RegCode}
	for i := range out {
		out[i] = slices.Clone(out[i])
	}
	return out
}

func TestWAPRegistrationSubmissionInvitationAndClosePriority(t *testing.T) {
	for _, mode := range []string{"0", "1", "2", "3", "4", "unknown"} {
		for _, global := range []string{"", "all"} {
			q := newRegistrationSubmitProbe(t)
			q.s.IsClose, q.s.SMSAllReg = legacy.TextFromString(mode), legacy.TextFromString(global)
			q.inviteID, q.waiting = -1, true
			want, events := "CLOSE", []string{}
			if mode == "4" {
				events = append(events, "new-invite", "invite")
			}
			if global == "" && (mode == "0" || mode == "3") {
				want, events = "WAITING", append(events, "parse", "ip")
			} else if global == "" && mode == "4" {
				want = "REGCODEERR"
			}
			q.assert(t, want, events...)
			if mode == "4" && q.s.RegCodeUserID != -1 {
				t.Fatal("invitation assignment was delayed past CLOSE")
			}
		}
	}
	for _, id := range []int64{-1, 0, 1} {
		q := newRegistrationSubmitProbe(t)
		q.s.IsClose, q.inviteID, q.waiting = legacy.TextFromString("4"), id, true
		if id == 0 {
			q.assert(t, "WAITING", "new-invite", "invite", "parse", "ip")
		} else {
			q.assert(t, "REGCODEERR", "new-invite", "invite")
		}
	}
	q := newRegistrationSubmitProbe(t)
	q.s.IsClose, q.s.SMSAllReg, q.fail = legacy.TextFromString("4"), legacy.TextFromString("all"), "invite"
	q.s.RegCodeUserID = 91
	if err := ProcessWAPRegistrationSubmission(q.s, q.p); !errors.Is(err, q.failure) || q.s.RegCodeUserID != 91 || q.s.INFO.String() != "before-info" || q.s.ERROR.String() != "before-error" {
		t.Fatal("invitation exception entered CLOSE/catch", err)
	}
	q = newRegistrationSubmitProbe(t)
	q.s.SMSAllReg, q.p = nil, WAPRegistrationSubmissionSteps{}
	q.assert(t, "CLOSE")
}

func TestWAPRegistrationSubmissionIPAndFiveTrimShortCircuit(t *testing.T) {
	for _, interval := range []string{"0", "-7", " 12 "} {
		q := newRegistrationSubmitProbe(t)
		q.s.CheckIPTime, q.s.Username, q.waiting = legacy.TextFromString(interval), nil, true
		q.assert(t, "WAITING", "parse", "ip")
	}
	for field := 0; field < 5; field++ {
		for _, null := range []bool{false, true} {
			q := newRegistrationSubmitProbe(t)
			fields := []*legacy.Text{&q.s.Username, &q.s.Nickname, &q.s.Password, &q.s.Email, &q.s.Code}
			for i := field; i < len(fields); i++ {
				*fields[i] = nil
			}
			if !null {
				*fields[field] = legacy.Text{0x3000, 0x2000, '\t'}
			}
			q.s.CodeSource, q.p.Session, q.p.IsNotChinese = nil, nil, nil
			before := registrationSubmitFields(q.s)
			err := ProcessWAPRegistrationSubmission(q.s, q.p)
			if null && (!errors.Is(err, legacy.ErrCLRNullString) || q.s.INFO.String() != "before-info") || !null && (err != nil || q.s.INFO.String() != "NULL") {
				t.Fatal("Trim null/empty priority", field, null, err, q.s.INFO.String())
			}
			if !slices.Equal(q.events, []string{"parse", "ip"}) || !reflect.DeepEqual(before, registrationSubmitFields(q.s)) || q.s.ERROR.String() != "before-error" {
				t.Fatal("Trim rewrote a field or evaluated an unreached edge", field, q.events)
			}
		}
	}
}

func TestWAPRegistrationSubmissionTextCaptchaRawUTF16AndRange(t *testing.T) {
	for _, source := range []legacy.Text{nil, legacy.TextFromString("123"), legacy.TextFromString("9999rest")} {
		q := newRegistrationSubmitProbe(t)
		q.s.CodeSource, q.s.MinimumLength = source, 999
		err := ProcessWAPRegistrationSubmission(q.s, q.p)
		if source == nil {
			if !errors.Is(err, legacy.ErrCLRNullString) {
				t.Fatal(err)
			}
		} else if len(source) < 4 {
			var typed *WAPBookViewContentError
			if !errors.As(err, &typed) || typed.CLRType() != "System.ArgumentOutOfRangeException" || typed.Parameter != "length" {
				t.Fatal(err)
			}
		} else if err != nil || q.s.INFO.String() != "CHECKERR" {
			t.Fatal("captcha mismatch lost priority over length", err, q.s.INFO.String())
		}
		if !slices.Equal(q.events, []string{"parse", "ip"}) || q.s.ERROR.String() != "before-error" {
			t.Fatal("pre-write captcha exception was swallowed", q.events)
		}
	}
	q := newRegistrationSubmitProbe(t)
	q.s.Code = legacy.Text{0xd800, 0, 0xdc00, 1}
	q.s.CodeSource = append(slices.Clone(q.s.Code), 'x')
	q.s.Nickname = legacy.Text{' ', 0xd800, 0, 0xdc00, ' '}
	before := registrationSubmitFields(q.s)
	q.assert(t, "OK", "parse", "ip", "characters", "filter", "username", "nickname", "write")
	if !reflect.DeepEqual(before, registrationSubmitFields(q.s)) || q.sessionReads != 0 {
		t.Fatal("raw submission fields changed or text mode accessed Session")
	}
	q = newRegistrationSubmitProbe(t)
	q.s.Code, q.s.CodeSource = legacy.TextFromString(" 1234 "), legacy.TextFromString("1234suffix")
	q.assert(t, "CHECKERR", "parse", "ip")
}

func TestWAPRegistrationSubmissionImageCaptchaTwoLiveSessionReads(t *testing.T) {
	for _, kind := range []string{"first-null", "second-null", "string-null", "mismatch", "success"} {
		q := newRegistrationSubmitProbe(t)
		q.s.RegUserCheckCode, q.s.CodeSource = legacy.TextFromString("1"), nil
		q.s.Code = legacy.Text{0xd800, 0, 0xdc00, 1}
		if kind == "first-null" {
			q.sessionObjects[0] = nil
		} else if kind == "second-null" {
			q.sessionObjects[1] = nil
		} else if kind == "string-null" || kind == "mismatch" {
			q.sessionObjects[1].ToString = func() (legacy.Text, error) {
				var result legacy.Text
				if kind == "mismatch" {
					result = legacy.Text{0xfffd, 0, 0xfffd, 1}
				}
				return result, q.hit("session-string")
			}
		}
		err := ProcessWAPRegistrationSubmission(q.s, q.p)
		want := []string{"parse", "ip", "session:1", "session-get:1"}
		info := "CHECKERR"
		if kind != "first-null" {
			want = append(want, "session:2", "session-get:2")
		}
		if kind != "first-null" && kind != "second-null" {
			want = append(want, "session-string")
		}
		if kind == "success" {
			want = append(want, "characters", "filter", "username", "nickname", "write")
			info = "OK"
		} else if kind == "second-null" {
			info = "before-info"
		}
		if kind == "second-null" && !errors.Is(err, legacy.ErrCLRNullString) || kind != "second-null" && err != nil || q.s.INFO.String() != info || !slices.Equal(q.events, want) {
			t.Fatal(kind, err, q.s.INFO.String(), q.events, want)
		}
	}
	for _, stop := range []string{"session:1", "session-get:1", "session:2", "session-get:2", "session-string"} {
		q := newRegistrationSubmitProbe(t)
		q.s.RegUserCheckCode, q.fail = legacy.TextFromString("1"), stop
		err := ProcessWAPRegistrationSubmission(q.s, q.p)
		if !errors.Is(err, q.failure) || q.s.INFO.String() != "before-info" || q.s.ERROR.String() != "before-error" || q.events[len(q.events)-1] != stop {
			t.Fatal("Session error entered write catch", stop, err, q.events)
		}
	}
	for _, missing := range []string{"session", "null-session", "indexer", "string"} {
		q := newRegistrationSubmitProbe(t)
		q.s.RegUserCheckCode = legacy.TextFromString("1")
		want := []string{"parse", "ip"}
		switch missing {
		case "session":
			q.p.Session = nil
		case "null-session":
			q.p.Session = func() (*WAPLoadTailSession, error) { return nil, q.hit("session:1") }
			want = append(want, "session:1")
		case "indexer":
			q.p.Session = func() (*WAPLoadTailSession, error) { return &WAPLoadTailSession{}, q.hit("session:1") }
			want = append(want, "session:1")
		case "string":
			q.sessionObjects[1].ToString = nil
			want = append(want, "session:1", "session-get:1", "session:2", "session-get:2")
		}
		err := ProcessWAPRegistrationSubmission(q.s, q.p)
		wantErr := ErrWAPRegistrationPending
		if missing == "null-session" {
			wantErr = legacy.ErrCLRNullString
		}
		if !errors.Is(err, wantErr) || !slices.Equal(q.events, want) || q.s.INFO.String() != "before-info" || q.s.ERROR.String() != "before-error" {
			t.Fatal("missing Session edge fabricated CHECKERR or entered catch", missing, err, q.events)
		}
	}
}

func TestWAPRegistrationSubmissionLengthCharactersFilterAndNames(t *testing.T) {
	for _, minimum := range []int64{-1, 0, 2, 3} {
		q := newRegistrationSubmitProbe(t)
		q.s.Username, q.s.MinimumLength = legacy.Text{0xd83d, 0xde00}, minimum
		if minimum == 3 {
			q.assert(t, "MAXLEN", "parse", "ip")
		} else {
			q.assert(t, "OK", "parse", "ip", "characters", "filter", "username", "nickname", "write")
		}
	}
	for _, edge := range []string{"characters", "filter", "username", "nickname"} {
		q := newRegistrationSubmitProbe(t)
		want, events := "NOTENORNUM", []string{"parse", "ip", "characters"}
		switch edge {
		case "characters":
			q.characters = false
		case "filter":
			q.filterIndex, want = 0, "HASEXISTUSERNAME"
			events = append(events, "filter")
		case "username":
			q.usernameExists, want = true, "HASEXISTUSERNAME"
			events = append(events, "filter", "username")
		case "nickname":
			q.nicknameExists, want = true, "HASEXISTNICKNAME"
			events = append(events, "filter", "username", "nickname")
		}
		q.assert(t, want, events...)
	}
	q := newRegistrationSubmitProbe(t)
	first, second := q.mainOwner, &struct{ name string }{"replacement"}
	q.p.UsernameExists = func(owner any, name legacy.Text) (bool, error) {
		if owner != first || !slices.Equal(name, q.s.Username) {
			t.Fatal("first Main receiver changed")
		}
		q.s.BLL, q.s.SiteID, q.s.Nickname = second, legacy.TextFromString("2000"), legacy.Text{0xd800}
		return false, q.hit("username")
	}
	q.p.NicknameExists = func(owner any, site, name legacy.Text) (bool, error) {
		if owner != second || site.String() != "2000" || !slices.Equal(name, legacy.Text{0xd800}) {
			t.Fatal("nickname lookup cached first Main receiver or old arguments")
		}
		return true, q.hit("nickname")
	}
	q.assert(t, "HASEXISTNICKNAME", "parse", "ip", "characters", "filter", "username", "nickname")
	q = newRegistrationSubmitProbe(t)
	q.s.Username, q.s.Filter, q.usernameExists = legacy.TextFromString(" RawName9 "), nil, true
	q.assert(t, "HASEXISTUSERNAME", "parse", "ip", "characters", "filter", "username")
}

func TestWAPRegistrationSubmissionPreWriteErrorsDoNotEnterCatch(t *testing.T) {
	full := []string{"new-invite", "invite", "parse", "ip", "characters", "filter", "username", "nickname"}
	for _, stop := range full {
		q := newRegistrationSubmitProbe(t)
		q.s.IsClose, q.fail = legacy.TextFromString("4"), stop
		err := ProcessWAPRegistrationSubmission(q.s, q.p)
		if !errors.Is(err, q.failure) || !slices.Equal(q.events, full[:slices.Index(full, stop)+1]) || q.s.INFO.String() != "before-info" || q.s.ERROR.String() != "before-error" || q.s.UserID.String() != "old-user" {
			t.Fatal(stop, err, q.events)
		}
	}
	q := newRegistrationSubmitProbe(t)
	q.s.CheckIPTime, q.p.ParseInt64 = legacy.TextFromString("not-an-integer"), nil
	if err := ProcessWAPRegistrationSubmission(q.s, q.p); err == nil || len(q.events) != 0 || q.s.ERROR.String() != "before-error" {
		t.Fatal("default Parse error was skipped or swallowed", err, q.events)
	}
	for _, missing := range []string{"filter", "username", "nickname", "write"} {
		q = newRegistrationSubmitProbe(t)
		switch missing {
		case "filter":
			q.p.IndexOf = nil
		case "username":
			q.p.UsernameExists = nil
		case "nickname":
			q.p.NicknameExists = nil
		case "write":
			q.p.Write = nil
		}
		if err := ProcessWAPRegistrationSubmission(q.s, q.p); !errors.Is(err, ErrWAPRegistrationPending) || q.s.ERROR.String() != "before-error" || slices.Contains(q.events, "exception") || q.s.UserID.String() != "old-user" {
			t.Fatal("missing dependency fabricated success or entered catch", missing, err, q.events)
		}
	}
	q = newRegistrationSubmitProbe(t)
	q.s.BLL = (*int)(nil)
	if err := ProcessWAPRegistrationSubmission(q.s, q.p); !errors.Is(err, legacy.ErrCLRNullString) || !slices.Equal(q.events, []string{"parse", "ip", "characters", "filter"}) {
		t.Fatal("typed-null Main invoked a dependency", err, q.events)
	}
	q = newRegistrationSubmitProbe(t)
	q.s.IsClose, q.inviteOwner = legacy.TextFromString("4"), (*int)(nil)
	if err := ProcessWAPRegistrationSubmission(q.s, q.p); !errors.Is(err, legacy.ErrCLRNullString) || !slices.Equal(q.events, []string{"new-invite"}) || q.s.ERROR.String() != "before-error" {
		t.Fatal("typed-null invitation receiver invoked GetUserid", err, q.events)
	}
}

func TestWAPRegistrationSubmissionLimitedWriteCatchPreservesPartialState(t *testing.T) {
	for _, kind := range []string{"ordinary", "pending", "custom-pending", "exception-failure", "error-text-failure", "missing-exception", "missing-error-text"} {
		q := newRegistrationSubmitProbe(t)
		frame, wml, css, sid := q.s.WAPLoadBodyState, q.s.WML, q.s.CSS, slices.Clone(q.s.SID)
		writeErr := q.failure
		if kind == "pending" {
			writeErr = registrationPending("native write domain")
		} else if kind == "custom-pending" {
			q.p.IsPending = func(err error) bool { return errors.Is(err, q.failure) }
		}
		q.p.Write = func(s *WAPRegistrationState) error {
			if s != q.s {
				t.Fatal("write frame changed")
			}
			s.UserID = legacy.TextFromString("77")
			q.hit("write")
			return writeErr
		}
		switch kind {
		case "exception-failure":
			q.fail = "exception"
		case "error-text-failure":
			q.fail = "error-text"
		case "missing-exception":
			q.p.ExceptionText = nil
		case "missing-error-text":
			q.p.ErrorToString = nil
		}
		err := ProcessWAPRegistrationSubmission(q.s, q.p)
		want := []string{"parse", "ip", "characters", "filter", "username", "nickname", "write"}
		if kind != "pending" && kind != "custom-pending" && kind != "missing-exception" {
			want = append(want, "exception")
		}
		if kind == "ordinary" || kind == "error-text-failure" {
			want = append(want, "error-text")
		}
		if kind == "ordinary" {
			if err != nil || !reflect.DeepEqual(q.s.ERROR, q.error) {
				t.Fatal("limited catch did not preserve raw error text", err, q.s.ERROR)
			}
		} else if err == nil || q.s.ERROR.String() != "before-error" {
			t.Fatal("pending/formatter failure was swallowed or overwrote ERROR", kind, err)
		}
		if (kind == "pending" || kind == "custom-pending") && !errors.Is(err, writeErr) {
			t.Fatal("write Pending was substituted", kind, err)
		}
		if (kind == "exception-failure" || kind == "error-text-failure") && !errors.Is(err, q.failure) {
			t.Fatal("formatter error changed", kind, err)
		}
		if !slices.Equal(q.events, want) || q.s.UserID.String() != "77" || q.s.INFO.String() != "before-info" || q.s.WAPLoadBodyState != frame || q.s.WML != wml || q.s.CSS != css || !slices.Equal(q.s.SID, sid) {
			t.Fatal("catch rolled back committed prefix, rebuilt WML/SID or set OK", kind, q.events)
		}
	}
}

func TestWAPRegistrationSubmissionSuccessAndNullFrame(t *testing.T) {
	q := newRegistrationSubmitProbe(t)
	frame, wml, css, sid := q.s.WAPLoadBodyState, q.s.WML, q.s.CSS, slices.Clone(q.s.SID)
	before := registrationSubmitFields(q.s)
	q.p.ExceptionText, q.p.ErrorToString = nil, nil
	q.assert(t, "OK", "parse", "ip", "characters", "filter", "username", "nickname", "write")
	if q.s.UserID.String() != "77" || q.s.ERROR.String() != "before-error" || !reflect.DeepEqual(before, registrationSubmitFields(q.s)) || q.s.WAPLoadBodyState != frame || q.s.WML != wml || q.s.CSS != css || !slices.Equal(q.s.SID, sid) {
		t.Fatal("success normalized fields, cleared ERROR or rebuilt the base frame")
	}
	for _, s := range []*WAPRegistrationState{nil, {}, {WAPLoadBodyState: &WAPLoadBodyState{}}} {
		if err := ProcessWAPRegistrationSubmission(s, WAPRegistrationSubmissionSteps{}); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("null frame reached dependency checks", err)
		}
	}
}

func TestWAPRegistrationSubmissionTypedFailuresStayInTheirCatchDomain(t *testing.T) {
	for _, write := range []bool{false, true} {
		q := newRegistrationSubmitProbe(t)
		if write {
			q.p.Write = func(s *WAPRegistrationState) error {
				s.UserID = legacy.TextFromString("77")
				q.hit("write")
				panic(wapBookActionFailure{q.failure})
			}
		} else {
			q.p.IsNotChinese = func(legacy.Text) (bool, error) {
				q.hit("characters")
				panic(wapBookActionFailure{q.failure})
			}
		}
		err := ProcessWAPRegistrationSubmission(q.s, q.p)
		if write {
			if err != nil || !reflect.DeepEqual(q.s.ERROR, q.error) || q.s.UserID.String() != "77" || !slices.Equal(q.events, []string{"parse", "ip", "characters", "filter", "username", "nickname", "write", "exception", "error-text"}) {
				t.Fatal("typed write exception bypassed the limited catch", err, q.events)
			}
		} else if !errors.Is(err, q.failure) || q.s.ERROR.String() != "before-error" || !slices.Equal(q.events, []string{"parse", "ip", "characters"}) {
			t.Fatal("typed validation exception entered the write catch", err, q.events)
		}
	}
}
