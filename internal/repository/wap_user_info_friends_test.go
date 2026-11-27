package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const userInfoFriendsNames = "userid,siteid,purpost,name,sex,age,CM,KG,city,birthday,nation,star,blood,education,profession,monthpay,religion,love,nature,looks,marriage,QQ,Email,speciality,condition,aphorism,loveClothes,loveStar,loveAnimal,loveFood,loveColor,loveMusic,other"
const userInfoFriendsMetadata = "SELECT COLUMN_NAME,DATA_TYPE,COLUMN_TYPE FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='user_Info' ORDER BY ORDINAL_POSITION"

func userInfoFriendsQuery() string {
	columns := strings.Split(userInfoFriendsNames, ",")
	for i, name := range columns {
		columns[i] = "`" + name + "` AS `" + name + "`"
	}
	return "SELECT " + strings.Join(columns, ",") + ",COUNT(*) OVER () AS `__user_info_count` FROM `user_Info` WHERE `userid`=? AND `siteid`=? LIMIT 1"
}

func userInfoFriendsMetadataRows(change func(string, *string, *string) bool) *sqlmock.Rows {
	rows := sqlmock.NewRows([]string{"COLUMN_NAME", "DATA_TYPE", "COLUMN_TYPE"})
	for i, name := range strings.Split(userInfoFriendsNames, ",") {
		dataType, columnType := "longtext", "longtext"
		if i < 2 {
			dataType, columnType = "bigint", "bigint"
		}
		if change != nil && !change(name, &dataType, &columnType) {
			continue
		}
		rows.AddRow(name, dataType, columnType)
	}
	return rows
}

func userInfoFriendsRows(values []driver.Value) *sqlmock.Rows {
	rows := sqlmock.NewRows(append(strings.Split(userInfoFriendsNames, ","), "__user_info_count"))
	if values != nil {
		rows.AddRow(values...)
	}
	return rows
}

func userInfoFriendsValues() []driver.Value {
	values := make([]driver.Value, 34)
	values[0], values[1] = int64(23), int64(1000)
	for i, name := range strings.Split(userInfoFriendsNames, ",")[2:] {
		values[i+2] = fmt.Sprintf("slot-%02d-%s", i+2, name)
	}
	values[33] = int64(1)
	return values
}

func userInfoFriendsBLL(t *testing.T, users Users) *WAPUserInfoBLL {
	t.Helper()
	runtime := NewWAPBLLRuntime(users, nil)
	bll, err := runtime.NewUserInfoBLL(context.Background(), legacy.TextFromString("kelinkWAP_Check"))
	if err != nil {
		t.Fatal(err)
	}
	return bll
}

func TestWAPUserInfoFriendsSavedUsersOwnerAndResolve(t *testing.T) {
	first, a := testRepo(t)
	second, b := testRepo(t)
	contextKey := &struct{}{}
	ctx := context.WithValue(context.Background(), contextKey, "saved")
	connection := &WAPBLLConnection{Users: first, CommandDB: second.DB}
	instance := legacy.TextFromString("kelinkWAP_Check")
	resolves := 0
	runtime := &WAPBLLRuntime{Now: func() time.Time { t.Fatal("profile lookup must not read clock"); return time.Time{} }}
	runtime.Resolve = func(got legacy.Text) (*WAPBLLConnection, error) {
		resolves++
		if !slices.Equal(got, instance) {
			t.Fatal("constructor instance changed")
		}
		return connection, nil
	}
	owner, err := runtime.NewUserInfoBLL(ctx, instance)
	if err != nil || resolves != 1 || owner.connection != connection || owner.ctx != ctx || owner.ctx.Value(contextKey) != "saved" || &owner.instance[0] != &instance[0] || !reflect.DeepEqual(*runtime.userInfoLast.Load(), instance) {
		t.Fatal("saved factory connection/context/static instance differs", err, resolves)
	}
	runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) {
		resolves++
		return &WAPBLLConnection{Users: second, CommandDB: first.DB}, nil
	}
	newOwner, err := runtime.NewUserInfoBLL(context.Background(), legacy.TextFromString("later"))
	if err != nil || resolves != 2 || newOwner == owner || newOwner.connection == connection {
		t.Fatal("constructors must retain independent saved owners", err)
	}
	for _, ids := range [][2]int64{{23, 1000}, {math.MinInt64, math.MaxInt64}} {
		a.ExpectQuery(userInfoFriendsMetadata).WillReturnRows(userInfoFriendsMetadataRows(nil)).RowsWillBeClosed()
		a.ExpectQuery(userInfoFriendsQuery()).WithArgs(ids[0], ids[1]).WillReturnRows(userInfoFriendsRows(nil)).RowsWillBeClosed()
		if model, err := owner.GetModel(ids[0], ids[1]); err != nil || model != nil || resolves != 2 {
			t.Fatal("old BLL re-resolved or used CommandDB/later Users.DB", model, err, resolves)
		}
	}
	b.ExpectQuery(userInfoFriendsMetadata).WillReturnRows(userInfoFriendsMetadataRows(nil)).RowsWillBeClosed()
	b.ExpectQuery(userInfoFriendsQuery()).WithArgs(int64(-1), int64(0)).WillReturnRows(userInfoFriendsRows(nil)).RowsWillBeClosed()
	if model, err := newOwner.GetModel(-1, 0); err != nil || model != nil || resolves != 2 {
		t.Fatal("later BLL did not use its own saved Users.DB", model, err)
	}
}

