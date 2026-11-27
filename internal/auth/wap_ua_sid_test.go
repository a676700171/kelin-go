package auth

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

type uaSIDOperation struct {
	Kind, Name string
	Text       legacy.Text
	Result     bool
}

type uaSIDFixture struct {
	WebsiteSHA256   string `json:"website_sha256"`
	ClassSHA256     string `json:"class_sha256"`
	PredicateUnits  int    `json:"predicate_units"`
	PredicateBitmap string `json:"predicate_bitmap"`
	PredicateCases  []struct {
		Input  legacy.Text
		Result bool
	} `json:"predicate_cases"`
	Cases []struct {
		Input struct {
			Entry        int
			Mailbox      legacy.Text
			UserNickname legacy.Text `json:"user_nickname"`
			NullUser     bool        `json:"null_user"`
			Failure      string
		}
		Initial, Result map[string]legacy.Text
		Exception       *string
		Events          []string
		Operations      []uaSIDOperation
		UserSame        bool        `json:"user_same"`
		UserMailbox     legacy.Text `json:"user_mailbox"`
		UserNickname    legacy.Text `json:"user_nickname"`
	}
}

func readUASIDFixture(t *testing.T) uaSIDFixture {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "csharp_wap_ua_sid.json"))
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "B01531B1E97046CD3820D33633BC9FDFEEAEC80B11577B5333C53D51035C18F3" {
		t.Fatal("original UA/SID fixture changed")
	}
	var fixture uaSIDFixture
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.WebsiteSHA256 != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" ||
		fixture.ClassSHA256 != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" ||
		fixture.PredicateUnits != 65536 || len(fixture.PredicateCases) != 21 || len(fixture.Cases) != 472 {
		t.Fatal("incomplete original UA/SID evidence")
	}
	return fixture
}

func TestOriginalWAPNotChinese(t *testing.T) {
	f := readUASIDFixture(t)
	bitmap, err := base64.StdEncoding.DecodeString(f.PredicateBitmap)
	if err != nil || len(bitmap) != 8192 {
		t.Fatal("incomplete original predicate bitmap", err)
	}
	for unit := 0; unit < 65536; unit++ {
		input := legacy.Text{uint16(unit)}
		want := bitmap[unit/8]&(1<<(unit%8)) != 0
		got, err := legacy.CLRIsNotChineseZhCN(input)
		if err != nil || got != want || len(input) != 1 || input[0] != uint16(unit) {
			t.Fatalf("unit U+%04X: got %v/%v, want %v; input %04X", unit, got, err, want, input)
		}
	}
	for n, c := range f.PredicateCases {
		got, err := legacy.CLRIsNotChineseZhCN(c.Input)
		if err != nil || got != c.Result {
			t.Fatalf("predicate case %d: got %v/%v, want %v", n, got, err, c.Result)
		}
	}
}

func uaSIDFields(s *WAPUASIDState) map[string]*legacy.Text {
	return map[string]*legacy.Text{"ver": &s.Ver, "cs": &s.CS, "lang": &s.Lang, "myua": &s.MyUA,
		"width": &s.Width, "TJ": &s.TJ, "sid1": &s.SID1, "sid2": &s.SID2, "nickname": &s.Nickname}
}

