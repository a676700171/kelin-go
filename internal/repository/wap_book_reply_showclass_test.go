package repository

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestBookReplyShowClassBindingPreservesEveryOverride(t *testing.T) {
	var input auth.WAPBookReplyShowClassSteps
	v := reflect.ValueOf(&input).Elem()
	calls := make([]int, v.NumField())
	for i := 0; i < v.NumField(); i++ {
		i := i
		kind := v.Field(i).Type()
		if kind.Kind() != reflect.Func {
			continue
		}
		v.Field(i).Set(reflect.MakeFunc(kind, func([]reflect.Value) []reflect.Value {
			calls[i]++
			out := make([]reflect.Value, kind.NumOut())
			for j := range out {
				out[j] = reflect.Zero(kind.Out(j))
			}
			return out
		}))
	}
	var runtime *WAPBLLRuntime
	bound := reflect.ValueOf(runtime.BindBookReplyShowClass(context.Background(), input))
	for i := 0; i < bound.NumField(); i++ {
		field := bound.Field(i)
		if field.Kind() != reflect.Func {
			continue
		}
		args := make([]reflect.Value, field.Type().NumIn())
		for j := range args {
			args[j] = reflect.Zero(field.Type().In(j))
		}
		field.Call(args)
		if calls[i] != 1 {
			t.Fatal("explicit showclass callback replaced", bound.Type().Field(i).Name)
		}
	}
}

func TestBookReplyShowClassUsesSavedBLLForBothDirections(t *testing.T) {
	for _, ot := range []string{"0", "1"} {
		t.Run(ot, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			ctx := context.WithValue(context.Background(), struct{}{}, "reply-context")
			resolves := 0
			runtime := &WAPBLLRuntime{Resolve: func(instance legacy.Text) (*WAPBLLConnection, error) {
				resolves++
				if instance.String() != "reply-instance" {
					t.Fatal("showclass lost original instance")
				}
				return &WAPBLLConnection{CommandDB: db}, nil
			}}
			s, err := auth.NewWAPBookReplyState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("reply-instance"), nil })
			if err != nil {
				t.Fatal(err)
			}
			s.SiteID, s.ClassID, s.ID, s.OT = legacy.TextFromString("1000"), legacy.TextFromString("42"), legacy.TextFromString("101"), legacy.TextFromString(ot)
			s.Ver, s.Lang = legacy.TextFromString("2"), legacy.TextFromString("0")
			s.HTTPStart, s.SID = legacy.TextFromString("/"), legacy.TextFromString("sid")
			s.Class = auth.NewWAPClassModel()
			s.Class.IsModel, s.Class.BBSFace, s.Class.BBSType = 10, legacy.TextFromString("_"), legacy.TextFromString("_")
			s.Book = auth.NewWAPBBSModel()
			s.Book.BookRe = 2
			p := runtime.BindBookReplyShowClass(ctx, auth.WAPBookReplyShowClassSteps{
				RequestValue: func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString(""), nil },
				OpenCache:    func() (legacy.Text, error) { return legacy.TextFromString("0"), nil },
				GetPageLink:  auth.WAPGetPageLink,
				NewRandom:    func() (auth.WAPChromeRandom, error) { return legacy.NewFrameworkRandom(7), nil },
			})
			if resolves != 0 {
				t.Fatal("binder resolved before original constructor")
			}
			mock.ExpectQuery("^SELECT .* FROM `wap_bbsre` WHERE").WithArgs("101", "0", "0").WillReturnRows(sqlmock.NewRows(wapBBSReplyColumns).AddRow(replyListTestRow(8, "1000")...))
			mock.ExpectQuery("^SELECT .* FROM `wap_bbsre` WHERE").WithArgs("101", "0", "1").WillReturnRows(sqlmock.NewRows(wapBBSReplyColumns).AddRow(replyListTestRow(9, "1000")...))
			if err := auth.LoadWAPBookReplyShowClass(s, p); err != nil {
				t.Fatal(err)
			}
			list, ok := s.ReplyList.(*auth.WAPBBSReplyList)
			if !ok || list == nil || len(list.Rows) != 2 || list.Rows[0].ID != 9 || list.Rows[1].ID != 8 || s.Total != 2 || resolves != 1 || s.ERROR.String() != "" {
				t.Fatal("showclass saved BLL/list stores changed", s.ReplyList, s.ERROR.String(), resolves)
			}
			if runtime.LastBBSReplyInstance().String() != "reply-instance" || runtime.bbsLast.Load() != nil || runtime.last.Load() != nil {
				t.Fatal("showclass changed unrelated constructor statics")
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestBookReplyShowClassSavedOwnerValidation(t *testing.T) {
	var runtime *WAPBLLRuntime
	p := runtime.BindBookReplyShowClass(context.Background(), auth.WAPBookReplyShowClassSteps{})
	for _, owner := range []any{nil, (*WAPBBSReplyBLL)(nil), &WAPBBSReplyBLL{}} {
		if _, err := p.GetListVo(owner, 10, 1, nil, nil, nil, 0, 1); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("original null saved reply receiver changed", owner, err)
		}
	}
	if _, err := p.GetListVo(new(WAPBBSListBLL), 10, 1, nil, nil, nil, 0, 1); !errors.Is(err, ErrWAPBBSReplyStoragePending) {
		t.Fatal("wrong saved receiver became an original success", err)
	}
}
