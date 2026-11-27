package repository

import (
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"
)

// These are pure-plan tests, not evidence of INSERT, identity allocation, live
// clock sampling, SQL error fidelity, or admission of the registration route.
const registrationPlanSmallClock20261108 = "TIMESTAMPADD(MINUTE,(SECOND(CURRENT_TIMESTAMP(6))*1000+FLOOR((MICROSECOND(CURRENT_TIMESTAMP(6))+500)/1000)>=29999),DATE_FORMAT(CURRENT_TIMESTAMP(6),'%Y-%m-%d %H:%i:00'))"
const registrationPlanDateClock20261108 = "TIMESTAMPADD(MICROSECOND,FLOOR((FLOOR((FLOOR((MICROSECOND(CURRENT_TIMESTAMP(6))+500)/1000)*3+5)/10)*1000+150)/300)*1000,DATE_FORMAT(CURRENT_TIMESTAMP(6),'%Y-%m-%d %H:%i:%s'))"

func registrationPlanInput20261108() RegistrationInput {
	return RegistrationInput{
		SiteID: 1000, Username: "member", Nickname: "nickname", Password: "pass''\u2603",
		Mobile: "13", Sex: "0", Email: "mail@example.test", IP: "127.0.0.1",
		Remark: "remark", InitialMoney: -105, MaxPerPage: 300,
	}
}

func registrationPlanDigest20261108(raw string) string {
	sum := md5.Sum([]byte(raw))
	return strings.ToUpper(hex.EncodeToString(sum[:]))[8:24]
}

func registrationPlanPending20261108(t *testing.T, plan registrationWritePlan, err error) {
	t.Helper()
	if !errors.Is(err, ErrRegistrationWritePending) || plan.table != "" || plan.query != "" || len(plan.args) != 0 {
		t.Fatalf("expected empty pending plan, got %#v, %v", plan, err)
	}
}

func TestRegistrationWritePlanOriginalEncodingVectors20261108(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "legacy", "testdata", "sql_semantics_vectors.json"))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.ToUpper(hex.EncodeToString(sha256SumRegistrationPlan20261108(raw))); got != "C0FAE4DEEF97C42B312B6EBA9D10EBA263A3AAA8250F28DC4C0053590C08D548" {
		t.Fatal("original encoding observations changed")
	}
	var fixture struct {
		Pairs []struct {
			ID     string   `json:"id"`
			Input  []uint16 `json:"right_utf16"`
			Output []uint16 `json:"varchar_utf16"`
		} `json:"pairs"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || len(fixture.Pairs) != 54 {
		t.Fatalf("incomplete original 54-vector fixture: %v", err)
	}
	for _, pair := range fixture.Pairs {
		t.Run(pair.ID, func(t *testing.T) {
			input := string(utf16.Decode(pair.Input))
			want := string(utf16.Decode(pair.Output))
			got, err := registrationQuotedText(strings.ReplaceAll(input, "'", "''"), 0)
			if err != nil || got != want {
				t.Fatalf("original CP936 vector: got %q, want %q, err %v", got, want, err)
			}
		})
	}
}

func sha256SumRegistrationPlan20261108(raw []byte) []byte {
	sum := sha256.Sum256(raw)
	return sum[:]
}

func TestRegistrationWritePlanTextWidths20261108(t *testing.T) {
	// Original user object 989246579: NVARCHAR max_length is twice the UTF16
	// width below. Source metadata pin 8CB67C1C; manager/password are constants.
	for _, field := range []struct {
		name  string
		width int
	}{
		{"username", 50}, {"nickname", 16}, {"password", 20}, {"managerlvl", 2},
		{"mobile", 15}, {"email", 50}, {"LastLoginIP", 20}, {"remark", 50},
	} {
		t.Run(field.name, func(t *testing.T) {
			atLimit := strings.Repeat("a", field.width)
			for _, c := range []struct {
				name, raw, want string
				pending         bool
			}{
				{"empty", "", "", false}, {"exact", atLimit, atLimit, false},
				{"excess_spaces", atLimit + "   ", atLimit, false},
				{"excess_nonspace", atLimit + "x", "", true},
				{"excess_tab", atLimit + "\t", "", true},
				{"excess_nbsp", atLimit + "\u00a0", "", true},
				{"han_units", strings.Repeat("\u4e2d", field.width), strings.Repeat("\u4e2d", field.width), false},
				{"supplementary_boundary", strings.Repeat("a", field.width-1) + "\U0001f600", "", true},
				{"supplementary_fits", strings.Repeat("a", field.width-2) + "\U0001f600", strings.Repeat("a", field.width-2) + "??", false},
			} {
				t.Run(c.name, func(t *testing.T) {
					got, err := registrationQuotedText(c.raw, field.width)
					if c.pending {
						if !errors.Is(err, ErrRegistrationWritePending) {
							t.Fatalf("width accepted %q: %q %v", c.raw, got, err)
						}
					} else if err != nil || got != c.want {
						t.Fatalf("width result %q want %q: %v", got, c.want, err)
					}
				})
			}
		})
	}
}

func TestRegistrationWritePlanLiteralSyntax20261108(t *testing.T) {
	for _, c := range []struct {
		name, raw, want string
		pending         bool
	}{
		{"double_quote", "a''b", "a'b", false}, {"four_quotes", "''''", "''", false},
		{"sql_quote_decode", "''", "'", false}, {"bare_quote", "a'b", "", true},
		{"two_literals", "a' 'b", "", true}, {"quote_comment", "a'--", "", true},
		{"semicolon", "a';SELECT 1;--", "", true}, {"backslash", `a\b`, `a\b`, false},
		{"backslash_not_quote_escape", `a\'b`, "", true}, {"double_quotation", `a"b`, `a"b`, false},
		{"nul", "a\x00b", "a\x00b", false}, {"crlf", "a\r\nb", "a\r\nb", false},
		{"invalid_utf8", string([]byte{'a', 0xff}), "", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := registrationQuotedText(c.raw, 0)
			if c.pending {
				if !errors.Is(err, ErrRegistrationWritePending) {
					t.Fatalf("syntax accepted: %q %v", got, err)
				}
			} else if err != nil || got != c.want {
				t.Fatalf("literal %q want %q: %v", got, c.want, err)
			}
		})
	}
}

