package auth

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type needAdminOriginalState struct {
	SiteID, UserID, IP, Password, Role legacy.Text
	HasUser                            bool `json:"has_user"`
	HasBLL                             bool `json:"has_bll"`
}
type needAdminOriginalEvent struct {
	Stage   string
	Details json.RawMessage
	State   needAdminOriginalState
}
type needAdminOriginalInput struct {
	Name, SiteID, UserID, IP, Submitted, Flag, Code, Role, Password, URL, Visit, Show, Failure legacy.Text
	SecondPassword                                                                             legacy.Text `json:"second_password"`
	SecondCode                                                                                 legacy.Text `json:"second_code"`
	UserNull                                                                                   bool        `json:"user_null"`
	BLLNull                                                                                    bool        `json:"bll_null"`
	PasswordMutates                                                                            bool        `json:"password_mutates"`
	CodeMutates                                                                                bool        `json:"code_mutates"`
	VisitMutates                                                                               bool        `json:"visit_mutates"`
	FailureOrdinal                                                                             int         `json:"failure_ordinal"`
}
type needAdminOriginalCase struct {
	Name  string
	Input needAdminOriginalInput
	Error struct {
		Exception, Terminal  *string
		Controlled, Original bool
	}
	Events        []needAdminOriginalEvent
	State         needAdminOriginalState
	Completed     bool
	PasswordReads int `json:"password_reads"`
	CodeReads     int `json:"code_reads"`
}

func TestNeedWAPPasswordToAdminOriginalWholeMethod(t *testing.T) {
	f, err := os.Open("testdata/csharp_wap_need_password_admin.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	data, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(data)) != "109FF89350AD6AB101770DF82DB89D828F665836EE2AFC1E65D2DC8FADCC87BE" {
		t.Fatal("original password receipt hash")
	}
	var receipt struct {
		Version    int
		WebsiteSHA string `json:"website_sha256"`
		ClassSHA   string `json:"class_sha256"`
		Audit      struct {
			Instructions, Catches int
			SHA                   string `json:"il_sha256_utf8"`
		}
		Cases []needAdminOriginalCase
	}
	if err := json.Unmarshal(data, &receipt); err != nil {
		t.Fatal(err)
	}
	if receipt.Version != 1 || receipt.WebsiteSHA != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" || receipt.ClassSHA != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || receipt.Audit.Instructions != 344 || receipt.Audit.Catches != 0 || receipt.Audit.SHA != "F43C6926C0091DBE3ED52C3566BB69A3A11676042437DF6B2D1AE12259C0A7F1" || len(receipt.Cases) != 55 {
		t.Fatal("original whole password IL identity/count")
	}
	culture := WAPCultureSteps{}
	if os.Getenv("KELIN_TEST_NLS_TABLE") != "" {
		culture = testRuntimeWAPCulture(t)
	}
	for _, c := range receipt.Cases {
		t.Run(c.Name, func(t *testing.T) {
			if culture.IndexOf == nil && strings.Contains(c.Input.Flag.String(), "\u00ad") {
				t.Skip("linguistic case requires private CLR resource")
			}
			needAdminOriginalReplay(t, c, culture)
		})
	}
}

