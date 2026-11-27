package repository

import (
	"errors"
	"fmt"
	"slices"
	"strconv"

	"kelin-go/internal/legacy"
)

var ErrWapIndexEditOrderPlanPending = errors.New("WapIndexEdit order SQL shape pending")

const wapIndexEditOrderQuery = "UPDATE `class` SET `rank`=? WHERE `userid`=? AND `classid`=?"

type WapIndexEditOrderPlan struct {
	Query   string
	Rank    int64
	SiteID  int64
	ClassID int64
}

func wapIndexEditOrderCut(value legacy.Text, separator string) (legacy.Text, legacy.Text, bool) {
	delimiter := legacy.TextFromString(separator)
	position := -1
	for n := 0; n+len(delimiter) <= len(value); n++ {
		if slices.Equal(value[n:n+len(delimiter)], delimiter) {
			if position >= 0 {
				return nil, nil, false
			}
			position = n
		}
	}
	if position < 0 {
		return nil, nil, false
	}
	return value[:position], value[position+len(delimiter):], true
}

func wapIndexEditOrderInteger(value legacy.Text, canonical bool) (int64, bool) {
	// Reuse the original SQL BIGINT comparison domain independently checked
	// against SQL Server in TestWAPRolePassIntegerDomainAgainstOriginalSQL.
	parsed, err := rolePassIntegerLiteral(value)
	if err != nil {
		return 0, false
	}
	number, ok := parsed.(int64)
	if !ok { // SQL NULL is not an Int64 plan key.
		return 0, false
	}
	if canonical && !slices.Equal(value, legacy.TextFromString(strconv.FormatInt(number, 10))) {
		return 0, false
	}
	return number, true
}

// Parse only one original order command; never merge/reorder the two writes.
// The caller retains connection opening, owner resolution and error ordering.
func ParseWapIndexEditOrderPlan(_ legacy.Text, commandType int64, source legacy.Text) (WapIndexEditOrderPlan, error) {
	pending := func(reason string) (WapIndexEditOrderPlan, error) {
		return WapIndexEditOrderPlan{}, fmt.Errorf("%w: %s", ErrWapIndexEditOrderPlanPending, reason)
	}
	if commandType != 1 {
		return pending("CommandType")
	}
	prefix := legacy.TextFromString("update [class] set rank=")
	if len(source) < len(prefix) || !slices.Equal(source[:len(prefix)], prefix) {
		return pending("SQL prefix")
	}
	rankText, remainder, ok := wapIndexEditOrderCut(source[len(prefix):], " where userid=")
	if !ok {
		return pending("rank predicate shape")
	}
	siteText, classText, ok := wapIndexEditOrderCut(remainder, " and classid=")
	if !ok {
		return pending("site/class predicate shape")
	}
	// Rank/class are original Int64.Parse -> ToString results. SiteId is
	// concatenated unchanged; do not apply CLR.Parse, trim Unicode or accept
	// decimal/scientific/arithmetic SQL expressions without separate evidence.
	rank, ok := wapIndexEditOrderInteger(rankText, true)
	if !ok {
		return pending("canonical rank Int64")
	}
	site, ok := wapIndexEditOrderInteger(siteText, false)
	if !ok {
		return pending("site SQL BIGINT literal outside verified domain")
	}
	class, ok := wapIndexEditOrderInteger(classText, true)
	if !ok {
		return pending("canonical class Int64")
	}
	return WapIndexEditOrderPlan{Query: wapIndexEditOrderQuery, Rank: rank, SiteID: site, ClassID: class}, nil
}
