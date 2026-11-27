package auth

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type siteSetDefaultNewFixture struct {
	s       *WAPSiteSetDefaultState
	p       WAPSiteSetDefaultPageSteps
	values  map[string]legacy.Text
	events  []string
	link    legacy.Text
	sql     legacy.Text
	caught  error
	writes  int
	version legacy.Text
	check   int64
}

func newSiteSetDefaultNewFixture(t *testing.T) *siteSetDefaultNewFixture {
	t.Helper()
	x := legacy.TextFromString
	s, err := NewWAPSiteSetDefaultState(func(key legacy.Text) (legacy.Text, error) {
		if key.String() != "InstanceName" {
			t.Fatal(key.String())
		}
		return x("saved-instance"), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	s.SiteID, s.UserID = x("1000"), x("1051")
	s.Site, s.User = &WAPUserModel{}, &WAPUserModel{ManagerLevel: x("|00|01|")}
	f := &siteSetDefaultNewFixture{s: s, values: map[string]legacy.Text{}, version: x(""), link: x("4")}
	f.p = WAPSiteSetDefaultPageSteps{
		RequestValue: func(key legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "request:"+key.String())
			v, ok := f.values[key.String()]
			if !ok {
				return x(""), nil
			}
			return v, nil
		},
		UserText: func(model any, name string) (legacy.Text, error) {
			f.events = append(f.events, "text:"+name)
			if name == "Version" && model == f.s.Site {
				return f.version, nil
			}
			return WAPUserModelAccessors().UserText(model, name)
		},
		UserNumber: func(model any, name string) (int64, error) {
			f.events = append(f.events, "number:"+name)
			if model != f.s.Site || name != "isCheckSite" {
				t.Fatal("wrong site number getter")
			}
			return f.check, nil
		},
		SiteDefault: func(v legacy.Text, slot int32) (legacy.Text, error) {
			f.events = append(f.events, "default:"+strconv.Itoa(int(slot)))
			return legacy.WAPSiteDefault(v, slot), nil
		},
		IsNumeric: func(v legacy.Text) (bool, error) {
			f.events = append(f.events, "numeric:"+v.String())
			return legacy.CLRIsNumericZhCN(v)
		},
		GetShowLink: func() (legacy.Text, error) {
			f.events = append(f.events, "link-get")
			return f.link, nil
		},
		SetShowLink: func(v legacy.Text) error {
			f.events = append(f.events, "link-set:"+v.String())
			f.link = v
			return nil
		},
		ParseInt32: func(v legacy.Text) (int32, error) {
			f.events = append(f.events, "parse:"+v.String())
			return wapBookViewParseInt32(v)
		},
		IsCheckUserManager: func(id, level, admins, back legacy.Text) error {
			f.events = append(f.events, "manager")
			if id.String() != "1051" || level.String() != "|00|01|" || admins == nil || len(admins) != 0 || back.String() != "admin/basesitemodifywml.aspx?siteid=1000" {
				t.Fatal("manager arguments changed")
			}
			return nil
		},
		UpdateSQL: func(v legacy.Text) error {
			f.events = append(f.events, "update")
			f.sql, f.writes = v, f.writes+1
			return nil
		},
		ExceptionText: func(err error) (legacy.Text, error) {
			f.events = append(f.events, "exception-text")
			f.caught = err
			return x("raw-exception"), nil
		},
		ErrorToString: func(v legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "error-to-string")
			if v.String() != "raw-exception" {
				t.Fatal("formatter order")
			}
			return x("mapped-error"), nil
		},
	}
	return f
}

func (f *siteSetDefaultNewFixture) post() {
	f.values["action"] = legacy.TextFromString("gomod")
	for i := 0; i < 33; i++ {
		f.values["par"+strconv.Itoa(i)] = legacy.TextFromString("0")
	}
	f.values["par8"] = legacy.TextFromString("100")
}

