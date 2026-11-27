package auth

import (
	"errors"
	"fmt"
	"strconv"

	"kelin-go/internal/legacy"
)

var ErrWAPBBSReplyAddPending = errors.New("original reply Add dependency is pending")
var ErrWAPBBSReplyAddInvalidCast = errors.New("legacy System.InvalidCastException in reply Add Convert.ToInt64")

const WAPBBSReplyAddCommand = "insert into wap_bbsre(devid,userid,nickname,classid,bookid,content,redate,myGetMoney,book_top,HangBiaoShi,ischeck,isdown,reply) values (@devid,@userid,@nickname,@classid,@bookid,@content,@redate,@myGetMoney,@book_top,@HangBiaoShi,@ischeck,@isdown,@reply);select @@IDENTITY"

type WAPBBSReplyAddEvent struct {
	Stage, Name, Number string
	Text                legacy.Text
	Value               any
	Completed           bool
	Parameter           *WAPBBSReplyParameter
}

type WAPBBSReplyAddSteps struct {
	Connection    func() (any, error)
	ExecuteScalar func(any, int32, legacy.Text, []*WAPBBSReplyParameter) (any, error)
	ConvertInt64  func(any) (int64, error)
	Observe       func(*WAPBBSReplyAddEvent) error
}

func wapBBSReplyAddPending(stage string) error {
	return fmt.Errorf("%w: %s", ErrWAPBBSReplyAddPending, stage)
}

// The parameter SQL types do not narrow the boxed Int64 model values here.
// Storage coercion, SMALLDATETIME and @@IDENTITY belong to ExecuteScalar.
func WAPBBSReplyAdd(model *WAPBBSReplyModel, p WAPBBSReplyAddSteps) (int64, error) {
	op := func(stage, name string, f func(*WAPBBSReplyAddEvent) error) error {
		e := &WAPBBSReplyAddEvent{Stage: stage, Name: name}
		if p.Observe != nil {
			if err := p.Observe(e); err != nil {
				return err
			}
		}
		if err := f(e); err != nil {
			return err
		}
		e.Completed = true
		return nil
	}
	var builder legacy.Text
	if err := op("builder-new", "", func(e *WAPBBSReplyAddEvent) error { builder = legacy.Text{}; return nil }); err != nil {
		return 0, err
	}
	for _, part := range []string{"insert into wap_bbsre(", "devid,userid,nickname,classid,bookid,content,redate,myGetMoney,book_top,HangBiaoShi,ischeck,isdown,reply)", " values (", "@devid,@userid,@nickname,@classid,@bookid,@content,@redate,@myGetMoney,@book_top,@HangBiaoShi,@ischeck,@isdown,@reply)", ";select @@IDENTITY"} {
		if err := op("append", "", func(e *WAPBBSReplyAddEvent) error {
			e.Text = legacy.TextFromString(part)
			builder = append(builder, e.Text...)
			return nil
		}); err != nil {
			return 0, err
		}
	}
	var parameters []*WAPBBSReplyParameter
	if err := op("parameter-array-new", "", func(e *WAPBBSReplyAddEvent) error {
		parameters = make([]*WAPBBSReplyParameter, 13)
		e.Number = "13"
		return nil
	}); err != nil {
		return 0, err
	}
	names := []string{"devid", "userid", "nickname", "classid", "bookid", "content", "redate", "myGetMoney", "book_top", "HangBiaoShi", "ischeck", "isdown", "reply"}
	types := []int32{12, 0, 12, 0, 0, 11, 4, 8, 16, 8, 8, 8, 0}
	for i, name := range names {
		if err := op("parameter-new", "@"+name, func(e *WAPBBSReplyAddEvent) error {
			parameters[i] = &WAPBBSReplyParameter{Name: legacy.TextFromString("@" + name), Type: types[i]}
			e.Parameter, e.Number = parameters[i], strconv.FormatInt(int64(types[i]), 10)
			return nil
		}); err != nil {
			return 0, err
		}
	}
	for i, name := range names {
		if model == nil {
			return 0, legacy.ErrCLRNullString
		}
		var value any
		if err := op("getter", name, func(e *WAPBBSReplyAddEvent) error {
			switch name {
			case "devid":
				value = model.DevID
			case "userid":
				value = model.UserID
			case "nickname":
				value = model.Nickname
			case "classid":
				value = model.ClassID
			case "bookid":
				value = model.BookID
			case "content":
				value = model.Content
			case "redate":
				value = model.ReDate
			case "myGetMoney":
				value = model.MyGetMoney
			case "book_top":
				value = model.BookTop
			case "HangBiaoShi":
				value = model.HangBiaoShi
			case "ischeck":
				value = model.IsCheck
			case "isdown":
				value = model.IsDown
			case "reply":
				value = model.Reply
			}
			e.Value = value
			return nil
		}); err != nil {
			return 0, err
		}
		if err := op("parameter-value", "@"+name, func(e *WAPBBSReplyAddEvent) error {
			parameters[i].Value = value
			e.Parameter, e.Value = parameters[i], value
			return nil
		}); err != nil {
			return 0, err
		}
	}
	var owner any
	if err := op("connection", "", func(e *WAPBBSReplyAddEvent) (err error) {
		if p.Connection == nil {
			return wapBBSReplyAddPending("saved DAL b")
		}
		owner, err = p.Connection()
		return err
	}); err != nil {
		return 0, err
	}
	var sql legacy.Text
	if err := op("builder-to-string", "", func(e *WAPBBSReplyAddEvent) error { sql = append(legacy.Text{}, builder...); e.Text = sql; return nil }); err != nil {
		return 0, err
	}
	var result any
	if err := op("query", "", func(e *WAPBBSReplyAddEvent) (err error) {
		e.Text, e.Number = sql, "1"
		if p.ExecuteScalar == nil {
			return wapBBSReplyAddPending("ExecuteScalar")
		}
		result, err = p.ExecuteScalar(owner, 1, sql, parameters)
		return err
	}); err != nil {
		return 0, err
	}
	textResult, isTextResult := result.(legacy.Text)
	if result == nil || isTextResult && textResult == nil {
		return 1, nil
	}
	var id int64
	if err := op("convert-int64", "", func(e *WAPBBSReplyAddEvent) (err error) {
		e.Value = result
		convert := p.ConvertInt64
		if convert == nil {
			convert = WAPBBSReplyAddConvertInt64
		}
		id, err = convert(result)
		if err == nil {
			e.Number = strconv.FormatInt(id, 10)
		}
		return err
	}); err != nil {
		return 0, err
	}
	return id, nil
}

