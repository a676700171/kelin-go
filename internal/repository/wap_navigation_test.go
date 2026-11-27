package repository

import (
	"context"
	"errors"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPNavigationNamedConstructorBeforeParse(t *testing.T) {
	text := legacy.TextFromString
	for _, pair := range [][2]legacy.Text{{nil, text("7")}, {text("bad"), nil}, {text("42"), nil}, {text("42"), text("bad")}, {text("9223372036854775808"), text("7")}} {
		var stages []string
		runtime := &WAPBLLRuntime{Resolve: func(name legacy.Text) (*WAPBLLConnection, error) {
			stages = append(stages, "resolve")
			if name.String() != "saved-owner" {
				t.Fatal("wrong named constructor owner")
			}
			return nil, nil
		}}
		_, err := runtime.WAPNavigationClassInfo(context.Background(), func() (legacy.Text, error) { stages = append(stages, "instance"); return text("saved-owner"), nil }, pair[0], pair[1])
		if err == nil || !reflect.DeepEqual(stages, []string{"instance", "resolve"}) {
			t.Fatalf("constructor/parse order=%v err=%v", stages, err)
		}
		if pair[0] == nil || pair[0].String() == "42" && pair[1] == nil {
			if !errors.Is(err, auth.ErrWAPClassInfoArgumentNull) {
				t.Fatal("null parse changed", err)
			}
		}
	}
	stop := errors.New("original named resolution failed")
	runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { return nil, stop }}
	if _, err := runtime.WAPNavigationClassInfo(context.Background(), func() (legacy.Text, error) { return text("owner"), nil }, nil, nil); !errors.Is(err, stop) {
		t.Fatal("parse masked constructor error", err)
	}
}

func TestWAPNavigationDALRetainsResolvedOwner(t *testing.T) {
	first, mock := testRepo(t)
	second, _ := testRepo(t)
	connection := &WAPBLLConnection{Users: first, Identity: legacy.TextFromString("first")}
	calls := 0
	runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { calls++; return connection, nil }}
	instance := legacy.TextFromString("saved-owner")
	dal, err := runtime.NewNavigationDAL(instance)
	if err != nil {
		t.Fatal(err)
	}
	instance[0] = 'X'
	connection.Users = second
	connection.Identity[0] = 'X'
	runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) { t.Fatal("saved DAL re-resolved"); return nil, nil }
	mock.ExpectQuery(classInfoByID).WithArgs(int64(42), int64(7)).WillReturnRows(sqlmock.NewRows(make([]string, 29)))
	model, err := dal.GetModel(context.Background(), 42, 7)
	if err != nil || model != nil || calls != 1 || dal.instance.String() != "saved-owner" || dal.connection.Identity.String() != "first" {
		t.Fatalf("saved owner changed: model=%v err=%v calls=%d", model, err, calls)
	}
}

func TestWAPNavigationBindingIsLazyAndRetainsGetterObserver(t *testing.T) {
	text := legacy.TextFromString
	reads := 0
	runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { t.Fatal("root constructed a DAL"); return nil, nil }}
	p := runtime.BindNavigation(context.Background(), func() (legacy.Text, error) { t.Fatal("root read _InstanceName"); return nil, nil }, auth.WAPNavigationSteps{
		ObserveRead: func(any, string, any) error { reads++; return nil },
	})
	got, err := auth.GetWAPNavigation(&auth.WAPWMLContext{ClassID: text("0")}, p)
	if err != nil || got == nil || len(got) != 0 || reads != 3 {
		t.Fatalf("root result=%#v err=%v reads=%d", got, err, reads)
	}
}

// These are mapper/owner tests against existing original fixed vectors, not
// evidence of a live MySQL dataset or original HTTP navigation composition.
func TestWAPNavigationNamedDALOriginalClassProjection(t *testing.T) {
	cases, _ := classInfoFixtures(t)
	queryFailure := errors.New("controlled query failure")
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			repo, mock := testRepo(t)
			resolveCalls := 0
			runtime := &WAPBLLRuntime{Resolve: func(name legacy.Text) (*WAPBLLConnection, error) {
				resolveCalls++
				if name.String() != "named-class-owner" {
					t.Fatal("wrong named class owner")
				}
				return &WAPBLLConnection{Users: repo, Identity: legacy.TextFromString("named-class-owner")}, nil
			}}
			expect := mock.ExpectQuery(classInfoByID).WithArgs(c.SiteID, c.ClassID)
			if c.FailQuery {
				expect.WillReturnError(queryFailure)
			} else {
				expect.WillReturnRows(adminRows(t, c.adminFixture))
			}
			model, err := runtime.WAPNavigationClassInfo(context.Background(), func() (legacy.Text, error) { return legacy.TextFromString("named-class-owner"), nil }, legacy.TextFromString(strconv.FormatInt(c.SiteID, 10)), legacy.TextFromString(strconv.FormatInt(c.ClassID, 10)))
			kind := ""
			switch {
			case err == nil:
			case errors.Is(err, queryFailure):
				kind = "System.InvalidOperationException"
			case errors.Is(err, legacy.ErrCLRFormat):
				kind = "System.FormatException"
			case errors.Is(err, legacy.ErrCLROverflow):
				kind = "System.OverflowException"
			default:
				t.Fatalf("unrecognized class error: %v", err)
			}
			wantKind := ""
			if c.Result.Exception != nil {
				wantKind = *c.Result.Exception
			}
			if kind != wantKind || resolveCalls != 1 {
				t.Fatalf("class error=%v resolve=%d want %s", err, resolveCalls, wantKind)
			}
			var got map[string]*string
			if model != nil {
				got = make(map[string]*string)
				v, typ := reflect.ValueOf(*model), reflect.TypeOf(*model)
				for i := 0; i < v.NumField(); i++ {
					name := typ.Field(i).Tag.Get("legacy")
					if name == "HangBiaoShi" {
						if model.HangBiaoShi != 0 {
							t.Fatal("unprojected field changed")
						}
						continue
					}
					var value string
					switch field := v.Field(i).Interface().(type) {
					case legacy.Text:
						if field == nil {
							t.Fatalf("DAL text became constructor null: %s", name)
						}
						value = field.String()
					case int64:
						value = strconv.FormatInt(field, 10)
					case time.Time:
						value = field.Format("2006-01-02T15:04:05.0000000")
					default:
						t.Fatalf("unmapped model field: %s", name)
					}
					got[name] = &value
				}
			}
			if !reflect.DeepEqual(got, c.Result.Model) {
				t.Fatalf("named class model differs: got %#v want %#v", got, c.Result.Model)
			}
		})
	}
}