func TestWAPSiteSetDefaultNewConstructorAndMissingContext(t *testing.T) {
	x := legacy.TextFromString
	f := newSiteSetDefaultNewFixture(t)
	if f.s.Instance.String() != "saved-instance" || f.s.WAPLoadBodyState == nil || f.s.SIDReadState == nil {
		t.Fatal("constructor state")
	}
	for _, v := range append([]legacy.Text{f.s.Action, f.s.INFO, f.s.ERROR, f.s.IsCheckInfo}, f.s.Params[:]...) {
		if v == nil || len(v) != 0 {
			t.Fatal("initializer must be empty string, not null")
		}
	}
	probe := errors.New("config")
	s, err := NewWAPSiteSetDefaultState(func(legacy.Text) (legacy.Text, error) { return x("unused"), probe })
	if err != probe || s.WAPLoadBodyState != nil || s.Action != nil {
		t.Fatal("config failure must precede initializers and base")
	}
	if _, err := NewWAPSiteSetDefaultState(nil); !errors.Is(err, ErrWAPSiteSetDefaultPending) {
		t.Fatal(err)
	}
	for _, state := range []*WAPSiteSetDefaultState{nil, {}, {WAPLoadBodyState: &WAPLoadBodyState{}}} {
		if err := LoadWAPSiteSetDefaultPage(state, f.p); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
	}
}

func TestWAPSiteSetDefaultNewGETInitializationAndPermissionOrder(t *testing.T) {
	for _, check := range []int64{0, 1, 2} {
		f := newSiteSetDefaultNewFixture(t)
		f.check = check
		if err := LoadWAPSiteSetDefaultPage(f.s, f.p); err != nil {
			t.Fatal(err)
		}
		if f.s.Params[6].String() != "4" || f.s.Params[22].String() != "1000" || !slices.Equal(f.s.Params[29], wapSiteDefaultSignature()) || f.writes != 0 {
			t.Fatal("initial defaults")
		}
		if (f.s.Params[30].String() == "1") != (check == 1) || (len(f.s.IsCheckInfo) != 0) != (check == 1) {
			t.Fatal("exact isCheckSite==1")
		}
		want := []string{"request:action"}
		for _, i := range []int{0, 1, 2, 3, 4, 5} {
			want = append(want, "text:Version", fmt.Sprint("default:", i))
		}
		want = append(want, "link-get")
		for _, i := range []int{7, 8, 9} {
			want = append(want, "text:Version", fmt.Sprint("default:", i))
		}
		want = append(want, "text:Version", "text:Version", "default:17", "numeric:", "text:managerlvl", "manager", "number:isCheckSite")
		if !slices.Equal(f.events, want) {
			t.Fatalf("GET order %v, want %v", f.events, want)
		}
	}
	f := newSiteSetDefaultNewFixture(t)
	parts := make([]string, 40)
	for i := range parts {
		parts[i] = strconv.Itoa(i)
	}
	f.version = legacy.TextFromString(strings.Join(parts, "|"))
	if err := LoadWAPSiteSetDefaultPage(f.s, f.p); err != nil {
		t.Fatal(err)
	}
	for i, v := range f.s.Params {
		want := strconv.Itoa(i)
		if i == 6 {
			want = "4"
		}
		if v.String() != want {
			t.Fatalf("slot %d: %q", i, v.String())
		}
	}
}