// Only original-oracle-proven boxed values are a default dependency.
// Decimal/double/custom IConvertible must not silently become an ID.
func WAPBBSReplyAddConvertInt64(value any) (int64, error) {
	switch v := value.(type) {
	case nil:
		return 0, nil
	case int64:
		return v, nil
	case int32:
		return int64(v), nil
	case int16:
		return int64(v), nil
	case uint8:
		return int64(v), nil
	case bool:
		if v {
			return 1, nil
		}
		return 0, nil
	case legacy.Text:
		if v == nil {
			return 0, nil
		}
		return legacy.ParseCLRInt64ZhCN(v)
	case *WAPCountDBNull, legacy.CLRDateTimeValue:
		return 0, ErrWAPBBSReplyAddInvalidCast
	default:
		return 0, wapBBSReplyAddPending("Convert.ToInt64(object) boxed type")
	}
}

// The original DbHelperSQL parameter helper mutates the caller's same array.
// A nil UTF-16 string is CLR null, unlike an empty string; no column coercion
// or default substitution is performed by this pure helper.
func WAPBBSReplyAddPrepareParameters(parameters []*WAPBBSReplyParameter) error {
	if parameters == nil {
		return legacy.ErrCLRNullString
	}
	for _, parameter := range parameters {
		if parameter == nil {
			return legacy.ErrCLRNullString
		}
		text, isText := parameter.Value.(legacy.Text)
		if parameter.Value == nil || isText && text == nil {
			parameter.Value = &WAPCountDBNull{}
		}
	}
	return nil
}