func needAdminOriginalReplay(t *testing.T, c needAdminOriginalCase, culture WAPCultureSteps) {
	in := c.Input
	user := NewWAPUserModel()
	user.Password = in.Password
	user.ManagerLevel = in.Role
	var bll any = &struct{}{}
	if in.BLLNull {
		bll = nil
	}
	s := &WAPLoadBodyState{SIDReadState: &SIDReadState{SiteID: in.SiteID, UserID: in.UserID}, IP: in.IP, User: user, BLL: bll}
	if in.UserNull {
		s.User = nil
	}
	snapshot := func() needAdminOriginalState {
		v := needAdminOriginalState{SiteID: s.SiteID, UserID: s.UserID, IP: s.IP, HasUser: !wapNullModelReference(s.User), HasBLL: !wapNullModelReference(s.BLL)}
		if v.HasUser {
			v.Password = s.User.(*WAPUserModel).Password
			v.Role = s.User.(*WAPUserModel).ManagerLevel
		}
		return v
	}
	events := []needAdminOriginalEvent{}
	failures, passwords, codes := 0, 0, 0
	event := func(stage string, details any) error {
		events = append(events, needAdminOriginalEvent{stage, viewPreludeJSON(t, details), snapshot()})
		if stage == in.Failure.String() {
			failures++
			if failures == in.FailureOrdinal {
				return &managerActionProbeError{Stage: stage}
			}
		}
		return nil
	}
	mode := func(stage string, value legacy.Text) error {
		if textEqual(value, "terminal") {
			return &managerActionProbeError{Stage: stage, Terminal: true}
		}
		if textEqual(value, "throw") {
			return &managerActionProbeError{Stage: stage}
		}
		return nil
	}
	p := WAPNeedPasswordToAdminSteps{}
	field := func(name string, value func() legacy.Text) func() (legacy.Text, error) {
		return func() (legacy.Text, error) {
			if e := event("field", map[string]any{"name": name}); e != nil {
				return nil, e
			}
			return value(), nil
		}
	}
	p.SiteID = field("siteid", func() legacy.Text { return s.SiteID })
	p.UserID = field("userid", func() legacy.Text { return s.UserID })
	p.IP = field("IP", func() legacy.Text { return s.IP })
	p.User = func() (any, error) {
		if e := event("field", map[string]any{"name": "userVo"}); e != nil {
			return nil, e
		}
		return s.User, nil
	}
	p.MainBLL = func() (any, error) {
		if e := event("field", map[string]any{"name": "MainBll"}); e != nil {
			return nil, e
		}
		return s.BLL, nil
	}
	p.Visit = func(value legacy.Text) error {
		if e := event("visit", map[string]any{"value": value, "mode": in.Visit.String()}); e != nil {
			return e
		}
		if e := mode("visit", in.Visit); e != nil {
			return e
		}
		if in.VisitMutates {
			s.UserID = legacy.TextFromString("23")
			return event("controlled-visit-mutation", map[string]any{"userid": s.UserID})
		}
		return nil
	}
	p.Request = func(name legacy.Text) (legacy.Text, error) {
		if e := event("request", map[string]any{"name": name}); e != nil {
			return nil, e
		}
		if e := event("request-completed", map[string]any{"value": in.Submitted}); e != nil {
			return nil, e
		}
		return in.Submitted, nil
	}
	p.Flag = func(site, id, ip legacy.Text) (legacy.Text, error) {
		if e := event("flag", map[string]any{"site": site, "id": id, "ip": ip}); e != nil {
			return nil, e
		}
		if e := event("flag-completed", map[string]any{"value": in.Flag}); e != nil {
			return nil, e
		}
		return in.Flag, nil
	}
	p.CheckCode = func() (legacy.Text, error) {
		if e := event("code", map[string]any{}); e != nil {
			return nil, e
		}
		codes++
		value := in.Code
		if in.CodeMutates && codes > 1 {
			value = in.SecondCode
		}
		if e := event("code-completed", map[string]any{"value": value}); e != nil {
			return nil, e
		}
		return value, nil
	}
	p.ManagerLevel = func(user any) (legacy.Text, error) {
		if e := event("level", map[string]any{"receiver_null": wapNullModelReference(user)}); e != nil {
			return nil, e
		}
		if wapNullModelReference(user) {
			return nil, legacy.ErrCLRNullString
		}
		value := user.(*WAPUserModel).ManagerLevel
		if e := event("level-completed", map[string]any{"value": value}); e != nil {
			return nil, e
		}
		return value, nil
	}
	p.Password = func(user any) (legacy.Text, error) {
		if e := event("password", map[string]any{"receiver_null": wapNullModelReference(user)}); e != nil {
			return nil, e
		}
		if wapNullModelReference(user) {
			return nil, legacy.ErrCLRNullString
		}
		passwords++
		if in.PasswordMutates && passwords == 2 {
			user.(*WAPUserModel).Password = in.SecondPassword
			if e := event("controlled-password-mutation", map[string]any{"value": in.SecondPassword}); e != nil {
				return nil, e
			}
		}
		value := user.(*WAPUserModel).Password
		if e := event("password-completed", map[string]any{"value": value}); e != nil {
			return nil, e
		}
		return value, nil
	}
	p.MD5 = func(value legacy.Text) (legacy.Text, error) {
		if e := event("md5", map[string]any{"value": value}); e != nil {
			return nil, e
		}
		result, e := legacy.MD5Text(value)
		if e != nil {
			return nil, e
		}
		if e := event("md5-completed", map[string]any{"value": result}); e != nil {
			return nil, e
		}
		return result, nil
	}
	p.Lower = func(value legacy.Text) (legacy.Text, error) {
		if e := event("lower", map[string]any{"value": value}); e != nil {
			return nil, e
		}
		result, e := legacy.CLRLowerZhCN(value)
		if e != nil {
			return nil, e
		}
		if e := event("lower-completed", map[string]any{"value": result}); e != nil {
			return nil, e
		}
		return result, nil
	}
	p.UpdateSQL = func(bll any, sql legacy.Text) (int64, error) {
		if e := event("update", map[string]any{"receiver_null": wapNullModelReference(bll), "sql": sql}); e != nil {
			return 0, e
		}
		if wapNullModelReference(bll) {
			return 0, legacy.ErrCLRNullString
		}
		if e := event("update-completed", map[string]any{"result": 0}); e != nil {
			return 0, e
		}
		return 0, nil
	}
	p.IndexOf = func(source, value legacy.Text) (int, error) {
		if e := event("index", map[string]any{"source": source, "value": value}); e != nil {
			return 0, e
		}
		if source == nil {
			return 0, legacy.ErrCLRNullString
		}
		result := 0
		var e error
		if culture.IndexOf != nil {
			result, e = culture.IndexOf(source, value)
		} else {
			result = wapBookListIndexOfForBodyTest(t, source, value)
		}
		if e != nil {
			return 0, e
		}
		if e := event("index-completed", map[string]any{"result": result}); e != nil {
			return 0, e
		}
		return result, nil
	}
	p.URLQuery = func() (legacy.Text, error) {
		if e := event("url", map[string]any{}); e != nil {
			return nil, e
		}
		if e := event("url-completed", map[string]any{"value": in.URL}); e != nil {
			return nil, e
		}
		return in.URL, nil
	}
	p.ShowNeedPassword = func(message, back legacy.Text) error {
		if e := event("show", map[string]any{"message": message, "back": back, "mode": in.Show.String()}); e != nil {
			return e
		}
		return mode("show", in.Show)
	}
	err := NeedWAPPasswordToAdmin(p)
	var exception, terminal *string
	controlled, original := false, false
	if err != nil {
		var probe *managerActionProbeError
		if errors.As(err, &probe) {
			name := "System.InvalidOperationException"
			controlled = true
			if probe.Terminal {
				name = "LegacyWapNeedPasswordAdminOracle+Terminal"
				terminal = &probe.Stage
				controlled = false
			}
			exception = &name
		} else {
			name := "System.NullReferenceException"
			if errors.Is(err, legacy.ErrCLRMD5ArgumentNull) {
				name = "System.ArgumentNullException"
			} else if !errors.Is(err, legacy.ErrCLRNullString) {
				t.Fatalf("unexpected original error: %v", err)
			}
			exception = &name
			original = true
		}
	}
	viewPreludeEqual(t, struct {
		Exception, Terminal  *string
		Controlled, Original bool
	}{exception, terminal, controlled, original}, c.Error, "need admin original error")
	if (err == nil) != c.Completed || passwords != c.PasswordReads || codes != c.CodeReads {
		t.Fatalf("admin read/completion counts got password=%d code=%d", passwords, codes)
	}
	want := []needAdminOriginalEvent{}
	for _, e := range c.Events {
		if e.Stage == "level" || e.Stage == "password" || e.Stage == "update" {
			var d struct {
				ReceiverNull bool `json:"receiver_null"`
			}
			if err := json.Unmarshal(e.Details, &d); err != nil {
				t.Fatal(err)
			}
			if d.ReceiverNull {
				continue
			}
		}
		want = append(want, e)
	}
	viewPreludeEqual(t, events, want, "need admin original events")
	viewPreludeEqual(t, snapshot(), c.State, "need admin final frame")
}