func TestWAPSiteSetDefaultNewPOSTNormalizationAndExactSQL(t *testing.T) {
	x := legacy.TextFromString
	f := newSiteSetDefaultNewFixture(t)
	f.post()
	for _, i := range []int{0, 1, 2, 3, 4, 6, 7, 13, 14, 15, 17, 18, 19, 23, 24, 25, 26, 27, 28, 30, 31} {
		f.values[fmt.Sprint("par", i)] = x("invalid")
	}
	f.values["par5"], f.values["par8"], f.values["par9"] = x("10001"), x("501"), x("501")
	f.values["par22"], f.values["par29"] = x("invalid"), x("||")
	for _, i := range []int{10, 11, 12, 16, 20, 21} {
		f.values[fmt.Sprint("par", i)] = x("a|b")
	}
	f.values["par32"] = x(" x|y' ")
	if err := LoadWAPSiteSetDefaultPage(f.s, f.p); err != nil || f.caught != nil || f.writes != 1 || f.s.INFO.String() != "OK" || f.link.String() != "0" {
		t.Fatalf("POST %v / %v", err, f.caught)
	}
	want := make([]legacy.Text, 33)
	for i := range want {
		want[i] = x("0")
	}
	want[5], want[8], want[9], want[22] = x("10000"), x("500"), x("500"), x("1000")
	want[10], want[11] = x("a\uff5cb"), x("a\uff5cb")
	for _, i := range []int{12, 16, 20, 21} {
		want[i] = x("ab")
	}
	want[29], want[32] = wapSiteDefaultSignature(), x(" x|y' ")
	if !reflect.DeepEqual(f.s.Params[:], want) {
		t.Fatalf("normalized slots %v", f.s.Params)
	}
	joined := legacy.Text{}
	for i, v := range want {
		if i > 0 {
			joined = append(joined, '|')
		}
		joined = append(joined, v...)
	}
	wantSQL := concatWAPGateText(x("update [user] set version='"), joined, x("' where userid=1000"))
	if !slices.Equal(f.sql, wantSQL) {
		t.Fatal("SQL must preserve original unescaped text and siteid, not actor userid")
	}
	start := slices.Index(f.events, "request:par0")
	order := []string{}
	for i := 0; i < 33; i++ {
		order = append(order, fmt.Sprint("request:par", i))
	}
	for i := 0; i <= 9; i++ {
		order = append(order, "numeric:"+f.values[fmt.Sprint("par", i)].String())
	}
	order = append(order, "link-set:0", "parse:10001", "parse:501", "parse:500", "parse:501")
	for _, i := range []int{13, 14, 15, 17, 18, 19, 22, 23, 24, 25, 26, 27, 28, 30} {
		order = append(order, "numeric:"+f.values[fmt.Sprint("par", i)].String())
	}
	order = append(order, "number:isCheckSite", "numeric:invalid", "update")
	if !slices.Equal(f.events[start:], order) {
		t.Fatalf("POST order %v", f.events[start:])
	}
}

func TestWAPSiteSetDefaultNewNumericProfilesAndBoundaryValues(t *testing.T) {
	x := legacy.TextFromString
	for _, reference := range []bool{false, true} {
		for _, value := range []string{"", "bad", " -0 ", "-1", "0", "49", "50", "500", "501", " +0050 ", "2147483647", "2147483648", "9223372036854775807", "9223372036854775808"} {
			for _, slot := range []int{5, 8, 9} {
				f := newSiteSetDefaultNewFixture(t)
				f.post()
				fn := legacy.CLRIsNumericZhCN
				if reference {
					fn = WAPAlbumListReferenceIsNumeric
				}
				f.p.IsNumeric = fn
				f.values[fmt.Sprint("par", slot)] = x(value)
				valid, err := fn(x(value))
				if err != nil {
					t.Fatal(err)
				}
				want := value
				if !valid {
					want = "0"
				}
				n, parseErr := wapBookViewParseInt32(x(want))
				if err := LoadWAPSiteSetDefaultPage(f.s, f.p); err != nil {
					t.Fatal(err)
				}
				if parseErr != nil {
					if !errors.Is(f.caught, legacy.ErrCLROverflow) || f.writes != 0 || f.s.INFO.String() != "" {
						t.Fatalf("Int64 admission must not erase Int32 overflow %d/%q", slot, value)
					}
					continue
				}
				switch {
				case slot == 5 && n > 10000:
					want = "10000"
				case slot == 8 && n > 500, slot == 9 && n > 500:
					want = "500"
				case slot == 8 && n < 50:
					want = "50"
				}
				if f.caught != nil || f.writes != 1 || f.s.Params[slot].String() != want {
					t.Fatalf("profile=%t slot=%d input=%q got=%q caught=%v want=%q", reference, slot, value, f.s.Params[slot].String(), f.caught, want)
				}
			}
		}
	}
}

