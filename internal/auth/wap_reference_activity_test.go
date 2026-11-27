package auth

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func activityFixture(values map[string]string) (*WAPReferenceActivityState, WAPReferenceActivityPageSteps, *[]string) {
	t := legacy.TextFromString
	s := NewWAPReferenceActivityState(t("captured-instance"))
	s.SiteID, s.UserID, s.ClassID, s.HTTPStart, s.Ver, s.Lang = t("1000"), t("1000"), t("0"), t("http://local/"), t("2"), t("0")
	s.Class = &WAPClassModel{}
	u := NewWAPUserModel()
	u.MaxPerPageDefault = 10
	s.Site = u
	log := []string{}
	owner := new(int)
	p := WAPReferenceActivityPageSteps{
		RequestValue: func(k legacy.Text) (legacy.Text, error) {
			log = append(log, "request:"+k.String())
			return t(values[k.String()]), nil
		},
		ToHtm:     func(v legacy.Text) (legacy.Text, error) { log = append(log, "tohtm"); return v, nil },
		URLDecode: func(v legacy.Text) (legacy.Text, error) { log = append(log, "decode"); return v, nil },
		URLtoWAP:  func(v legacy.Text) (legacy.Text, error) { log = append(log, "wap"); return v, nil },
		IsLogin:   func(v, b legacy.Text) error { log = append(log, "login:"+v.String()); return nil },
		NewLog:    func(v legacy.Text) (any, error) { log = append(log, "new:"+v.String()); return owner, nil },
		Count:     func(o any, v legacy.Text) (int32, error) { log = append(log, "count:"+v.String()); return 21, nil },
		PageLink: func(v, l legacy.Text, n, z, p int64, u legacy.Text) (legacy.Text, error) {
			log = append(log, "pager")
			return t("pager"), nil
		},
		List: func(o any, q WAPReferenceUserInfoListQuery) ([]*WAPReferenceActivityItem, error) {
			log = append(log, "list")
			return []*WAPReferenceActivityItem{{ID: 9}}, nil
		},
	}
	return s, p, &log
}

func TestWAPReferenceActivitySourceFlowAndSavedQuery(t *testing.T) {
	s, p, events := activityFixture(map[string]string{"action": "my", "touserid": "1000", "page": "2"})
	original := p.List
	p.List = func(owner any, q WAPReferenceUserInfoListQuery) ([]*WAPReferenceActivityItem, error) {
		if q.Size != 10 || q.Page != 2 || q.Total != 21 || q.Where.String() != " siteid=1000 and oper_type=1 and oper_userid=1000" || q.Fields.String() != "*" || q.Order.String() != "id" || q.Direction != 1 {
			t.Fatal(q)
		}
		return original(owner, q)
	}
	if err := LoadWAPReferenceActivityPage(s, p); err != nil {
		t.Fatal(err)
	}
	want := []string{"request:action", "request:touserid", "tohtm", "decode", "wap", "login:1000", "new:captured-instance", "request:getTotal", "count: siteid=1000 and oper_type=1 and oper_userid=1000", "request:page", "request:page", "pager", "list"}
	if !reflect.DeepEqual(*events, want) || s.Whos.String() != "\u6211\u7684" || s.Index != 10 || s.List[0].ID != 9 {
		t.Fatal(*events, s)
	}
}

func TestWAPReferenceActivityTargetAndFriendsGate(t *testing.T) {
	for _, tc := range []struct {
		action, target, user, condition, who string
		deny                                 bool
	}{
		{"friends", "1000", "1000", "siteid=1000 and oper_type=1 and oper_userid in(select frienduserid from wap_friends where siteid=1000 and friendtype=0 and userid=1000) ", "\u6211\u7684", false},
		{"friends", "01000", "1000", "", "TA", true},
		{"friends", "1001", "1000", "", "TA", true},
		{"FRIENDS", "1001", "1000", " siteid=1000 and oper_type=1 and oper_userid=1001", "TA", false},
		{"", "bad", "1000", " siteid=1000 and oper_type=1 and oper_userid=0", "TA", false},
		{"my", "1001", "1000", " siteid=1000 and oper_type=1 and oper_userid=1001", "TA", false},
	} {
		t.Run(tc.action+tc.target, func(t *testing.T) {
			s, p, events := activityFixture(map[string]string{"action": tc.action, "touserid": tc.target})
			s.UserID = legacy.TextFromString(tc.user)
			stop := errors.New("native response ended")
			p.ShowTip = func(message, back legacy.Text) error {
				if !strings.Contains(message.String(), "touserid=1000\">") || strings.Contains(message.String(), "sid=") {
					t.Fatal(message.String())
				}
				return stop
			}
			err := LoadWAPReferenceActivityPage(s, p)
			if tc.deny {
				if err != stop || len(*events) != 6 || s.Condition.String() != "" {
					t.Fatal(err, *events, s.Condition.String())
				}
				return
			}
			if err != nil || s.Condition.String() != tc.condition || s.Whos.String() != tc.who {
				t.Fatal(err, s.Condition.String(), s.Whos.String())
			}
		})
	}
}

