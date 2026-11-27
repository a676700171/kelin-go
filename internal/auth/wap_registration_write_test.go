package auth

import (
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

// The callbacks witness original source order, not SQL execution or native CLR.
type registrationWriteProbe struct {
	s          *WAPRegistrationState
	p          WAPRegistrationWriteSteps
	events     []string
	failAt     int
	failure    error
	values     map[string]legacy.Text
	reads      map[string]int
	remark     legacy.Text
	scalar     any
	identity   int64
	connection any
	queries    []legacy.Text
	owners     []any
	formats    []int64
	inserted   bool
	committed  int
	numeric    bool
	money      int64
	level      int64
}

func newRegistrationWriteProbe(t *testing.T) *registrationWriteProbe {
	t.Helper()
	x := legacy.TextFromString
	s, err := NewWAPRegistrationState(func(legacy.Text) (legacy.Text, error) { return x("instance"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.SiteID, s.UserID, s.SID, s.TJ = x("1000"), x("old-user"), x("old-sid"), x("23")
	s.Username, s.Nickname, s.Password = x("User9"), x("Nick"), x("pw")
	s.Sex, s.Mobile, s.Email, s.IP = x("1"), x("130"), x("mail"), x("127")
	s.IsClose, s.RegCode = x("4"), x(" raw'code ")
	s.INFO, s.ERROR = x("before-info"), x("before-error")
	s.Site, s.BLL = &struct{ name string }{"site"}, &struct{ name string }{"main"}
	q := &registrationWriteProbe{s: s, failure: errors.New("write dependency failure"), identity: 77, numeric: true, money: 5, level: 7,
		connection: &struct{ name string }{"connection"}, scalar: &struct{ name string }{"boxed identity"},
		remark: x("configured remark"), reads: map[string]int{}, values: map[string]legacy.Text{
			"Version": x("site-version"), "MailServerPassWord": x("09.00"), "MailServer": x("welcome body"),
			"nickname": x("Owner"), "sitename": x("Site"), "moneyregular": x("money-rule"),
			"lvlRegular": x("level-rule"), "sitemoneyname": x("\u5e01"),
		}}
	q.p = WAPRegistrationWriteSteps{
		MD5: func(value legacy.Text) (legacy.Text, error) {
			if !reflect.DeepEqual(value, s.Password) {
				t.Fatal("MD5 lost the raw password")
			}
			return x("HASH"), q.hit("md5")
		},
		SiteText: func(owner any, name string) (legacy.Text, error) {
			if owner != s.Site {
				t.Fatal("site getter did not capture its current receiver", name)
			}
			v, ok := q.values[name]
			if !ok {
				t.Fatal("unexpected site property", name)
			}
			q.reads[name]++
			return v, q.hit("site:" + name + ":" + strconv.Itoa(q.reads[name]))
		},
		SiteNumber: func(owner any, name string) (int64, error) {
			if owner != s.Site || name != "MaxPerPage_Content" {
				t.Fatal("site number receiver/property changed", name)
			}
			return 20, q.hit("number:MaxPerPage_Content")
		},
		ArrayPart: func(value legacy.Text, delimiter uint16, index int) (legacy.Text, error) {
			if !reflect.DeepEqual(value, q.values["Version"]) || delimiter != '|' || index != 29 {
				t.Fatal("original remark array lookup changed")
			}
			return q.remark, q.hit("array")
		},
		FormatInt64: func(value int64) (legacy.Text, error) {
			q.formats = append(q.formats, value)
			return x(strconv.FormatInt(value, 10)), q.hit("format:" + strconv.Itoa(len(q.formats)))
		},
		Connection: func(instance legacy.Text) (any, error) {
			if instance.String() != "instance" {
				t.Fatal("GetConnectionString lost the derived instance")
			}
			return q.connection, q.hit("connection")
		},
		ExecuteScalar: func(owner any, command int32, sql legacy.Text) (any, error) {
			if owner != q.connection || command != 1 {
				t.Fatal("ExecuteScalar receiver/CommandType changed")
			}
			q.queries = append(q.queries, slices.Clone(sql))
			if err := q.hit("scalar"); err != nil {
				return nil, err
			}
			q.inserted = true
			return q.scalar, nil
		},
		ConvertInt64: func(value any) (int64, error) {
			if value != q.scalar {
				t.Fatal("boxed scalar was preconverted or replaced")
			}
			return q.identity, q.hit("convert")
		},
		ShowTipInfo: func(info, url legacy.Text) error {
			if info.String() != "ERROR" || url == nil || len(url) != 0 {
				t.Fatal("null scalar tip arguments changed")
			}
			return q.hit("tip")
		},
		IsNumeric: func(value legacy.Text) (bool, error) {
			if !reflect.DeepEqual(value, s.TJ) {
				t.Fatal("referrer helper received a cached/parsed TJ")
			}
			return q.numeric, q.hit("numeric")
		},
		MoneyRegular: func(value legacy.Text, key int32) (int64, error) {
			if !reflect.DeepEqual(value, q.values["moneyregular"]) || key != 4 {
				t.Fatal("money rule arguments changed")
			}
			return q.money, q.hit("money")
		},
		LevelRegular: func(value legacy.Text, key int32) (int64, error) {
			if !reflect.DeepEqual(value, q.values["lvlRegular"]) || key != 4 {
				t.Fatal("level rule arguments changed")
			}
			return q.level, q.hit("level")
		},
		UpdateSQL: func(owner any, sql legacy.Text) (int64, error) {
			q.queries, q.owners = append(q.queries, slices.Clone(sql)), append(q.owners, owner)
			if err := q.hit("update:" + strconv.Itoa(len(q.owners))); err != nil {
				return 0, err
			}
			q.committed++
			return 0, nil
		},
	}
	return q
}

func (q *registrationWriteProbe) hit(event string) error {
	q.events = append(q.events, event)
	if q.failAt == len(q.events) {
		return q.failure
	}
	return nil
}

func registrationWriteOriginalEvents() []string {
	return []string{"md5", "site:Version:1", "array", "site:MailServerPassWord:1", "number:MaxPerPage_Content", "format:1", "connection", "scalar", "convert", "format:2",
		"site:MailServer:1", "site:nickname:1", "site:sitename:1", "site:MailServer:2", "update:1", "numeric", "site:moneyregular:1", "money", "site:lvlRegular:1", "level",
		"format:3", "format:4", "update:2", "update:3", "site:nickname:2", "format:5", "site:sitemoneyname:1", "format:6", "update:4", "update:5"}
}

func registrationWriteOriginalQueries() []legacy.Text {
	x := legacy.TextFromString
	return []legacy.Text{
		x("insert into [user] (siteid,username,nickname,password,managerlvl,sex,mobile,email,money,lastloginip,maxperpage_content,remark)values(1000,'User9','Nick','HASH','02','1','130','mail','09.00','127','20','configured remark');select @@IDENTITY"),
		x("insert into wap_message(siteid,userid,nickname,title,content,touserid,issystem)values(1000,1000,'Owner','Site \u6b22\u8fce\u60a8\uff01','welcome body',77,1)"),
		x("update [user] set money=money+5,expR=expR+7 where userid=23"),
		x("insert into wap_friends(siteid,userid,frienduserid,friendusername,friendnickname,rank,addtime,friendtype)values(1000,23,77,'','Nick',0,getdate(),5)"),
		x("insert into wap_message(siteid,userid,nickname,title,content,touserid,issystem)values(1000,1000,'Owner','\u65b0\u4f1a\u5458 Nick \u6ce8\u518c\u6210\u529f\uff0c\u4f60\u83b7\u5f975\u4e2a\u5e01\u5956\u52b1\uff01\u7ecf\u9a8c\u83b7\u5f97\uff1a7','\u63a8\u8350\u6210\u529f',23,1)"),
		x("update user_regcode set userid=77 where siteid=1000 and regcode=' raw'code '"),
	}
}

func TestWAPRegistrationWriteOriginalRawSQLAndOrder(t *testing.T) {
	q := newRegistrationWriteProbe(t)
	frame, wml, css, sid := q.s.WAPLoadBodyState, q.s.WML, q.s.CSS, slices.Clone(q.s.SID)
	fields := registrationSubmitFields(q.s)
	main := q.s.BLL
	if err := WriteWAPRegistration(q.s, q.p); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(q.events, registrationWriteOriginalEvents()) || !reflect.DeepEqual(q.queries, registrationWriteOriginalQueries()) || !slices.Equal(q.formats, []int64{20, 77, 5, 7, 5, 7}) {
		t.Fatal("original SQL or evaluation order changed", q.events, q.queries, q.formats)
	}
	for _, owner := range q.owners {
		if owner != main {
			t.Fatal("independent Main command receiver changed")
		}
	}
	if !q.inserted || q.committed != 5 || q.s.UserID.String() != "77" || q.s.INFO.String() != "before-info" || q.s.ERROR.String() != "before-error" || !reflect.DeepEqual(fields, registrationSubmitFields(q.s)) || q.s.WAPLoadBodyState != frame || q.s.WML != wml || q.s.CSS != css || !slices.Equal(q.s.SID, sid) {
		t.Fatal("write body changed state outside its original prefix")
	}
}

func TestWAPRegistrationWriteEveryFailureRetainsItsPrefix(t *testing.T) {
	all := registrationWriteOriginalEvents()
	for n := range all {
		q := newRegistrationWriteProbe(t)
		q.failAt = n + 1
		err := WriteWAPRegistration(q.s, q.p)
		wantID := "old-user"
		if n > slices.Index(all, "format:2") {
			wantID = "77"
		}
		committed := 0
		for _, event := range all[:n] {
			if strings.HasPrefix(event, "update:") {
				committed++
			}
		}
		if !errors.Is(err, q.failure) || !slices.Equal(q.events, all[:n+1]) || q.s.UserID.String() != wantID || q.committed != committed || q.inserted != (n > slices.Index(all, "scalar")) || q.s.INFO.String() != "before-info" || q.s.ERROR.String() != "before-error" {
			t.Fatal("failure changed the completed prefix", n, all[n], err, q.events, q.s.UserID.String(), q.committed)
		}
	}
}

func TestWAPRegistrationWriteScalarNullTipAndConversionDomains(t *testing.T) {
	for _, scalar := range []any{nil, legacy.Text(nil), (*int64)(nil)} {
		q := newRegistrationWriteProbe(t)
		q.scalar, q.numeric, q.s.IsClose, q.values["MailServer"] = scalar, false, legacy.TextFromString("0"), legacy.TextFromString("")
		q.p.ConvertInt64 = nil
		if err := WriteWAPRegistration(q.s, q.p); err != nil || q.s.UserID.String() != "0" || !slices.Equal(q.events, []string{"md5", "site:Version:1", "array", "site:MailServerPassWord:1", "number:MaxPerPage_Content", "format:1", "connection", "scalar", "tip", "format:2", "site:MailServer:1", "numeric"}) {
			t.Fatal("null scalar tip failed to continue with zero", err, q.events)
		}
	}
	q := newRegistrationWriteProbe(t)
	q.scalar, q.failAt = nil, 9
	if err := WriteWAPRegistration(q.s, q.p); !errors.Is(err, q.failure) || q.s.UserID.String() != "old-user" || q.events[len(q.events)-1] != "tip" || !q.inserted {
		t.Fatal("tip exception assigned userid or lost inserted prefix", err, q.events)
	}
	q = newRegistrationWriteProbe(t)
	q.scalar = &struct{ name string }{"System.DBNull"}
	q.failAt = 9
	if err := WriteWAPRegistration(q.s, q.p); !errors.Is(err, q.failure) || q.events[len(q.events)-1] != "convert" || slices.Contains(q.events, "tip") || q.s.UserID.String() != "old-user" {
		t.Fatal("nonnull DBNull-like object was treated as null", err, q.events)
	}
	for _, id := range []int64{0, -7} {
		q = newRegistrationWriteProbe(t)
		q.identity = id
		if err := WriteWAPRegistration(q.s, q.p); err != nil || q.s.UserID.String() != strconv.FormatInt(id, 10) || q.committed != 5 {
			t.Fatal("write invented a positive identity gate", id, err, q.events)
		}
	}
	q = newRegistrationWriteProbe(t)
	q.connection = nil
	if err := WriteWAPRegistration(q.s, q.p); err != nil || !q.inserted {
		t.Fatal("page rejected a null connection value before ExecuteScalar", err)
	}
	q = newRegistrationWriteProbe(t)
	q.values["MailServer"] = nil
	if err := WriteWAPRegistration(q.s, q.p); !errors.Is(err, legacy.ErrCLRNullString) || q.s.UserID.String() != "77" || !q.inserted || q.events[len(q.events)-1] != "site:MailServer:1" {
		t.Fatal("late null welcome gate was checked before the user INSERT", err, q.events)
	}
}

func TestWAPRegistrationWriteSkippedBranchesStayLazy(t *testing.T) {
	for _, numeric := range []bool{false, true} {
		q := newRegistrationWriteProbe(t)
		q.numeric, q.money, q.s.IsClose, q.values["MailServer"] = numeric, 0, legacy.TextFromString("0"), legacy.TextFromString(" \u3000\t")
		q.p.UpdateSQL = nil
		if !numeric {
			q.p.MoneyRegular, q.p.LevelRegular = nil, nil
		}
		want := registrationWriteOriginalEvents()[:11]
		want = append(slices.Clone(want), "numeric")
		if numeric {
			want = append(want, "site:moneyregular:1", "money", "site:lvlRegular:1", "level")
		}
		if err := WriteWAPRegistration(q.s, q.p); err != nil || !slices.Equal(q.events, want) || q.committed != 0 || len(q.queries) != 1 || !slices.Equal(q.formats, []int64{20, 77}) {
			t.Fatal("skipped command was bound eagerly or level was skipped at money zero", numeric, err, q.events)
		}
	}
	q := newRegistrationWriteProbe(t)
	q.money, q.level = -5, -7
	if err := WriteWAPRegistration(q.s, q.p); err != nil || q.committed != 5 || q.queries[2].String() != "update [user] set money=money+-5,expR=expR+-7 where userid=23" {
		t.Fatal("negative original reward was clamped or rewritten", err, q.queries)
	}
}

func TestWAPRegistrationWriteLiveGetterAndCapturedMainOrder(t *testing.T) {
	q := newRegistrationWriteProbe(t)
	x := legacy.TextFromString
	first, second, third := q.s.BLL, &struct{ name string }{"second-main"}, &struct{ name string }{"third-main"}
	firstSite, secondSite := q.s.Site, &struct{ name string }{"second-site"}
	get, format, update := q.p.SiteText, q.p.FormatInt64, q.p.UpdateSQL
	q.p.SiteText = func(owner any, name string) (legacy.Text, error) {
		if name == "nickname" && q.reads[name] == 0 && owner != firstSite {
			t.Fatal("welcome nickname receiver was read early")
		}
		if name == "sitename" && owner != secondSite {
			t.Fatal("next site receiver was cached before previous getter")
		}
		v, err := get(owner, name)
		if name == "nickname" && q.reads[name] == 1 {
			q.s.BLL, q.s.Site, q.s.SiteID = second, secondSite, x("2000")
			q.values["sitename"] = x("SecondSite")
		}
		return v, err
	}
	q.p.FormatInt64 = func(v int64) (legacy.Text, error) {
		value, err := format(v)
		if len(q.formats) == 3 {
			q.s.BLL = third
		}
		return value, err
	}
	q.p.UpdateSQL = func(owner any, sql legacy.Text) (int64, error) {
		result, err := update(owner, sql)
		if len(q.owners) == 2 {
			q.s.TJ, q.s.Nickname = x("31"), x("LaterNick")
		}
		return result, err
	}
	if err := WriteWAPRegistration(q.s, q.p); err != nil {
		t.Fatal(err)
	}
	if q.owners[0] != first || q.owners[1] != second || q.owners[2] != third || q.owners[3] != third || q.owners[4] != third {
		t.Fatal("Main receiver captured after RHS or cached across commands", q.owners)
	}
	if q.queries[1].String() != "insert into wap_message(siteid,userid,nickname,title,content,touserid,issystem)values(1000,1000,'Owner','SecondSite \u6b22\u8fce\u60a8\uff01','welcome body',77,1)" ||
		q.queries[2].String() != "update [user] set money=money+5,expR=expR+7 where userid=23" ||
		q.queries[3].String() != "insert into wap_friends(siteid,userid,frienduserid,friendusername,friendnickname,rank,addtime,friendtype)values(2000,31,77,'','LaterNick',0,getdate(),5)" ||
		q.queries[5].String() != "update user_regcode set userid=77 where siteid=2000 and regcode=' raw'code '" {
		t.Fatal("live RHS values moved across getter/command boundaries", q.queries)
	}
	q = newRegistrationWriteProbe(t)
	get = q.p.SiteText
	q.p.SiteText = func(owner any, name string) (legacy.Text, error) {
		v, err := get(owner, name)
		if name == "MailServerPassWord" {
			q.s.Username, q.s.Email, q.s.IP = x("late-name"), x("late-mail"), x("late-ip")
		}
		return v, err
	}
	if err := WriteWAPRegistration(q.s, q.p); err != nil || !strings.Contains(q.queries[0].String(), "values(1000,'User9','Nick','HASH','02','1','130','mail','09.00','late-ip'") {
		t.Fatal("user SQL did not retain its completed prefix", err, q.queries)
	}
}

func TestWAPRegistrationWriteRawUTF16RemarkAndDefaultLeaves(t *testing.T) {
	for _, remark := range []legacy.Text{nil, legacy.TextFromString(""), {0xd800, 0, 0xdc00}} {
		q := newRegistrationWriteProbe(t)
		q.remark, q.s.Nickname, q.values["MailServerPassWord"] = remark, legacy.Text{0xd800, 0, 0xdc00}, nil
		q.numeric, q.s.IsClose, q.values["MailServer"] = false, legacy.TextFromString("0"), legacy.TextFromString("")
		if err := WriteWAPRegistration(q.s, q.p); err != nil {
			t.Fatal(err)
		}
		want := legacy.TextFromString("insert into [user] (siteid,username,nickname,password,managerlvl,sex,mobile,email,money,lastloginip,maxperpage_content,remark)values(1000,'User9','")
		want = append(want, q.s.Nickname...)
		want = append(want, legacy.TextFromString("','HASH','02','1','130','mail','','127','20','")...)
		if remark != nil && len(remark) == 0 {
			remark = legacy.TextFromString("\u8fd9\u5bb6\u4f19\u5f88\u61d2\uff0c\u4ec0\u4e48\u90fd\u6ca1\u7559\u4e0b\uff01")
		}
		want = append(want, remark...)
		want = append(want, legacy.TextFromString("');select @@IDENTITY")...)
		if !slices.Equal(q.queries[0], want) {
			t.Fatal("SQL UTF-16 was decoded, escaped, or null remark became the empty-string fallback", q.queries[0])
		}
	}
	q := newRegistrationWriteProbe(t)
	q.s.Site = &WAPUserModel{Version: legacy.TextFromString(strings.Repeat("|", 29) + "default leaf remark"), MailServerPassWord: legacy.TextFromString("09.00"), MaxPerPageContent: 20, MailServer: legacy.TextFromString(""), MoneyRegular: legacy.TextFromString("0|0|0|0|0"), LvlRegular: legacy.TextFromString("0|0|0|0|7")}
	q.s.IsClose = legacy.TextFromString("0")
	q.p.MD5, q.p.SiteText, q.p.SiteNumber, q.p.ArrayPart, q.p.FormatInt64 = nil, nil, nil, nil, nil
	q.p.IsNumeric, q.p.MoneyRegular, q.p.LevelRegular, q.p.UpdateSQL = nil, nil, nil, nil
	if err := WriteWAPRegistration(q.s, q.p); err != nil || q.s.UserID.String() != "77" || len(q.queries) != 1 || !strings.Contains(q.queries[0].String(), "'51281C094A6578E6'") || !strings.HasSuffix(q.queries[0].String(), "'default leaf remark');select @@IDENTITY") {
		t.Fatal("default original model/MD5/array/format/regular leaves failed", err, q.queries)
	}
	q = newRegistrationWriteProbe(t)
	q.s.Site, q.s.Password, q.p.MD5 = nil, nil, nil
	if err := WriteWAPRegistration(q.s, q.p); !errors.Is(err, legacy.ErrCLRMD5ArgumentNull) || len(q.events) != 0 {
		t.Fatal("site acquisition moved before MD5", err, q.events)
	}
}

func TestWAPRegistrationWriteNullReceiversAndReachedPending(t *testing.T) {
	q := newRegistrationWriteProbe(t)
	q.s.BLL = (*int)(nil)
	if err := WriteWAPRegistration(q.s, q.p); !errors.Is(err, legacy.ErrCLRNullString) || !slices.Equal(q.events, registrationWriteOriginalEvents()[:14]) || !q.inserted || q.s.UserID.String() != "77" {
		t.Fatal("Main null check preceded its RHS getters", err, q.events)
	}
	q = newRegistrationWriteProbe(t)
	q.s.Site = (*WAPUserModel)(nil)
	if err := WriteWAPRegistration(q.s, q.p); !errors.Is(err, legacy.ErrCLRNullString) || !slices.Equal(q.events, []string{"md5"}) {
		t.Fatal("null site was acquired before MD5 or called a getter", err, q.events)
	}
	for _, missing := range []string{"connection", "scalar", "convert", "tip", "update"} {
		q = newRegistrationWriteProbe(t)
		switch missing {
		case "connection":
			q.p.Connection = nil
		case "scalar":
			q.p.ExecuteScalar = nil
		case "convert":
			q.p.ConvertInt64 = nil
		case "tip":
			q.scalar, q.p.ShowTipInfo = nil, nil
		case "update":
			q.p.UpdateSQL = nil
		}
		if err := WriteWAPRegistration(q.s, q.p); !errors.Is(err, ErrWAPRegistrationPending) || q.s.INFO.String() != "before-info" || q.s.ERROR.String() != "before-error" {
			t.Fatal("missing reached dependency fabricated a successful write", missing, err, q.events)
		}
	}
}

func TestWAPRegistrationWriteThroughSubmissionLimitedCatch(t *testing.T) {
	for _, pending := range []bool{false, true} {
		q := newRegistrationWriteProbe(t)
		u := newRegistrationSubmitProbe(t)
		q.s.CheckIPTime, q.s.Code, q.s.CodeSource = legacy.TextFromString("0"), legacy.TextFromString("1234"), legacy.TextFromString("1234rest")
		q.s.SMSAllReg, q.s.RegUserCheckCode = legacy.TextFromString(""), legacy.TextFromString("0")
		q.s.IsClose, q.s.RegistrationInstanceName = legacy.TextFromString("0"), legacy.TextFromString("instance")
		q.s.Filter = legacy.TextFromString("blocked")
		p := WAPRegistrationSubmissionSteps{
			CheckIPTime:    func(int64) (bool, error) { return false, nil },
			IsNotChinese:   func(legacy.Text) (bool, error) { return true, nil },
			IndexOf:        func(legacy.Text, legacy.Text) (int, error) { return -1, nil },
			UsernameExists: func(any, legacy.Text) (bool, error) { return false, nil },
			NicknameExists: func(any, legacy.Text, legacy.Text) (bool, error) { return false, nil },
			Write:          func(s *WAPRegistrationState) error { return WriteWAPRegistration(s, q.p) },
			ExceptionText: func(err error) (legacy.Text, error) {
				if !errors.Is(err, q.failure) {
					t.Fatal("submission catch received a substituted write exception")
				}
				return u.exception, nil
			},
			ErrorToString: func(v legacy.Text) (legacy.Text, error) {
				if !slices.Equal(v, u.exception) {
					t.Fatal("submission formatted a lossy write error")
				}
				return u.error, nil
			},
		}
		if pending {
			q.p.UpdateSQL = nil
		} else {
			q.failAt = 15
		}
		err := ProcessWAPRegistrationSubmission(q.s, p)
		if pending && (!errors.Is(err, ErrWAPRegistrationPending) || q.s.ERROR.String() != "before-error") || !pending && (err != nil || !slices.Equal(q.s.ERROR, u.error)) || q.s.UserID.String() != "77" || q.s.INFO.String() != "before-info" {
			t.Fatal("real write body violated submission catch/prefix semantics", pending, err, q.events)
		}
	}
	q := newRegistrationWriteProbe(t)
	q.p.SiteText = nil
	q.s.IsClose, q.s.SMSAllReg, q.s.RegUserCheckCode = legacy.TextFromString("0"), legacy.TextFromString(""), legacy.TextFromString("0")
	q.s.CheckIPTime, q.s.Code, q.s.CodeSource = legacy.TextFromString("0"), legacy.TextFromString("1234"), legacy.TextFromString("1234rest")
	p := WAPRegistrationSubmissionSteps{
		CheckIPTime:    func(int64) (bool, error) { return false, nil },
		IsNotChinese:   func(legacy.Text) (bool, error) { return true, nil },
		IndexOf:        func(legacy.Text, legacy.Text) (int, error) { return -1, nil },
		UsernameExists: func(any, legacy.Text) (bool, error) { return false, nil },
		NicknameExists: func(any, legacy.Text, legacy.Text) (bool, error) { return false, nil },
		Write:          func(s *WAPRegistrationState) error { return WriteWAPRegistration(s, q.p) },
		IsPending:      func(err error) bool { return errors.Is(err, ErrWAPLoadBodyPending) },
		ExceptionText: func(error) (legacy.Text, error) {
			t.Fatal("unbound complete model was formatted as a business write error")
			return nil, nil
		},
	}
	if err := ProcessWAPRegistrationSubmission(q.s, p); !errors.Is(err, ErrWAPLoadBodyPending) || q.s.UserID.String() != "old-user" || q.s.ERROR.String() != "before-error" || !slices.Equal(q.events, []string{"md5"}) {
		t.Fatal("adapter-specific Pending lost its classification", err, q.events)
	}
}