func TestWAPSiteSetDefaultNewUTF16TruncationAndUncheckedSlots(t *testing.T) {
	f := newSiteSetDefaultNewFixture(t)
	f.post()
	text := append(legacy.TextFromString(strings.Repeat("a", 49)), 0xd83d, 0xde00, 'z')
	f.values["par29"] = text
	f.values["par32"] = legacy.Text{0xd800, '|', 'z'}
	f.values["par2"] = legacy.TextFromString(" +00027 ")
	if err := LoadWAPSiteSetDefaultPage(f.s, f.p); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.s.Params[29], text[:50]) || f.s.Params[29][49] != 0xd83d || !slices.Equal(f.s.Params[32], f.values["par32"]) || f.s.Params[2].String() != " +00027 " {
		t.Fatal("UTF16 boundary, unchecked par32, or valid numeric spelling changed")
	}
	if !slices.Contains(f.sql, uint16(0xd800)) || !slices.Contains(f.sql, uint16(0xd83d)) {
		t.Fatal("UTF16 must survive until DAL encoding")
	}
	for _, slot := range []int{0, 1, 3, 4, 6, 7, 13, 14, 15, 17, 18, 19, 22, 23, 24, 25, 26, 27, 28, 30, 31} {
		f := newSiteSetDefaultNewFixture(t)
		f.post()
		f.values[fmt.Sprint("par", slot)] = legacy.TextFromString("9223372036854775807")
		if err := LoadWAPSiteSetDefaultPage(f.s, f.p); err != nil || f.writes != 1 || f.s.Params[slot].String() != "9223372036854775807" {
			t.Fatalf("must not invent enum clamp for slot %d: %v", slot, err)
		}
	}
}

func TestWAPSiteSetDefaultNewFailurePrecedenceAndCommittedLink(t *testing.T) {
	for _, slot := range []int{5, 8, 9} {
		f := newSiteSetDefaultNewFixture(t)
		f.post()
		f.values["par6"] = legacy.TextFromString("3")
		f.values[fmt.Sprint("par", slot)] = legacy.TextFromString("2147483648")
		f.values["par13"] = legacy.TextFromString("invalid-late")
		if err := LoadWAPSiteSetDefaultPage(f.s, f.p); err != nil || !errors.Is(f.caught, legacy.ErrCLROverflow) || f.link.String() != "3" || f.s.Params[13].String() != "invalid-late" || f.writes != 0 || f.s.ERROR.String() != "mapped-error" {
			t.Fatalf("parse failure slot %d: %v / %v", slot, err, f.caught)
		}
		if slices.Contains(f.events, "numeric:invalid-late") || !slices.Equal(f.events[len(f.events)-2:], []string{"exception-text", "error-to-string"}) {
			t.Fatal("late validation ran after parse failure")
		}
	}
	for _, slot := range []int{10, 11, 12, 16, 20, 21, 29} {
		f := newSiteSetDefaultNewFixture(t)
		f.post()
		f.values[fmt.Sprint("par", slot)] = nil
		if err := LoadWAPSiteSetDefaultPage(f.s, f.p); err != nil || !errors.Is(f.caught, legacy.ErrCLRNullString) || f.link.String() != "4" || f.writes != 0 || f.s.Params[slot] == nil {
			t.Fatalf("Replace failure must precede assignment %d: %v / %v", slot, err, f.caught)
		}
		if slices.Contains(f.events, "request:par"+strconv.Itoa(slot+1)) {
			t.Fatal("request read after null Replace")
		}
	}
	f := newSiteSetDefaultNewFixture(t)
	f.post()
	f.check = 1
	f.values["par30"] = legacy.TextFromString("0")
	probe := errors.New("database")
	f.p.UpdateSQL = func(sql legacy.Text) error { f.sql = sql; f.writes++; return probe }
	if err := LoadWAPSiteSetDefaultPage(f.s, f.p); err != nil || f.caught != probe || f.s.INFO.String() != "" || f.s.Params[30].String() != "1" || len(f.s.IsCheckInfo) == 0 || f.writes != 1 {
		t.Fatal("failed write must not say OK; forced review survives failure")
	}
}