func TestWAPUserInfoFriendsProjectionAndDBNull(t *testing.T) {
	if wapUserInfoColumns != userInfoFriendsNames || wapUserInfoMetadataSQL != userInfoFriendsMetadata || wapUserInfoNativeSQL() != userInfoFriendsQuery() {
		t.Fatal("33-column aliases, TOP1/no-order domain or userid/siteid predicate order changed")
	}
	for _, nulls := range []bool{false, true} {
		t.Run(fmt.Sprintf("nulls-%t", nulls), func(t *testing.T) {
			users, mock := testRepo(t)
			values := userInfoFriendsValues()
			if nulls {
				for i := range values[:33] {
					values[i] = nil
				}
			} else {
				values[8] = "\u4e2d\u6587\U0001f600"
				values[21] = " +00123 "
				values[22] = " raw@example.test "
				values[32] = ""
			}
			mock.ExpectQuery(userInfoFriendsMetadata).WillReturnRows(userInfoFriendsMetadataRows(nil)).RowsWillBeClosed()
			mock.ExpectQuery(userInfoFriendsQuery()).WithArgs(int64(987), int64(654)).WillReturnRows(userInfoFriendsRows(values)).RowsWillBeClosed()
			model, err := userInfoFriendsBLL(t, users).GetModel(987, 654)
			if err != nil || model == nil {
				t.Fatal("one normal row must hydrate complete original model", err)
			}
			wantUser, wantSite := int64(23), int64(1000)
			if nulls {
				wantUser, wantSite = 0, 0
			}
			if model.UserID != wantUser || model.SiteID != wantSite {
				t.Fatal("model IDs must come from projected row, not lookup parameters/defaults")
			}
			for i, name := range strings.Split(userInfoFriendsNames, ",")[2:] {
				text, err := auth.WAPUserInfoModelText(model, name)
				want := ""
				if values[i+2] != nil {
					want = values[i+2].(string)
				}
				if err != nil || text == nil || !slices.Equal(text, legacy.TextFromString(want)) {
					t.Fatal("text property order or DBNull.ToString/whitespace/UTF16 preservation differs", name, text, err)
				}
			}
		})
	}
}