func TestWAPReferenceActivitySuppliedZeroAndClassSize(t *testing.T) {
	s, p, _ := activityFixture(map[string]string{"touserid": "1000", "getTotal": "0"})
	s.Class.IsModel = 7
	p.Count = func(any, legacy.Text) (int32, error) { t.Fatal("supplied zero was recounted"); return 0, nil }
	p.List = func(_ any, q WAPReferenceUserInfoListQuery) ([]*WAPReferenceActivityItem, error) {
		if q.Size != 7 || q.Page != 0 || q.Total != 0 {
			t.Fatal(q)
		}
		return nil, nil
	}
	if err := LoadWAPReferenceActivityPage(s, p); err != nil || s.CurrentPage != 0 || s.Index != -7 {
		t.Fatal(err, s.CurrentPage, s.Index)
	}
}

func TestWAPReferenceActivityPartialAssignmentAndCatch(t *testing.T) {
	for _, stage := range []string{"request", "htm", "count", "parse-total", "parse-page", "check", "pager", "list"} {
		t.Run(stage, func(t *testing.T) {
			s, p, events := activityFixture(map[string]string{"touserid": "1000", "getTotal": "21", "page": "2"})
			bad := errors.New(stage)
			s.Action = legacy.TextFromString("prior-action")
			s.Total = 65
			s.CurrentPage = 67
			s.List = []*WAPReferenceActivityItem{{ID: 88}}
			p.ExceptionText = func(e error) (legacy.Text, error) {
				if e != bad {
					t.Fatal(e)
				}
				return legacy.TextFromString("native:" + stage), nil
			}
			p.ErrorToString = func(v legacy.Text) (legacy.Text, error) { return v, nil }
			switch stage {
			case "request":
				p.RequestValue = func(legacy.Text) (legacy.Text, error) { return nil, bad }
			case "htm":
				p.ToHtm = func(legacy.Text) (legacy.Text, error) { return nil, bad }
			case "count":
				original := p.RequestValue
				p.RequestValue = func(k legacy.Text) (legacy.Text, error) {
					if k.String() == "getTotal" {
						return legacy.Text{}, nil
					}
					return original(k)
				}
				p.Count = func(any, legacy.Text) (int32, error) { return 0, bad }
			case "parse-total":
				p.ParseInt64 = func(legacy.Text) (int64, error) { return 0, bad }
			case "parse-page":
				p.ParseInt32 = func(legacy.Text) (int32, error) { return 0, bad }
			case "check":
				p.CheckCurrentPage = func(int64, int64, int64) (int64, error) { return 0, bad }
			case "pager":
				p.PageLink = func(legacy.Text, legacy.Text, int64, int64, int64, legacy.Text) (legacy.Text, error) { return nil, bad }
			case "list":
				p.List = func(any, WAPReferenceUserInfoListQuery) ([]*WAPReferenceActivityItem, error) { return nil, bad }
			}
			err := LoadWAPReferenceActivityPage(s, p)
			if stage == "request" || stage == "htm" {
				if err != bad || s.ERROR.String() != "" {
					t.Fatal(err, s.ERROR)
				}
				if stage == "request" && s.Action.String() != "prior-action" {
					t.Fatal(s.Action)
				}
				return
			}
			if err != nil || s.ERROR.String() != "native:"+stage || s.List[0].ID != 88 {
				t.Fatal(err, s.ERROR, *events)
			}
			if (stage == "count" || stage == "parse-total") && s.Total != 65 {
				t.Fatal("failed total assignment", s.Total)
			}
			if stage == "parse-page" && s.CurrentPage != 67 {
				t.Fatal("failed page assignment", s.CurrentPage)
			}
			if stage == "check" && s.CurrentPage != 2 {
				t.Fatal("failed clamp assignment", s.CurrentPage)
			}
			if stage == "pager" && !strings.Contains(s.LinkURL.String(), "&amp;getTotal=21") {
				t.Fatal("lost raw pager", s.LinkURL)
			}
		})
	}
}

func TestWAPReferenceActivityDoesNotInventErrorOrBypassGuest(t *testing.T) {
	s, p, events := activityFixture(map[string]string{"touserid": "1000"})
	s.UserID = legacy.TextFromString("0")
	stop := errors.New("redirect")
	p.IsLogin = func(legacy.Text, legacy.Text) error { return stop }
	if err := LoadWAPReferenceActivityPage(s, p); err != stop || len(*events) != 5 {
		t.Fatal(err, *events)
	}
	s, p, _ = activityFixture(map[string]string{"touserid": "1000"})
	p.Count = func(any, legacy.Text) (int32, error) { return 0, errors.New("database failed") }
	if err := LoadWAPReferenceActivityPage(s, p); !errors.Is(err, ErrWAPReferenceActivityPending) || s.ERROR.String() != "" {
		t.Fatal(err, s.ERROR)
	}
}