func TestWAPSiteSetDefaultNewPermissionAndCatchBoundaries(t *testing.T) {
	probe := errors.New("permission-stop")
	f := newSiteSetDefaultNewFixture(t)
	f.post()
	f.p.IsCheckUserManager = func(legacy.Text, legacy.Text, legacy.Text, legacy.Text) error { return probe }
	if err := LoadWAPSiteSetDefaultPage(f.s, f.p); err != probe || f.caught != nil || f.writes != 0 || slices.Contains(f.events, "request:par0") || slices.Contains(f.events, "number:isCheckSite") {
		t.Fatal("permission failure belongs outside submit catch")
	}
	f = newSiteSetDefaultNewFixture(t)
	f.post()
	get := f.p.RequestValue
	f.p.RequestValue = func(k legacy.Text) (legacy.Text, error) {
		if k.String() == "par3" {
			return nil, probe
		}
		return get(k)
	}
	if err := LoadWAPSiteSetDefaultPage(f.s, f.p); err != nil || f.caught != probe || f.writes != 0 || f.s.Params[2].String() != "0" || f.s.Params[3].String() != "" {
		t.Fatal("request failure must preserve earlier assignments and enter submit catch")
	}
	f = newSiteSetDefaultNewFixture(t)
	f.post()
	f.p.UpdateSQL = func(legacy.Text) error { return probe }
	f.p.ExceptionText = func(error) (legacy.Text, error) { return nil, probe }
	if err := LoadWAPSiteSetDefaultPage(f.s, f.p); err != probe || f.s.ERROR.String() != "" || f.s.INFO.String() != "" || slices.Contains(f.events, "error-to-string") {
		t.Fatal("failure inside catch must escape")
	}
}

func TestWAPSiteSetDefaultNewPendingAndActionAdmission(t *testing.T) {
	for _, remove := range []func(*WAPSiteSetDefaultPageSteps){
		func(p *WAPSiteSetDefaultPageSteps) { p.UpdateSQL = nil },
		func(p *WAPSiteSetDefaultPageSteps) { p.SetShowLink = nil },
		func(p *WAPSiteSetDefaultPageSteps) { p.IsNumeric = nil },
		func(p *WAPSiteSetDefaultPageSteps) { p.SiteDefault = nil },
		func(p *WAPSiteSetDefaultPageSteps) { p.GetShowLink = nil },
		func(p *WAPSiteSetDefaultPageSteps) { p.IsCheckUserManager = nil },
	} {
		f := newSiteSetDefaultNewFixture(t)
		f.post()
		remove(&f.p)
		if err := LoadWAPSiteSetDefaultPage(f.s, f.p); !errors.Is(err, ErrWAPSiteSetDefaultPending) || f.s.INFO.String() != "" || f.caught != nil || f.writes != 0 {
			t.Fatalf("pending cannot become business-error/success: %v", err)
		}
	}
	for _, action := range []string{"", "GOMOD", " gomod", "save"} {
		f := newSiteSetDefaultNewFixture(t)
		f.post()
		f.values["action"] = legacy.TextFromString(action)
		if err := LoadWAPSiteSetDefaultPage(f.s, f.p); err != nil || f.writes != 0 || slices.Contains(f.events, "request:par0") {
			t.Fatal("original action uses exact ordinal gomod, not verb or case folding")
		}
	}
	f := newSiteSetDefaultNewFixture(t)
	f.post()
	probe := errors.New("unsupported-storage")
	f.p.UpdateSQL = func(legacy.Text) error { return probe }
	f.p.IsPending = func(err error) bool { return err == probe }
	if err := LoadWAPSiteSetDefaultPage(f.s, f.p); err != probe || f.caught != nil || f.s.INFO.String() != "" {
		t.Fatal("pending storage must not synthesize a CLR exception")
	}
}