func TestWAPUserInfoFriendsMetadataPendingBeforeData(t *testing.T) {
	for _, item := range []struct {
		name string
		rows func() *sqlmock.Rows
	}{
		{"missing-table", func() *sqlmock.Rows { return sqlmock.NewRows([]string{"COLUMN_NAME", "DATA_TYPE", "COLUMN_TYPE"}) }},
		{"missing-projection", func() *sqlmock.Rows {
			return userInfoFriendsMetadataRows(func(name string, _, _ *string) bool { return name != "other" })
		}},
		{"unsigned-userid", func() *sqlmock.Rows {
			return userInfoFriendsMetadataRows(func(name string, _, column *string) bool {
				if name == "userid" {
					*column = "bigint unsigned"
				}
				return true
			})
		}},
		{"siteid-int", func() *sqlmock.Rows {
			return userInfoFriendsMetadataRows(func(name string, data, column *string) bool {
				if name == "siteid" {
					*data, *column = "int", "int"
				}
				return true
			})
		}},
		{"name-varchar", func() *sqlmock.Rows {
			return userInfoFriendsMetadataRows(func(name string, data, column *string) bool {
				if name == "name" {
					*data, *column = "varchar", "varchar(200)"
				}
				return true
			})
		}},
		{"condition-text", func() *sqlmock.Rows {
			return userInfoFriendsMetadataRows(func(name string, data, column *string) bool {
				if name == "condition" {
					*data, *column = "text", "text"
				}
				return true
			})
		}},
	} {
		t.Run(item.name, func(t *testing.T) {
			users, mock := testRepo(t)
			mock.ExpectQuery(userInfoFriendsMetadata).WillReturnRows(item.rows()).RowsWillBeClosed()
			model, err := userInfoFriendsBLL(t, users).GetModel(23, 1000)
			if model != nil || !errors.Is(err, auth.ErrWAPUserInfoPending) {
				t.Fatal("unproved mapping must stop before projected data query", model, err)
			}
		})
	}
}

func TestWAPUserInfoFriendsDuplicateAndInvalidDataPending(t *testing.T) {
	for _, item := range []struct {
		name string
		edit func([]driver.Value)
	}{
		{"duplicate-key", func(v []driver.Value) { v[33] = int64(2) }},
		{"null-count", func(v []driver.Value) { v[33] = nil }},
		{"noncanonical-count", func(v []driver.Value) { v[33] = "01" }},
		{"invalid-utf8", func(v []driver.Value) { v[32] = []byte{0xff} }},
	} {
		t.Run(item.name, func(t *testing.T) {
			users, mock := testRepo(t)
			values := userInfoFriendsValues()
			item.edit(values)
			mock.ExpectQuery(userInfoFriendsMetadata).WillReturnRows(userInfoFriendsMetadataRows(nil)).RowsWillBeClosed()
			mock.ExpectQuery(userInfoFriendsQuery()).WithArgs(int64(23), int64(1000)).WillReturnRows(userInfoFriendsRows(values)).RowsWillBeClosed()
			model, err := userInfoFriendsBLL(t, users).GetModel(23, 1000)
			if model != nil || !errors.Is(err, auth.ErrWAPUserInfoPending) {
				t.Fatal("duplicate TOP1 choice/invalid stored data must not fabricate a model", model, err)
			}
		})
	}
	for _, mutate := range []func([]string){
		func(names []string) { names[0], names[1] = names[1], names[0] },
		func(names []string) { names[6] = "cm" },
	} {
		users, mock := testRepo(t)
		names := append(strings.Split(userInfoFriendsNames, ","), "__user_info_count")
		mutate(names)
		mock.ExpectQuery(userInfoFriendsMetadata).WillReturnRows(userInfoFriendsMetadataRows(nil)).RowsWillBeClosed()
		mock.ExpectQuery(userInfoFriendsQuery()).WithArgs(int64(23), int64(1000)).WillReturnRows(sqlmock.NewRows(names).AddRow(userInfoFriendsValues()...)).RowsWillBeClosed()
		if model, err := userInfoFriendsBLL(t, users).GetModel(23, 1000); model != nil || !errors.Is(err, auth.ErrWAPUserInfoPending) {
			t.Fatal("projection order/alias casing not proved", model, err)
		}
	}
}

