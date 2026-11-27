package httpapp

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

const bookAddFriendsMetadata = "SELECT COLUMN_NAME,DATA_TYPE,COLUMN_TYPE FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='user_Info' ORDER BY ORDINAL_POSITION"
const bookAddFriendsColumns = "userid,siteid,purpost,name,sex,age,CM,KG,city,birthday,nation,star,blood,education,profession,monthpay,religion,love,nature,looks,marriage,QQ,Email,speciality,condition,aphorism,loveClothes,loveStar,loveAnimal,loveFood,loveColor,loveMusic,other"

func bookAddFriendsProjection() string {
	columns := strings.Split(bookAddFriendsColumns, ",")
	for i, name := range columns {
		columns[i] = "`" + name + "` AS `" + name + "`"
	}
	return "SELECT " + strings.Join(columns, ",") + ",COUNT(*) OVER () AS `__user_info_count` FROM `user_Info` WHERE `userid`=? AND `siteid`=? LIMIT 1"
}

func bookAddFriendsMetadataRows() *sqlmock.Rows {
	rows := sqlmock.NewRows([]string{"COLUMN_NAME", "DATA_TYPE", "COLUMN_TYPE"})
	for i, name := range strings.Split(bookAddFriendsColumns, ",") {
		dataType := "longtext"
		if i < 2 {
			dataType = "bigint"
		}
		rows.AddRow(name, dataType, dataType)
	}
	return rows
}

func TestWAPBookAddFriendsBindingPreservesOverride(t *testing.T) {
	ctx := context.Background()
	s, current := bookAddTransportState(t), bookAddTransportState(t)
	resolves, calls := 0, 0
	stop := errors.New("existing Friends override")
	f := LegacyFlow{WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		return nil, errors.New("unexpected resolver")
	}}}
	p := f.bindBookAddPage(ctx, s, nil, auth.WAPHomepageSteps{}, auth.WAPBookAddPageSteps{
		Friends: func(got *auth.WAPBookAddState, user, site int64) (legacy.Text, error) {
			calls++
			if got != current || user != 123 || site != 456 {
				t.Fatal("override frame or input changed")
			}
			return legacy.TextFromString("existing-result"), stop
		},
	})
	if calls != 0 || resolves != 0 {
		t.Fatal("binding eagerly executed Friends dependencies")
	}
	value, err := p.Friends(current, 123, 456)
	if value.String() != "existing-result" || err != stop || calls != 1 || resolves != 0 {
		t.Fatal("existing Friends override replaced", value, err)
	}
}

