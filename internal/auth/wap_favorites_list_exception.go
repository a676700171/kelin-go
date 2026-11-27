package auth

import (
	"fmt"

	"kelin-go/internal/legacy"
)

// Keep the throw site: the same CLR sentinel has different native stack frames.
type wapFavoritesListException struct {
	stage string
	cause error
}

func (e *wapFavoritesListException) Error() string { return e.cause.Error() }
func (e *wapFavoritesListException) Unwrap() error { return e.cause }

func favoritesListException(stage string, cause error) error {
	if cause == nil {
		return nil
	}
	return &wapFavoritesListException{stage: stage, cause: cause}
}

func favoritesListParse(stage string, value legacy.Text) (int64, error) {
	n, err := legacy.ParseCLRInt64ZhCN(value)
	return n, favoritesListException(stage, err)
}

// WAPFavoritesListExceptionText covers only captured FavList.showclass CLR and
// qualified SQL Fill failures (zh-CN CLR 4), never an unqualified DAL sentinel.
func WAPFavoritesListExceptionText(err error) (legacy.Text, error) {
	const caller = "\r\n   \u5728 KeLin.WebSite.bbs.FavList.showclass()"
	const int32Overflow = "System.OverflowException: \u503c\u5bf9\u4e8e Int32 \u592a\u5927\u6216\u592a\u5c0f\u3002\r\n   \u5728 System.Convert.ToInt32(Int64 value)"
	const parseInt64 = "\r\n   \u5728 System.Number.ParseInt64(String value, NumberStyles options, NumberFormatInfo numfmt)"
	text := ""
	if e, ok := err.(*wapFavoritesListException); ok && e != nil {
		switch e.stage {
		case "site-reference":
			if e.cause == legacy.ErrCLRNullString {
				text = "System.NullReferenceException: \u672a\u5c06\u5bf9\u8c61\u5f15\u7528\u8bbe\u7f6e\u5230\u5bf9\u8c61\u7684\u5b9e\u4f8b\u3002"
			}
		case "site-int32", "total-int32":
			if e.cause == legacy.ErrCLROverflow {
				text = int32Overflow
			}
		case "total-parse", "page-parse":
			switch e.cause {
			case legacy.ErrCLRFormat:
				text = "System.FormatException: \u8f93\u5165\u5b57\u7b26\u4e32\u7684\u683c\u5f0f\u4e0d\u6b63\u786e\u3002\r\n   \u5728 System.Number.StringToNumber(String str, NumberStyles options, NumberBuffer& number, NumberFormatInfo info, Boolean parseDecimal)" + parseInt64
			case legacy.ErrCLROverflow:
				text = "System.OverflowException: \u503c\u5bf9\u4e8e Int64 \u592a\u5927\u6216\u592a\u5c0f\u3002" + parseInt64
			}
		case "check-current-page":
			if arithmetic, ok := e.cause.(*WAPPaginationArithmeticError); ok && arithmetic != nil && arithmetic.Kind == "System.DivideByZeroException" {
				text = "System.DivideByZeroException: \u5c1d\u8bd5\u9664\u4ee5\u96f6\u3002\r\n   \u5728 KeLin.ClassManager.Tool.WapTool.CheckCurrpage(Int64 total, Int64 pagesize, Int64 currpage)"
			}
		case "detail-list":
			if sql, ok := e.cause.(*WAPFavoritesListSQLFillError); ok {
				if value, captured := favoritesSQLFillText(sql); captured {
					return value, nil
				}
			}
		}
	}
	if text == "" {
		return nil, fmt.Errorf("%w: uncaptured FavList.showclass Exception.ToString: %w", ErrWAPFavoritesPending, err)
	}
	return legacy.TextFromString(text + caller), nil
}