func TestRegistrationWritePlanIntegerDomain20261108(t *testing.T) {
	// Original quoted-assignment observations F04DB252 qualify blank/sign-only
	// zero and ASCII space after a sign in all three integer assignment types.
	for _, bits := range []int{16, 32, 64} {
		t.Run(strconv.Itoa(bits), func(t *testing.T) {
			minValue := int64(-1) << (bits - 1)
			maxValue := int64(math.MaxInt64)
			if bits < 64 {
				maxValue = (int64(1) << (bits - 1)) - 1
			}
			for _, c := range []struct {
				name, raw string
				want      int64
			}{
				{"zero", "0", 0}, {"negative_zero", "-0", 0}, {"positive", "+1", 1},
				{"padded", "  -12  ", -12}, {"leading_zero", "00017", 17},
				{"many_zeros", strings.Repeat("0", 100) + "17", 17},
				{"minimum", strconv.FormatInt(minValue, 10), minValue},
				{"maximum", strconv.FormatInt(maxValue, 10), maxValue},
				{"empty", "", 0}, {"space", " ", 0},
				{"plus_only", "+", 0}, {"minus_only", "-", 0},
				{"spaced_plus_only", " +  ", 0},
				{"space_after_minus", " - 1 ", -1}, {"space_after_plus", "+ 1", 1},
			} {
				t.Run(c.name, func(t *testing.T) {
					got, err := registrationIntegerLiteral(c.raw, bits)
					if err != nil || got != c.want {
						t.Fatalf("integer %q got %d want %d: %v", c.raw, got, c.want, err)
					}
				})
			}
			for _, raw := range []string{"1 2", "--1", "+-1", "1.0", "1e1", "0x10", "1\t", "\n1", "1\x00", "\u00a01", "\uff11", "1''2", "1'2", "9223372036854775808", "-9223372036854775809"} {
				t.Run("pending_"+strconv.QuoteToASCII(raw), func(t *testing.T) {
					_, err := registrationIntegerLiteral(raw, bits)
					if !errors.Is(err, ErrRegistrationWritePending) {
						t.Fatalf("unqualified integer %q accepted: %v", raw, err)
					}
				})
			}
			if bits < 64 {
				for _, raw := range []string{strconv.FormatInt(maxValue+1, 10), strconv.FormatInt(minValue-1, 10)} {
					_, err := registrationIntegerLiteral(raw, bits)
					if !errors.Is(err, ErrRegistrationWritePending) {
						t.Fatalf("overflow %q accepted", raw)
					}
				}
			}
		})
	}
	for _, bits := range []int{0, 8, 15, 31, 63, 65} {
		if _, err := registrationIntegerLiteral("1", bits); !errors.Is(err, ErrRegistrationWritePending) {
			t.Fatalf("unsupported bits %d accepted", bits)
		}
	}
}

