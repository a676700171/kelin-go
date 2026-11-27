package auth

import (
	"errors"
	"fmt"
	"strconv"

	"kelin-go/internal/legacy"
)

var ErrWAPBBSAccessPending = errors.New("original BBS access leaf dependency is pending")

type WAPBBSReplyDataset = WAPCounterDataset

type WAPBBSAccessEvent struct {
	Method, Stage string
	Offset        int
	Args          []any
	Value         any
	Completed     bool
}

type WAPBBSAccessSteps struct {
	Config         func(legacy.Text) (legacy.Text, error)
	IndexOf        WAPCultureIndexOf
	Lower          func(legacy.Text) (legacy.Text, error)
	ParseInt64     func(legacy.Text) (int64, error)
	Split          func(legacy.Text, uint16) ([]legacy.Text, error)
	Connection     func() (any, error)
	ExecuteDataset func(any, int32, legacy.Text) (*WAPBBSReplyDataset, error)
	Observe        func(*WAPBBSAccessEvent) error
	AfterOperation func(*WAPBBSAccessEvent) error
	Catch          func(method string, offset int, cause error) error
	IsPending      func(error) bool
}

func wapBBSAccessPending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPBBSAccessPending, name)
}

func wapBBSAccessOp[T any](p WAPBBSAccessSteps, method, stage string, args []any, action func() (T, error)) (T, error) {
	e := &WAPBBSAccessEvent{Method: method, Stage: stage, Args: args}
	var zero T
	if p.Observe != nil {
		if err := p.Observe(e); err != nil {
			return zero, err
		}
	}
	value, err := action()
	if err != nil {
		return zero, err
	}
	e.Value, e.Completed = value, true
	if p.AfterOperation != nil {
		if err := p.AfterOperation(e); err != nil {
			return zero, err
		}
	}
	return value, nil
}

func wapBBSAccessEdge(p WAPBBSAccessSteps, method, stage string, offset int, args []any, value any) error {
	if p.Observe == nil {
		return nil
	}
	return p.Observe(&WAPBBSAccessEvent{Method: method, Stage: stage, Offset: offset, Args: args, Value: value, Completed: true})
}

func wapBBSAccessCatch(p WAPBBSAccessSteps, method string, offset int, cause error) error {
	// A missing Go adapter is not an original CLR exception and cannot grant
	// access merely because the original conversion catch returns true.
	if errors.Is(cause, ErrWAPBBSAccessPending) || (p.IsPending != nil && p.IsPending(cause)) {
		return cause
	}
	if err := wapBBSAccessEdge(p, method, "native-catch", offset, []any{cause}, nil); err != nil {
		return err
	}
	if p.Catch != nil {
		return p.Catch(method, offset, cause)
	}
	return nil
}

func wapBBSAccessReturn[T any](p WAPBBSAccessSteps, method string, value T) (T, error) {
	return value, wapBBSAccessEdge(p, method, "native-return", 0, nil, value)
}

func wapBBSAccessConfig(p WAPBBSAccessSteps, method, name string) (legacy.Text, error) {
	key := legacy.TextFromString(name)
	return wapBBSAccessOp(p, method, "config", []any{key}, func() (legacy.Text, error) {
		if p.Config == nil {
			return nil, wapBBSAccessPending(name)
		}
		return p.Config(key)
	})
}

func wapBBSAccessSplit(p WAPBBSAccessSteps, method string, source legacy.Text, separator uint16) ([]legacy.Text, error) {
	return wapBBSAccessOp(p, method, "split", []any{source, separator}, func() ([]legacy.Text, error) {
		if p.Split != nil {
			return p.Split(source, separator)
		}
		if source == nil {
			return nil, legacy.ErrCLRNullString
		}
		return splitUnits(source, separator), nil
	})
}

func wapBBSAccessParse(p WAPBBSAccessSteps, method string, source legacy.Text) (int64, error) {
	return wapBBSAccessOp(p, method, "parse", []any{source}, func() (int64, error) {
		if p.ParseInt64 != nil {
			return p.ParseInt64(source)
		}
		return legacy.ParseCLRInt64ZhCN(source)
	})
}

// The original null and empty UA branches precede all lowercase/search work.
// Configuration failures escape; lowercase failures grant access, while
// failures in the later token-search region deny it.
func IsWAPBBSAllowUA(value legacy.Text, p WAPBBSAccessSteps) (bool, error) {
	const method = "isAllowUA"
	if value == nil {
		return wapBBSAccessReturn(p, method, true)
	}
	config, err := wapBBSAccessConfig(p, method, "KL_Allow_UA")
	if err != nil {
		return false, err
	}
	config = concatWAPGateText(config, legacy.TextFromString("|UC|CE|Symbian|NetFront|SmartPhone|SP|kia|WAP|MIDP"))
	if len(value) == 0 {
		return wapBBSAccessReturn(p, method, true)
	}
	lower := func(source legacy.Text) (legacy.Text, error) {
		return wapBBSAccessOp(p, method, "lower", []any{source}, func() (legacy.Text, error) {
			if p.Lower != nil {
				return p.Lower(source)
			}
			return legacy.CLRLowerZhCN(source)
		})
	}
	value, err = lower(value)
	if err == nil {
		config, err = lower(config)
	}
	if err != nil {
		if caught := wapBBSAccessCatch(p, method, 0x0285, err); caught != nil {
			return false, caught
		}
		return wapBBSAccessReturn(p, method, true)
	}
	tokens, err := wapBBSAccessSplit(p, method, config, '|')
	if err == nil {
		for _, token := range tokens {
			if textEqual(token, "") {
				continue
			}
			var index int
			index, err = wapBBSAccessOp(p, method, "index", []any{value, token}, func() (int, error) {
				if p.IndexOf == nil {
					return 0, wapBBSAccessPending("current-culture IndexOf")
				}
				return p.IndexOf(value, token)
			})
			if err != nil {
				break
			}
			if index >= 0 {
				return wapBBSAccessReturn(p, method, true)
			}
		}
	}
	if err != nil {
		if caught := wapBBSAccessCatch(p, method, 0x0196, err); caught != nil {
			return false, caught
		}
	}
	return wapBBSAccessReturn(p, method, false)
}