func TestWAPBookAddFriendsBindingLazySavedOwnerAndLiveIDs(t *testing.T) {
	text := legacy.TextFromString
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	wrong, unused, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer wrong.Close()
	bound, current := bookAddTransportState(t), bookAddTransportState(t)
	bound.InstanceName = text("bound-stale-instance")
	current.InstanceName, current.UserID, current.SiteID = text("current-instance"), text("999"), text("888")
	current.User, current.Site = &auth.WAPUserModel{UserID: 1}, &auth.WAPUserModel{SiteID: 2}
	member, owner, nextOwner := &auth.WAPUserModel{UserID: 77}, &auth.WAPUserModel{SiteID: 7000}, &auth.WAPUserModel{SiteID: 7001}
	stages := []string{}
	runtime := &repository.WAPBLLRuntime{}
	runtime.Resolve = func(instance legacy.Text) (*repository.WAPBLLConnection, error) {
		stages = append(stages, "resolve:"+instance.String())
		if instance.String() != "current-instance" {
			t.Fatal("Friends did not use current frame InstanceName", instance)
		}
		current.User, current.Site = member, owner
		current.InstanceName = text("later-instance")
		runtime.Resolve = func(legacy.Text) (*repository.WAPBLLConnection, error) {
			t.Fatal("GetModel re-resolved the saved BLL")
			return nil, nil
		}
		return &repository.WAPBLLConnection{Users: repository.Users{DB: db}, CommandDB: wrong, Identity: instance}, nil
	}
	access := auth.WAPUserModelAccessors()
	base := auth.WAPHomepageSteps{Body: auth.WAPLoadBodySteps{User: auth.WAPBodyUserSteps{
		UserNumber: func(model any, name string) (int64, error) {
			stages = append(stages, "number:"+name)
			if name == "userid" {
				if model != member {
					t.Fatal("user getter reused pre-constructor model")
				}
				current.Site = nextOwner
			} else if model != nextOwner || name != "siteid" {
				t.Fatal("site getter reused previous page model")
			}
			return access.UserNumber(model, name)
		},
		UserText: access.UserText,
	}}}
	f := LegacyFlow{Users: repository.Users{DB: wrong}, WAPBLL: runtime}
	p := f.bindBookAddPage(context.Background(), bound, nil, base, auth.WAPBookAddPageSteps{})
	if p.Friends == nil || len(stages) != 0 {
		t.Fatal("Friends binding absent or eager")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	mock.ExpectQuery(bookAddFriendsMetadata).WillReturnRows(bookAddFriendsMetadataRows()).RowsWillBeClosed()
	mock.ExpectQuery(bookAddFriendsProjection()).WithArgs(int64(77), int64(7001)).WillReturnRows(sqlmock.NewRows(append(strings.Split(bookAddFriendsColumns, ","), "__user_info_count"))).RowsWillBeClosed()
	value, err := p.Friends(current, 123, 456)
	if err != nil || value.String() != "\u8bf7\u5148\u5b8c\u5584\u4ea4\u53cb\u8d44\u6599\uff01" {
		t.Fatal("zero-row Friends lookup changed", value, err)
	}
	if !reflect.DeepEqual(stages, []string{"resolve:current-instance", "number:userid", "number:siteid"}) {
		t.Fatal("BLL construction/live getter order changed", stages)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	if err := unused.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPBookAddFriendsBindingConstructorFailurePrecedesGetters(t *testing.T) {
	for _, missingRuntime := range []bool{false, true} {
		t.Run(map[bool]string{false: "resolver-error", true: "missing-runtime"}[missingRuntime], func(t *testing.T) {
			s := bookAddTransportState(t)
			s.InstanceName = legacy.TextFromString("saved-source-instance")
			stop := errors.New("constructor resolver error")
			resolves, getters := 0, 0
			f := LegacyFlow{}
			if !missingRuntime {
				f.WAPBLL = &repository.WAPBLLRuntime{Resolve: func(name legacy.Text) (*repository.WAPBLLConnection, error) {
					resolves++
					if name.String() != "saved-source-instance" {
						t.Fatal("constructor instance changed")
					}
					return nil, stop
				}}
			}
			base := auth.WAPHomepageSteps{Body: auth.WAPLoadBodySteps{User: auth.WAPBodyUserSteps{UserNumber: func(any, string) (int64, error) {
				getters++
				t.Fatal("getter preceded failed BLL constructor")
				return 0, nil
			}}}}
			p := f.bindBookAddPage(context.Background(), s, nil, base, auth.WAPBookAddPageSteps{})
			if resolves != 0 || getters != 0 {
				t.Fatal("binder eagerly entered constructor")
			}
			value, err := p.Friends(s, 8, 9)
			want := stop
			if missingRuntime {
				want = auth.ErrWAPUserInfoPending
			}
			if value != nil || !errors.Is(err, want) || getters != 0 || !missingRuntime && resolves != 1 {
				t.Fatal("constructor failure replaced with missing record", value, err, resolves, getters)
			}
		})
	}
}

func TestWAPBookAddFriendsBindingMissingTableIsNotMissingRecord(t *testing.T) {
	for _, missingMetadata := range []bool{true, false} {
		t.Run(map[bool]string{true: "absent-projection", false: "lookup-table-error"}[missingMetadata], func(t *testing.T) {
			db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			s := bookAddTransportState(t)
			s.InstanceName = legacy.TextFromString("friends-table-instance")
			s.User, s.Site = &auth.WAPUserModel{UserID: 17}, &auth.WAPUserModel{SiteID: 1000}
			f := LegacyFlow{WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
				return &repository.WAPBLLConnection{Users: repository.Users{DB: db}}, nil
			}}}
			base := auth.WAPHomepageSteps{Body: auth.WAPLoadBodySteps{User: auth.WAPUserModelAccessors()}}
			p := f.bindBookAddPage(context.Background(), s, nil, base, auth.WAPBookAddPageSteps{})
			want := error(auth.ErrWAPUserInfoPending)
			if missingMetadata {
				mock.ExpectQuery(bookAddFriendsMetadata).WillReturnRows(sqlmock.NewRows([]string{"COLUMN_NAME", "DATA_TYPE", "COLUMN_TYPE"})).RowsWillBeClosed()
			} else {
				want = &mysql.MySQLError{Number: 1146, Message: "Table 'fixture.user_Info' doesn't exist"}
				mock.ExpectQuery(bookAddFriendsMetadata).WillReturnRows(bookAddFriendsMetadataRows()).RowsWillBeClosed()
				mock.ExpectQuery(bookAddFriendsProjection()).WithArgs(int64(17), int64(1000)).WillReturnError(want)
			}
			value, err := p.Friends(s, 777, 888)
			if value != nil || !errors.Is(err, want) {
				t.Fatal("missing table incorrectly became missing profile", value, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