func TestRegistrationWritePlanUserShape20261108(t *testing.T) {
	in := registrationPlanInput20261108()
	in.Username = "member''quote"
	in.Nickname = "nick\u2603\U0001f600"
	referrer := int64(17)
	in.ReferrerID = &referrer
	in.InviteMode = true
	in.RegCode = "malformed'code"
	plan, err := planRegistrationUserInsert(in)
	if err != nil {
		t.Fatal(err)
	}
	wantQuery := "INSERT INTO `user` (siteid,username,nickname,password,managerlvl,sex,mobile,email,money,lastloginip,maxperpage_content,remark,RegTime,LastLoginTime) VALUES (?,?,?,?,?,?,?,?,?,?,?,?," + registrationPlanSmallClock20261108 + "," + registrationPlanSmallClock20261108 + ")"
	wantArgs := []any{int64(1000), "member'quote", "nick???", registrationPlanDigest20261108(in.Password), "02", int64(0), "13", "mail@example.test", int64(-105), "127.0.0.1", int64(300), "remark"}
	if plan.table != "user" || plan.query != wantQuery || !reflect.DeepEqual(plan.args, wantArgs) {
		t.Fatalf("12 original args or two clock columns differ: %#v", plan)
	}
	if plan.args[3] == registrationPlanDigest20261108(strings.ReplaceAll(in.Password, "''", "'")) {
		t.Fatal("password hashed after SQL unescaping")
	}
	for _, forbidden := range []string{"myBankTime", "endTime", "actionTime", "wap_message", "wap_friends", "user_regcode", "@@IDENTITY"} {
		if strings.Contains(plan.query, forbidden) {
			t.Fatalf("first plan includes later/default operation %q", forbidden)
		}
	}
	for _, money := range []int64{math.MinInt64, -1, 0, math.MaxInt64} {
		in.InitialMoney = money
		plan, err := planRegistrationUserInsert(in)
		if err != nil || plan.args[8] != money {
			t.Fatalf("typed signed money %d changed: %#v %v", money, plan.args, err)
		}
	}
	for _, page := range []int64{math.MinInt32, 0, math.MaxInt32} {
		in.MaxPerPage = page
		plan, err := planRegistrationUserInsert(in)
		if err != nil || plan.args[10] != page {
			t.Fatalf("INT page boundary %d changed: %v", page, err)
		}
	}
	for _, sex := range []struct {
		raw   string
		value int64
	}{{"-32768", -32768}, {"32767", 32767}, {" +17 ", 17}, {"", 0}, {"+ 1", 1}} {
		in.Sex = sex.raw
		plan, err := planRegistrationUserInsert(in)
		if err != nil || plan.args[5] != sex.value {
			t.Fatalf("SMALLINT sex boundary %q changed: %v", sex.raw, err)
		}
	}
}

func TestRegistrationWritePlanUserPending20261108(t *testing.T) {
	fields := []struct {
		name         string
		index, width int
		set          func(*RegistrationInput, string)
	}{
		{"username", 1, 50, func(in *RegistrationInput, v string) { in.Username = v }},
		{"nickname", 2, 16, func(in *RegistrationInput, v string) { in.Nickname = v }},
		{"mobile", 6, 15, func(in *RegistrationInput, v string) { in.Mobile = v }},
		{"email", 7, 50, func(in *RegistrationInput, v string) { in.Email = v }},
		{"ip", 9, 20, func(in *RegistrationInput, v string) { in.IP = v }},
		{"remark", 11, 50, func(in *RegistrationInput, v string) { in.Remark = v }},
	}
	for _, field := range fields {
		t.Run(field.name, func(t *testing.T) {
			for _, bad := range []string{strings.Repeat("x", field.width+1), "bare'quote", string([]byte{0xff})} {
				in := registrationPlanInput20261108()
				field.set(&in, bad)
				plan, err := planRegistrationUserInsert(in)
				registrationPlanPending20261108(t, plan, err)
			}
			in := registrationPlanInput20261108()
			field.set(&in, strings.Repeat("x", field.width)+"  ")
			plan, err := planRegistrationUserInsert(in)
			if err != nil || plan.args[field.index] != strings.Repeat("x", field.width) {
				t.Fatalf("allowed excess spaces differ: %#v %v", plan.args, err)
			}
		})
	}
	for _, sex := range []string{"32768", "-32769", "bad"} {
		in := registrationPlanInput20261108()
		in.Sex = sex
		plan, err := planRegistrationUserInsert(in)
		registrationPlanPending20261108(t, plan, err)
	}
	for _, page := range []int64{math.MinInt32 - 1, math.MaxInt32 + 1} {
		in := registrationPlanInput20261108()
		in.MaxPerPage = page
		plan, err := planRegistrationUserInsert(in)
		registrationPlanPending20261108(t, plan, err)
	}
	in := registrationPlanInput20261108()
	in.Password = string([]byte{0xff})
	plan, err := planRegistrationUserInsert(in)
	registrationPlanPending20261108(t, plan, err)
}

