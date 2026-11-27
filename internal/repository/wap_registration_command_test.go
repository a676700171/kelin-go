package repository

import (
	"errors"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

// Pure planner contracts; these do not execute SQL or prove native failures.
func registrationCommandUserSource(overrides map[int]legacy.Text) legacy.Text {
	x := legacy.TextFromString
	values := []legacy.Text{x("1000"), x("'User9'"), x("'Nick'"), x("'51281C094A6578E6'"), x("'02'"), x("'1'"), x("'130'"), x("'mail'"), x("'9'"), x("'127'"), x("'20'"), x("'remark'")}
	for index, value := range overrides {
		values[index] = value
	}
	out := x("insert into [user] (siteid,username,nickname,password,managerlvl,sex,mobile,email,money,lastloginip,maxperpage_content,remark)values(")
	for i, value := range values {
		if i > 0 {
			out = append(out, ',')
		}
		out = append(out, value...)
	}
	return append(out, x(");select @@IDENTITY")...)
}

func registrationCommandLiteral(value legacy.Text) legacy.Text {
	out := legacy.Text{'\''}
	for _, unit := range value {
		out = append(out, unit)
		if unit == '\'' {
			out = append(out, unit)
		}
	}
	return append(out, '\'')
}

func registrationCommandPending(t *testing.T, source legacy.Text, scalar bool) {
	t.Helper()
	plan, err := planWAPRegistrationCommand(source, scalar)
	if !errors.Is(err, ErrRegistrationWritePending) {
		t.Fatal("unproven command did not remain Pending", source, scalar, plan, err)
	}
}

func TestWAPRegistrationCommandOriginalSixMappings(t *testing.T) {
	userQuery := "INSERT INTO `user` (siteid,username,nickname,password,managerlvl,sex,mobile,email,money,lastloginip,maxperpage_content,remark,RegTime,LastLoginTime) VALUES (?,?,?,?,?,?,?,?,?,?,?,?," + registrationPlanSmallClock20261108 + "," + registrationPlanSmallClock20261108 + ")"
	messageQuery := "INSERT INTO wap_message(siteid,userid,nickname,title,content,touserid,issystem,addtime) VALUES (?,?,?,?,?,?,1," + registrationPlanSmallClock20261108 + ")"
	friendQuery := "INSERT INTO wap_friends(siteid,userid,frienduserid,friendusername,friendnickname,`rank`,addtime,friendtype) VALUES (?,?,?,?,?,0," + registrationPlanDateClock20261108 + ",5)"
	for _, c := range []struct {
		name, source, kind, table, query string
		scalar                           bool
		args                             []any
		site, user, money, experience    int64
		code                             string
	}{
		{name: "user", scalar: true, kind: "user", table: "user", query: userQuery, args: []any{int64(1000), "User9", "Nick", "51281C094A6578E6", "02", int64(1), "130", "mail", int64(9), "127", int64(20), "remark"}},
		{name: "welcome", source: "insert into wap_message(siteid,userid,nickname,title,content,touserid,issystem)values(1000,1000,'Owner','Site \u6b22\u8fce\u60a8\uff01','welcome body',77,1)", kind: "wap_message", table: "wap_message", query: messageQuery, args: []any{int64(1000), int64(1000), "Owner", "Site \u6b22\u8fce\u60a8\uff01", "welcome body", int64(77)}},
		{name: "reward", source: "update [user] set money=money+5,expR=expR+7 where userid=23", kind: "reward", user: 23, money: 5, experience: 7},
		{name: "friend", source: "insert into wap_friends(siteid,userid,frienduserid,friendusername,friendnickname,rank,addtime,friendtype)values(1000,23,77,'','Nick',0,getdate(),5)", kind: "wap_friends", table: "wap_friends", query: friendQuery, args: []any{int64(1000), int64(23), int64(77), "", "Nick"}},
		{name: "reward-message", source: "insert into wap_message(siteid,userid,nickname,title,content,touserid,issystem)values(1000,1000,'Owner','\u65b0\u4f1a\u5458 Nick \u6ce8\u518c\u6210\u529f\uff0c\u4f60\u83b7\u5f975\u4e2a\u5e01\u5956\u52b1\uff01\u7ecf\u9a8c\u83b7\u5f97\uff1a7','\u63a8\u8350\u6210\u529f',23,1)", kind: "wap_message", table: "wap_message", query: messageQuery, args: []any{int64(1000), int64(1000), "Owner", "\u65b0\u4f1a\u5458 Nick \u6ce8\u518c\u6210\u529f\uff0c\u4f60\u83b7\u5f975\u4e2a\u5e01\u5956\u52b1\uff01\u7ecf\u9a8c\u83b7\u5f97\uff1a7", "\u63a8\u8350\u6210\u529f", int64(23)}},
		{name: "invite", source: "update user_regcode set userid=77 where siteid=1000 and regcode=' raw''code '", kind: "invite", site: 1000, user: 77, code: " raw'code "},
	} {
		t.Run(c.name, func(t *testing.T) {
			source := legacy.TextFromString(c.source)
			if c.name == "user" {
				source = registrationCommandUserSource(nil)
			}
			before := slices.Clone(source)
			plan, err := planWAPRegistrationCommand(source, c.scalar)
			if err != nil || plan.kind != c.kind || !slices.Equal(source, before) {
				t.Fatal("kind or source preservation", plan, err)
			}
			if c.table != "" && (plan.insert.table != c.table || plan.insert.query != c.query || !reflect.DeepEqual(plan.insert.args, c.args)) {
				t.Fatal("original mapped command arguments/query", plan.insert, c.args)
			}
			if c.kind == "reward" && (plan.userID != c.user || plan.money != c.money || plan.experience != c.experience) || c.kind == "invite" && (plan.siteID != c.site || plan.userID != c.user || plan.code != c.code) {
				t.Fatal("raw UPDATE arguments changed", plan)
			}
		})
	}
}

func TestWAPRegistrationCommandPasswordAndQuotesDecodedOnce(t *testing.T) {
	for _, value := range []string{"51281C094A6578E6", "a'b", "a''b", "x;--literal", `a\b`, `a"b`} {
		for _, slot := range []int{1, 3} {
			source := registrationCommandUserSource(map[int]legacy.Text{slot: registrationCommandLiteral(legacy.TextFromString(value))})
			plan, err := planWAPRegistrationCommand(source, true)
			if err != nil || plan.insert.args[slot] != value {
				t.Fatal("literal was hashed, decoded twice, or treated as extra SQL", slot, value, plan, err)
			}
		}
	}
	for _, c := range []struct{ raw, want string }{{"a''b", "a'b"}, {"a''''b", "a''b"}, {" raw  ", " raw  "}} {
		plan, err := planWAPRegistrationCommand(legacy.TextFromString("update user_regcode set userid=77 where siteid=1000 and regcode='"+c.raw+"'"), false)
		if err != nil || plan.code != c.want {
			t.Fatal("invitation literal was trimmed or decoded twice", c.raw, plan, err)
		}
	}
}

func TestWAPRegistrationCommandRawUTF16NonNAssignment(t *testing.T) {
	for _, c := range []struct {
		units legacy.Text
		want  string
	}{
		{legacy.Text{0xd800, 0, 0xdc00}, "?\x00?"},
		{legacy.Text{0xd83d, 0xde00}, "??"},
		{legacy.Text{'a', '\'', 0xd800}, "a'?"},
		{legacy.Text{0x4e2d, 0x2603}, "\u4e2d?"},
	} {
		source := registrationCommandUserSource(map[int]legacy.Text{2: registrationCommandLiteral(c.units)})
		before := slices.Clone(source)
		plan, err := planWAPRegistrationCommand(source, true)
		if err != nil || plan.insert.args[2] != c.want || !slices.Equal(source, before) {
			t.Fatal("raw UTF-16 literal lost original CP936 units", c.units, plan, err)
		}
	}
}

func TestWAPRegistrationCommandOriginalTextWidthsAndTrailingSpaces(t *testing.T) {
	for _, c := range []struct{ slot, width int }{{1, 50}, {2, 16}, {3, 20}, {6, 15}, {7, 50}, {9, 20}, {11, 50}} {
		limit := strings.Repeat("a", c.width)
		for _, trailing := range []string{"", "   "} {
			plan, err := planWAPRegistrationCommand(registrationCommandUserSource(map[int]legacy.Text{c.slot: registrationCommandLiteral(legacy.TextFromString(limit + trailing))}), true)
			if err != nil || plan.insert.args[c.slot] != limit {
				t.Fatal("exact width or excess U0020 storage changed", c, plan, err)
			}
		}
		for _, trailing := range []string{"x", "\t"} {
			registrationCommandPending(t, registrationCommandUserSource(map[int]legacy.Text{c.slot: registrationCommandLiteral(legacy.TextFromString(limit + trailing))}), true)
		}
	}
}

func TestWAPRegistrationCommandQuotedIntegerAssignmentBoundaries(t *testing.T) {
	for _, c := range []struct {
		slot        int
		min, max    int64
		below, over string
	}{
		{5, math.MinInt16, math.MaxInt16, "-32769", "32768"},
		{8, math.MinInt64, math.MaxInt64, "-9223372036854775809", "9223372036854775808"},
		{10, math.MinInt32, math.MaxInt32, "-2147483649", "2147483648"},
	} {
		for _, number := range []int64{c.min, c.max} {
			source := registrationCommandUserSource(map[int]legacy.Text{c.slot: registrationCommandLiteral(legacy.TextFromString(strconv.FormatInt(number, 10)))})
			plan, err := planWAPRegistrationCommand(source, true)
			if err != nil || plan.insert.args[c.slot] != number {
				t.Fatal("original integer assignment boundary", c.slot, number, plan, err)
			}
		}
		for _, raw := range []string{"", " ", "+", "-", " - "} {
			plan, err := planWAPRegistrationCommand(registrationCommandUserSource(map[int]legacy.Text{c.slot: registrationCommandLiteral(legacy.TextFromString(raw))}), true)
			if err != nil || plan.insert.args[c.slot] != int64(0) {
				t.Fatal("original SQL blank/sign-only integer is not zero", c.slot, raw, plan, err)
			}
		}
		for _, raw := range []string{c.below, c.over, "1.0", "1\t", "1\x00", "1e1"} {
			registrationCommandPending(t, registrationCommandUserSource(map[int]legacy.Text{c.slot: registrationCommandLiteral(legacy.TextFromString(raw))}), true)
		}
	}
}

func TestWAPRegistrationCommandContinuationSyntaxAndNegativeRewards(t *testing.T) {
	plan, err := planWAPRegistrationCommand(legacy.TextFromString("update [user] set money=money+-5,expR=expR+-7 where userid=23"), false)
	if err != nil || plan.kind != "reward" || plan.money != -5 || plan.experience != -7 || plan.userID != 23 {
		t.Fatal("original negative reward expression was clamped or reordered", plan, err)
	}
	source := "insert into wap_message(siteid,userid,nickname,title,content,touserid,issystem)values(1000,1000,'a''''b','title;--inside','body''quoted',77,1)"
	plan, err = planWAPRegistrationCommand(legacy.TextFromString(source), false)
	if err != nil || !reflect.DeepEqual(plan.insert.args, []any{int64(1000), int64(1000), "a''b", "title;--inside", "body'quoted", int64(77)}) {
		t.Fatal("message payload was decoded twice or parsed as SQL", plan, err)
	}
	friend := "insert into wap_friends(siteid,userid,frienduserid,friendusername,friendnickname,rank,addtime,friendtype)values(1000,23,77,'','Nick',0,getdate(),5)"
	for _, bad := range []string{
		strings.Replace(friend, "'','Nick'", "'not-empty','Nick'", 1),
		strings.Replace(friend, ",0,getdate(),5)", ",1,getdate(),5)", 1),
		strings.Replace(friend, "getdate()", "CURRENT_TIMESTAMP", 1),
		strings.Replace(friend, ",5)", ",4)", 1),
		strings.Replace(source, ",77,1)", ",77,0)", 1),
	} {
		registrationCommandPending(t, legacy.TextFromString(bad), false)
	}
}

func TestWAPRegistrationCommandWrongModeAndUnknownSQLRemainPending(t *testing.T) {
	user := registrationCommandUserSource(nil)
	registrationCommandPending(t, user, false)
	for _, source := range []string{
		"update [user] set money=money+5,expR=expR+7 where userid=23",
		"update user_regcode set userid=77 where siteid=1000 and regcode='code'",
		"insert into wap_message(siteid,userid,nickname,title,content,touserid,issystem)values(1000,1000,'Owner','title','body',77,1)",
	} {
		registrationCommandPending(t, legacy.TextFromString(source), true)
	}
	base := user.String()
	for _, source := range []string{
		base + ";select 1", base + "--tail", "/*prefix*/" + base,
		strings.Replace(base, ";select @@IDENTITY", "", 1),
		strings.Replace(base, "@@IDENTITY", "SCOPE_IDENTITY()", 1),
		strings.Replace(base, "username,nickname", "other,nickname", 1),
		strings.Replace(base, "'Nick'", "N'Nick'", 1),
		strings.Replace(base, "'Nick'", "'a'b'", 1),
		strings.Replace(base, "'20'", "20+1", 1),
		strings.Replace(base, "'02'", "'01'", 1),
		strings.Replace(base, "[user]", "[other]", 1),
	} {
		registrationCommandPending(t, legacy.TextFromString(source), true)
	}
	for _, source := range []string{
		"update [user] set money=money+5,expR=expR+7 where userid=23;delete from user_regcode",
		"update [user] set money=money+5,expR=expR+7 where userid=23--tail",
		"update [user] set money=money+1+2,expR=expR+7 where userid=23",
		"update user_regcode set userid=77 where siteid=1000 and regcode=N'code'",
		"update user_regcode set userid=77 where siteid=1000 and regcode='code' and userid=0",
		"delete from user_regcode", "select 1", "",
	} {
		registrationCommandPending(t, legacy.TextFromString(source), false)
	}
	registrationCommandPending(t, nil, true)
	registrationCommandPending(t, nil, false)
}