func TestOriginalWAPUASID(t *testing.T) {
	fixture := readUASIDFixture(t)
	for n, c := range fixture.Cases {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			s := &WAPUASIDState{SIDReadState: &SIDReadState{}}
			for name, field := range uaSIDFields(s) {
				value, ok := c.Initial[name]
				if !ok {
					t.Fatal("missing initial field", name)
				}
				*field = value
			}
			if len(c.Initial) != 10 || len(c.Result) != 10 || !reflect.DeepEqual(c.Initial["sid"], c.Result["sid"]) {
				t.Fatal("interval crossed original sid/class entry")
			}
			type userModel struct{ Mailbox, Nickname legacy.Text }
			var user *userModel
			if !c.Input.NullUser {
				user = &userModel{Mailbox: c.Input.Mailbox, Nickname: c.Input.UserNickname}
				s.User = user
			}
			originalUser := s.User
			events, operations := []string{}, []uaSIDOperation{}
			failure := errors.New("probe:" + c.Input.Failure)
			event := func(name string) error {
				events = append(events, name)
				if c.Input.Failure == name {
					return failure
				}
				return nil
			}
			steps := WAPUASIDSteps{
				UserText: func(model any, property string) (legacy.Text, error) {
					if model != user || user == nil {
						t.Fatal("changed original user identity")
					}
					if err := event("get:" + property); err != nil {
						return nil, err
					}
					var value legacy.Text
					switch property {
					case "MailServerUserName":
						value = user.Mailbox
					case "nickname":
						var err error
						value, err = ReadWAPNickname(&user.Nickname)
						if err != nil {
							return nil, err
						}
					default:
						t.Fatal("unexpected UA property", property)
					}
					operations = append(operations, uaSIDOperation{Kind: "get", Name: property, Text: value})
					return value, nil
				},
				IsNotChinese: func(value legacy.Text) (bool, error) {
					if err := event("not-chinese"); err != nil {
						return false, err
					}
					result, err := legacy.CLRIsNotChineseZhCN(value)
					if err == nil {
						operations = append(operations, uaSIDOperation{Kind: "predicate", Name: "isNotChinese", Text: value, Result: result})
					}
					return result, err
				},
			}
			next := WAPUserGateMemberUA
			if c.Input.Entry == 223 {
				next = WAPUserGateGuestNext
			} else if c.Input.Entry != 32 && c.Input.Entry != 85 && c.Input.Entry != 122 {
				t.Fatal("unexpected original UA entry")
			}
			err := ApplyWAPUASID(s, next, steps)
			var exception *string
			if err != nil {
				name := ""
				switch {
				case errors.Is(err, legacy.ErrCLRNullString):
					name = "System.NullReferenceException"
				case err == failure:
					name = "System.InvalidOperationException"
				default:
					t.Fatal("unexpected UA error", err)
				}
				exception = &name
			}
			if !reflect.DeepEqual(exception, c.Exception) || !reflect.DeepEqual(events, c.Events) || !reflect.DeepEqual(operations, c.Operations) {
				t.Fatalf("error %v/%v; events %v/%v; operations %v/%v", exception, c.Exception, events, c.Events, operations, c.Operations)
			}
			for name, field := range uaSIDFields(s) {
				if !reflect.DeepEqual(*field, c.Result[name]) {
					t.Errorf("partial field %s: %04X, want %04X", name, *field, c.Result[name])
				}
			}
			if !c.UserSame || s.User != originalUser {
				t.Fatal("user model replaced")
			}
			var mailbox, nickname legacy.Text
			if user != nil {
				mailbox, nickname = user.Mailbox, user.Nickname
			}
			if !reflect.DeepEqual(mailbox, c.UserMailbox) || !reflect.DeepEqual(nickname, c.UserNickname) {
				t.Fatal("original model getter side effect changed")
			}
		})
	}
}

func TestWAPUASIDPendingStopsAndGuestUsesOriginalPredicate(t *testing.T) {
	s := &WAPUASIDState{SIDReadState: &SIDReadState{MyUA: legacy.TextFromString("Nokia")}, User: &struct{}{}, SID2: legacy.TextFromString("old")}
	if err := ApplyWAPUASID(s, WAPUserGateMemberUA, WAPUASIDSteps{}); !errors.Is(err, ErrWAPUASIDPending) || !textEqual(s.SID2, "old") {
		t.Fatal("missing member adapter was treated as success", err)
	}
	if err := ApplyWAPUASID(s, WAPUserGateStopped, WAPUASIDSteps{}); !errors.Is(err, ErrWAPUASIDPending) || !textEqual(s.SID2, "old") {
		t.Fatal("stopped account gate reached UA/SID flow", err)
	}
	s.User = nil
	if err := ApplyWAPUASID(s, WAPUserGateGuestNext, WAPUASIDSteps{}); err != nil || !textEqual(s.MyUA, "Nokia") || !textEqual(s.SID2, "----Nokia--") {
		t.Fatal("guest required an unused member adapter or changed UA case", err, s)
	}
}

func TestWAPUASIDRereadsUserForNickname(t *testing.T) {
	first, second := &struct{ ID int }{1}, &struct{ ID int }{2}
	s := &WAPUASIDState{SIDReadState: &SIDReadState{MyUA: legacy.TextFromString("0")}, User: first}
	calls := 0
	err := ApplyWAPUASID(s, WAPUserGateMemberUA, WAPUASIDSteps{UserText: func(model any, property string) (legacy.Text, error) {
		calls++
		if property == "MailServerUserName" && model == first {
			s.User = second
			return legacy.TextFromString("Samsung"), nil
		}
		if property == "nickname" && model == second {
			return legacy.TextFromString("second-name"), nil
		}
		t.Fatal("user receiver was snapshotted across original getters")
		return nil, nil
	}})
	if err != nil || calls != 2 || !textEqual(s.Nickname, "second-name") || !textEqual(s.MyUA, "Samsung") {
		t.Fatal("original property read order changed", err)
	}
}