func TestRegistrationWritePlanSystemMessages20261108(t *testing.T) {
	for _, c := range []struct {
		name           string
		receiver       int64
		title, content string
	}{
		{"welcome", 17, "site''name \u6b22\u8fce\u60a8\uff01", "welcome\u2603"},
		{"referral", 23, "\u65b0\u4f1a\u5458 nick''name \u6ce8\u518c\u6210\u529f", "\u63a8\u8350\u6210\u529f"},
	} {
		t.Run(c.name, func(t *testing.T) {
			plan, err := planRegistrationSystemMessage(1000, 1000, c.receiver, "sender''name", c.title, c.content)
			wantQuery := "INSERT INTO wap_message(siteid,userid,nickname,title,content,touserid,issystem,addtime) VALUES (?,?,?,?,?,?,1," + registrationPlanSmallClock20261108 + ")"
			wantContent := strings.ReplaceAll(c.content, "\u2603", "?")
			wantArgs := []any{int64(1000), int64(1000), "sender'name", strings.ReplaceAll(c.title, "''", "'"), wantContent, c.receiver}
			if err != nil || plan.table != "wap_message" || plan.query != wantQuery || !reflect.DeepEqual(plan.args, wantArgs) {
				t.Fatalf("system message six args/independent minute clock differ: %#v %v", plan, err)
			}
		})
	}
	for _, c := range []struct{ name, nickname, title, content string }{
		{"nickname_width", strings.Repeat("x", 51), "title", "content"},
		{"nickname_quote", "sender'bad", "title", "content"},
		{"title_quote", "sender", "bad'title", "content"},
		{"content_quote", "sender", "title", "bad'content"},
		{"invalid_utf8", "sender", "title", string([]byte{0xff})},
	} {
		t.Run(c.name, func(t *testing.T) {
			plan, err := planRegistrationSystemMessage(1000, 1000, 17, c.nickname, c.title, c.content)
			registrationPlanPending20261108(t, plan, err)
		})
	}
	plan, err := planRegistrationSystemMessage(1000, 1001, 17, strings.Repeat("x", 50)+"  ", strings.Repeat("t", 1024), strings.Repeat("c", 2048))
	if err != nil || plan.args[1] != int64(1001) || plan.args[2] != strings.Repeat("x", 50) || plan.args[3] != strings.Repeat("t", 1024) || plan.args[4] != strings.Repeat("c", 2048) {
		t.Fatalf("unbounded title/content or sender contract differs: %v", err)
	}
}

func TestRegistrationWritePlanFriendDateTime20261108(t *testing.T) {
	plan, err := planRegistrationFriendInsert(1000, 23, 17, "nick''\U0001f600")
	wantQuery := "INSERT INTO wap_friends(siteid,userid,frienduserid,friendusername,friendnickname,`rank`,addtime,friendtype) VALUES (?,?,?,?,?,0," + registrationPlanDateClock20261108 + ",5)"
	wantArgs := []any{int64(1000), int64(23), int64(17), "", "nick'??"}
	if err != nil || plan.table != "wap_friends" || plan.query != wantQuery || !reflect.DeepEqual(plan.args, wantArgs) {
		t.Fatalf("friend eight fields/5 args differ: %#v %v", plan, err)
	}
	if strings.Contains(plan.query, registrationPlanSmallClock20261108) {
		t.Fatal("friend DATETIME incorrectly uses message SMALLDATETIME clock")
	}
	for _, raw := range []string{"bad'quote", strings.Repeat("n", 51), string([]byte{0xff})} {
		plan, err := planRegistrationFriendInsert(1000, 23, 17, raw)
		registrationPlanPending20261108(t, plan, err)
	}
	plan, err = planRegistrationFriendInsert(1000, 23, 17, strings.Repeat("n", 50)+"  ")
	if err != nil || plan.args[4] != strings.Repeat("n", 50) {
		t.Fatalf("friend allowed excess spaces differ: %v", err)
	}
}