func TestWAPUserInfoFriendsErrorsPropagate(t *testing.T) {
	for _, stage := range []string{"metadata-query", "metadata-row", "metadata-close", "data-query", "data-row", "data-close"} {
		t.Run(stage, func(t *testing.T) {
			users, mock := testRepo(t)
			boom := errors.New("controlled " + stage)
			metadata := mock.ExpectQuery(userInfoFriendsMetadata)
			rows := userInfoFriendsMetadataRows(nil)
			switch stage {
			case "metadata-query":
				metadata.WillReturnError(boom)
			case "metadata-row":
				metadata.WillReturnRows(rows.RowError(1, boom)).RowsWillBeClosed()
			case "metadata-close":
				metadata.WillReturnRows(rows.CloseError(boom)).RowsWillBeClosed()
			default:
				metadata.WillReturnRows(rows).RowsWillBeClosed()
				query := mock.ExpectQuery(userInfoFriendsQuery()).WithArgs(int64(23), int64(1000))
				switch stage {
				case "data-query":
					query.WillReturnError(boom)
				case "data-row":
					query.WillReturnRows(userInfoFriendsRows(userInfoFriendsValues()).RowError(0, boom)).RowsWillBeClosed()
				case "data-close":
					query.WillReturnRows(userInfoFriendsRows(userInfoFriendsValues()).CloseError(boom)).RowsWillBeClosed()
				}
			}
			model, err := userInfoFriendsBLL(t, users).GetModel(23, 1000)
			if model != nil || !errors.Is(err, boom) || errors.Is(err, auth.ErrWAPUserInfoPending) {
				t.Fatal("actual provider error was swallowed or changed into mapping pending", model, err)
			}
		})
	}
	users, mock := testRepo(t)
	mock.ExpectQuery(userInfoFriendsMetadata).WillReturnRows(userInfoFriendsMetadataRows(nil)).RowsWillBeClosed()
	values := userInfoFriendsValues()
	values[0] = "not-an-int64"
	mock.ExpectQuery(userInfoFriendsQuery()).WithArgs(int64(23), int64(1000)).WillReturnRows(userInfoFriendsRows(values)).RowsWillBeClosed()
	if model, err := userInfoFriendsBLL(t, users).GetModel(23, 1000); model != nil || !errors.Is(err, legacy.ErrCLRFormat) {
		t.Fatal("original projected Int64 parsing error did not propagate", model, err)
	}
	badUsers, badMock := testRepo(t)
	badMock.ExpectQuery(userInfoFriendsMetadata).WillReturnRows(sqlmock.NewRows([]string{"COLUMN_NAME", "DATA_TYPE", "COLUMN_TYPE"}).AddRow("userid", nil, "bigint")).RowsWillBeClosed()
	if model, err := userInfoFriendsBLL(t, badUsers).GetModel(23, 1000); model != nil || err == nil || errors.Is(err, auth.ErrWAPUserInfoPending) || !strings.Contains(err.Error(), "converting NULL to string") {
		t.Fatal("metadata Scan failure was swallowed or mistaken for a mapped type", model, err)
	}
}

func TestWAPUserInfoFriendsMissingOwnersAndOpenFailure(t *testing.T) {
	var nilRuntime *WAPBLLRuntime
	if bll, err := nilRuntime.NewUserInfoBLL(context.Background(), nil); bll != nil || !errors.Is(err, auth.ErrWAPUserInfoPending) {
		t.Fatal("nil factory not pending", bll, err)
	}
	runtime := &WAPBLLRuntime{}
	instance := legacy.TextFromString("instance")
	if bll, err := runtime.NewUserInfoBLL(context.Background(), instance); bll != nil || !errors.Is(err, auth.ErrWAPUserInfoPending) || !slices.Equal(*runtime.userInfoLast.Load(), instance) {
		t.Fatal("factory static assignment must precede missing resolver", bll, err)
	}
	boom := errors.New("controlled resolve")
	runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) { return nil, boom }
	if bll, err := runtime.NewUserInfoBLL(context.Background(), nil); bll != nil || !errors.Is(err, boom) || *runtime.userInfoLast.Load() != nil {
		t.Fatal("resolve error/static null instance differs", bll, err)
	}
	runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) { return nil, nil }
	bll, err := runtime.NewUserInfoBLL(context.Background(), instance)
	if err != nil || bll == nil {
		t.Fatal("constructor must defer missing connection rejection to lookup", err)
	}
	if model, err := bll.GetModel(23, 1000); model != nil || !errors.Is(err, auth.ErrWAPUserInfoPending) {
		t.Fatal("missing saved connection not pending", model, err)
	}
	var nilBLL *WAPUserInfoBLL
	if model, err := nilBLL.GetModel(23, 1000); model != nil || !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("nil BLL receiver must preserve null error", model, err)
	}
	users, mock := testRepo(t)
	bll = userInfoFriendsBLL(t, users)
	mock.ExpectClose()
	if err := users.DB.Close(); err != nil {
		t.Fatal(err)
	}
	if model, err := bll.GetModel(23, 1000); model != nil || err == nil || errors.Is(err, auth.ErrWAPUserInfoPending) {
		t.Fatal("closed saved pool must fail before metadata/query", model, err)
	}
}
