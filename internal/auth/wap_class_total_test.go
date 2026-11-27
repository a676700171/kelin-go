package auth

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPClassTotalConstructorParseAndReceiverOrder(t *testing.T) {
	x := legacy.TextFromString
	for _, fail := range []string{"", "instance", "new", "parse-site", "parse-class", "set", "nil-receiver", "typed-nil-receiver"} {
		t.Run(fail, func(t *testing.T) {
			var stages []string
			stop := errors.New("controlled setTotal boundary")
			record := func(stage string) error {
				stages = append(stages, stage)
				if stage == fail {
					return stop
				}
				return nil
			}
			owner := &struct{ name string }{"saved"}
			var receiver any = owner
			if fail == "nil-receiver" {
				receiver = nil
			}
			if fail == "typed-nil-receiver" {
				receiver = (*struct{ name string })(nil)
			}
			parses := 0
			p := WAPClassTotalSteps{
				InstanceName: func() (legacy.Text, error) { return x("fixed-tool-instance"), record("instance") },
				NewDAL: func(name legacy.Text) (any, error) {
					if !slices.Equal(name, x("fixed-tool-instance")) {
						t.Fatal("wrong instance")
					}
					return receiver, record("new")
				},
				ParseInt64: func(value legacy.Text) (int64, error) {
					stage := "parse-site"
					if parses == 1 {
						stage = "parse-class"
					}
					parses++
					if err := record(stage); err != nil {
						return 0, err
					}
					return legacy.ParseCLRInt64ZhCN(value)
				},
				SetTotal: func(got any, site, column, total int64) error {
					if got != owner || site != 42 || column != -7 || total != -1<<63 {
						t.Fatal("saved receiver/arguments changed", got, site, column, total)
					}
					return record("set")
				},
			}
			err := SetWAPClassTotal(x("42"), x("-7"), -1<<63, p)
			want := []string{"instance", "new", "parse-site", "parse-class", "set"}
			if fail == "nil-receiver" || fail == "typed-nil-receiver" {
				want = want[:4]
				if !errors.Is(err, legacy.ErrCLRNullString) {
					t.Fatal("null receiver was not checked after both parses", err)
				}
			} else if fail != "" {
				want = want[:slices.Index(want, fail)+1]
				if !errors.Is(err, stop) {
					t.Fatal("boundary error was replaced", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(stages, want) {
				t.Fatal("setTotal order", stages, want)
			}
		})
	}
}

func TestWAPClassTotalRawInt64Boundaries(t *testing.T) {
	x := legacy.TextFromString
	for _, c := range []struct {
		name  string
		value legacy.Text
		want  int64
		err   error
	}{
		{"null", nil, 0, legacy.ErrCLRInt64ArgumentNull},
		{"empty", x(""), 0, legacy.ErrCLRFormat},
		{"space", x(" \t\r\n"), 0, legacy.ErrCLRFormat},
		{"zero", x("-0"), 0, nil},
		{"signed-whitespace", x(" \t+0042\r\n"), 42, nil},
		{"nul-tail", x("42 \x00\x00"), 42, nil},
		{"nul-space", x("42\x00 "), 0, legacy.ErrCLRFormat},
		{"max", x("9223372036854775807"), 1<<63 - 1, nil},
		{"min", x("-9223372036854775808"), -1 << 63, nil},
		{"overflow", x("9223372036854775808"), 0, legacy.ErrCLROverflow},
		{"underflow", x("-9223372036854775809"), 0, legacy.ErrCLROverflow},
		{"nbsp", x("\u00a042"), 0, legacy.ErrCLRFormat},
		{"fullwidth", x("\uff14\uff12"), 0, legacy.ErrCLRFormat},
		{"surrogate", legacy.Text{0xd800}, 0, legacy.ErrCLRFormat},
	} {
		for _, which := range []string{"site", "class"} {
			t.Run(which+":"+c.name, func(t *testing.T) {
				site, column := x("7"), x("7")
				if which == "site" {
					site = c.value
				} else {
					column = c.value
				}
				constructed, invoked := 0, 0
				owner := &struct{}{}
				err := SetWAPClassTotal(site, column, 1<<63-1, WAPClassTotalSteps{
					InstanceName: func() (legacy.Text, error) { return x("fixed"), nil },
					NewDAL:       func(legacy.Text) (any, error) { constructed++; return owner, nil },
					SetTotal: func(got any, s, k, total int64) error {
						invoked++
						expectedSite, expectedClass := int64(7), int64(7)
						if which == "site" {
							expectedSite = c.want
						} else {
							expectedClass = c.want
						}
						if got != owner || s != expectedSite || k != expectedClass || total != 1<<63-1 {
							t.Fatal("raw Int64 arguments changed", s, k, total)
						}
						return nil
					},
				})
				expectedCalls := 1
				if c.err != nil {
					expectedCalls = 0
				}
				if !errors.Is(err, c.err) || constructed != 1 || invoked != expectedCalls {
					t.Fatal("parse result/order", err, constructed, invoked)
				}
			})
		}
	}
}

func TestWAPClassTotalMissingDependenciesStayPending(t *testing.T) {
	x := legacy.TextFromString
	for _, missing := range []string{"instance", "new", "set", "execute"} {
		t.Run(missing, func(t *testing.T) {
			p := WAPClassTotalSteps{InstanceName: func() (legacy.Text, error) { return x("fixed"), nil }, NewDAL: func(legacy.Text) (any, error) { return &struct{}{}, nil }, SetTotal: func(any, int64, int64, int64) error { return nil }}
			switch missing {
			case "instance":
				p.InstanceName = nil
			case "new":
				p.NewDAL = nil
			case "set":
				p.SetTotal = nil
			case "execute":
				p.SetTotal = func(any, int64, int64, int64) error {
					return ExecuteWAPClassTotalDAL(nil, 1, 2, 3, WAPClassTotalDALSteps{})
				}
			}
			if err := SetWAPClassTotal(x("1"), x("2"), 3, p); !errors.Is(err, ErrWAPClassTotalPending) {
				t.Fatal("missing dependency became success", err)
			}
		})
	}
	var pointer *struct{}
	err := SetWAPClassTotal(nil, nil, 0, WAPClassTotalSteps{InstanceName: func() (legacy.Text, error) { return nil, nil }, NewDAL: func(legacy.Text) (any, error) { return pointer, nil }})
	if !errors.Is(err, legacy.ErrCLRInt64ArgumentNull) {
		t.Fatal("receiver null was checked before parse", err)
	}
}

func TestWAPClassTotalDALCommandAndIgnoredAffectedRows(t *testing.T) {
	owner := &struct{}{}
	stop := errors.New("controlled ExecuteNonQuery error")
	var previous []*WAPClassTotalParameter
	for _, result := range []int64{-1 << 63, -1, 0, 1, 1<<63 - 1} {
		for _, failure := range []bool{false, true} {
			calls := 0
			err := ExecuteWAPClassTotalDAL(owner, -1<<63, 1<<63-1, result, WAPClassTotalDALSteps{ExecuteNonQuery: func(got any, command int32, source legacy.Text, p []*WAPClassTotalParameter) (int64, error) {
				calls++
				if got != owner || command != 1 || source.String() != "update class set total=@total where userid=@siteid and classid=@classid" || len(p) != 3 {
					t.Fatal("original DAL command changed")
				}
				for i, name := range []string{"@total", "@siteid", "@classid"} {
					if p[i] == nil || p[i].Name.String() != name || p[i].SQLDbType != 0 || p[i].Value != []int64{result, -1 << 63, 1<<63 - 1}[i] {
						t.Fatal("BIGINT order/type/value changed", p)
					}
					if previous != nil && previous[i] == p[i] {
						t.Fatal("parameter object reused across calls")
					}
				}
				previous = p
				if failure {
					return result, stop
				}
				return result, nil
			}})
			if calls != 1 || failure && !errors.Is(err, stop) || !failure && err != nil {
				t.Fatal("void DAL result/error changed", calls, err)
			}
		}
	}
}