// IPToNum concatenates right-padded/truncated three-character components. It
// intentionally neither validates IPv4 arity nor shifts octets. Its final
// Int64.Parse is outside the original split/padding catch.
func WAPBBSIPToNum(value legacy.Text, p WAPBBSAccessSteps) (int64, error) {
	const method = "IPToNum"
	if err := wapBBSAccessEdge(p, method, "native-entry", 0, []any{value}, nil); err != nil {
		return 0, err
	}
	if value == nil || textEqual(value, "") {
		return wapBBSAccessReturn(p, method, int64(0))
	}
	parts, err := wapBBSAccessSplit(p, method, value, '.')
	joined := legacy.Text{}
	if err == nil {
		for _, part := range parts {
			if part == nil {
				err = legacy.ErrCLRNullString
				break
			}
			if len(part) == 3 {
				joined = append(joined, part...)
			} else {
				padded := concatWAPGateText(part, legacy.TextFromString("000"))
				joined = append(joined, padded[:3]...)
			}
		}
	}
	if err != nil {
		if caught := wapBBSAccessCatch(p, method, 0x0172, err); caught != nil {
			return 0, caught
		}
		return wapBBSAccessReturn(p, method, int64(0))
	}
	number, err := wapBBSAccessParse(p, method, joined)
	if err != nil {
		return 0, err
	}
	return wapBBSAccessReturn(p, method, number)
}

func IsWAPBBSAllowIP(value legacy.Text, p WAPBBSAccessSteps) (bool, error) {
	const method = "isAllowIP"
	if value == nil {
		return wapBBSAccessReturn(p, method, true)
	}
	config, err := wapBBSAccessConfig(p, method, "KL_Allow_IP")
	if err != nil {
		return false, err
	}
	number, err := WAPBBSIPToNum(value, p)
	if err != nil {
		return false, err
	}
	ranges, err := wapBBSAccessSplit(p, method, config, '|')
	if err == nil {
		for _, span := range ranges {
			var endpoints []legacy.Text
			endpoints, err = wapBBSAccessSplit(p, method, span, '-')
			if err != nil {
				break
			}
			if len(endpoints) == 0 {
				err = &WAPCounterDataIndexError{Collection: "String[]", Index: 0}
				break
			}
			var lower int64
			lower, err = WAPBBSIPToNum(endpoints[0], p)
			if err != nil {
				break
			}
			if number < lower {
				continue
			}
			if len(endpoints) < 2 {
				err = &WAPCounterDataIndexError{Collection: "String[]", Index: 1}
				break
			}
			var upper int64
			upper, err = WAPBBSIPToNum(endpoints[1], p)
			if err != nil {
				break
			}
			if number <= upper {
				return wapBBSAccessReturn(p, method, true)
			}
		}
	}
	if err != nil {
		if caught := wapBBSAccessCatch(p, method, 0x01b0, err); caught != nil {
			return false, caught
		}
	}
	return wapBBSAccessReturn(p, method, false)
}

// The query callback returns a DataSet shape, not a permission boolean. Only
// the first table's row count is used; cell contents (including DBNull) do
// not affect the result. The original SQL is passed untranslated to the DAL.
func IsWAPBBSHasReply(siteID, userID, bbsID legacy.Text, p WAPBBSAccessSteps) (bool, error) {
	const method = "isHasReply"
	if textEqual(userID, "0") {
		return wapBBSAccessReturn(p, method, false)
	}
	owner, err := wapBBSAccessOp(p, method, "connection", nil, func() (any, error) {
		if p.Connection == nil {
			return nil, wapBBSAccessPending("_ConnStr")
		}
		return p.Connection()
	})
	if err != nil {
		return false, err
	}
	user, err := wapBBSAccessParse(p, method, userID)
	if err != nil {
		return false, err
	}
	book, err := wapBBSAccessParse(p, method, bbsID)
	if err != nil {
		return false, err
	}
	t := legacy.TextFromString
	sql := concatWAPGateText(t("select top 1 id from [wap_bbsre]  where devid='"), siteID, t("' and userid="), t(strconv.FormatInt(user, 10)), t(" and bookid="), t(strconv.FormatInt(book, 10)))
	data, err := wapBBSAccessOp(p, method, "query", []any{owner, int32(1), sql}, func() (*WAPBBSReplyDataset, error) {
		if p.ExecuteDataset == nil {
			return nil, wapBBSAccessPending("ExecuteDataset")
		}
		return p.ExecuteDataset(owner, 1, sql)
	})
	if err != nil {
		return false, err
	}
	if data == nil {
		return wapBBSAccessReturn(p, method, false)
	}
	if data.Tables == nil {
		return false, legacy.ErrCLRNullString
	}
	if len(data.Tables.Values) == 0 {
		return false, &WAPCounterDataIndexError{Collection: "DataTableCollection", Index: 0}
	}
	table := data.Tables.Values[0]
	if table == nil || table.Rows == nil {
		return false, legacy.ErrCLRNullString
	}
	if uint64(len(table.Rows.Values)) > 2147483647 {
		return false, wapBBSAccessPending("DataRowCollection.Count outside Int32 domain")
	}
	return wapBBSAccessReturn(p, method, len(table.Rows.Values) > 0)
}
