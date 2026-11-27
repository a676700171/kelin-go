package httpapp

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type NativeHomepageWMLReader interface {
	ReadNativeHomepageWML(context.Context, int64, int64, string) (string, error)
}

type NativeHomepageWMLSource struct {
	DB      *sql.DB
	Timeout time.Duration
}

type NativeHomepageWMLMissingError struct{ ID int64 }

func (e *NativeHomepageWMLMissingError) Error() string {
	return "approved native homepage content block is missing"
}
func (e *NativeHomepageWMLMissingError) Unwrap() error { return ErrNativeHomepagePending }

// The direct query preserves the approved shared/current-site content scope;
// missing blocks fail visibly instead of replacing actual content with samples.
func (s NativeHomepageWMLSource) ReadNativeHomepageWML(ctx context.Context, siteID, id int64, ver string) (string, error) {
	if ctx == nil || s.DB == nil || s.Timeout <= 0 || siteID <= 0 || id <= 0 {
		return "", ErrNativeMemberPageSource
	}
	ctx, cancel := context.WithTimeout(ctx, s.Timeout)
	defer cancel()
	rows, err := s.DB.QueryContext(ctx, "SELECT `id`,`userid`,`book_content`,`book_content2` FROM `wap_wml` WHERE `id`=? AND `ischeck`=0 AND (`userid`=1000 OR `userid`=?) LIMIT 2", id, siteID)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var found bool
	var result string
	for rows.Next() {
		var actualID, owner int64
		var first, second sql.NullString
		if err := rows.Scan(&actualID, &owner, &first, &second); err != nil {
			return "", err
		}
		if found || actualID != id || owner != siteID && owner != 1000 {
			return "", ErrNativeMemberPageSource
		}
		found = true
		result = second.String
		if ver == "1" {
			result = first.String
		}
		if !utf8.ValidString(result) {
			return "", ErrNativeMemberPageSource
		}
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	if !found {
		return "", &NativeHomepageWMLMissingError{ID: id}
	}
	return result, nil
}

func (s NativeHomepageService) expandWML(ctx context.Context, page nativeMemberResolvedPage, source string, stack map[int64]bool, depth int) (string, error) {
	if len(source) > nativeLayoutMaxSource || depth > 12 {
		return "", fmt.Errorf("%w: getwml display expansion limit", ErrNativeHomepagePending)
	}
	var failure error
	result := nativeHomepageUBB.ReplaceAllStringFunc(source, func(token string) string {
		if failure != nil {
			return token
		}
		parts := nativeHomepageUBB.FindStringSubmatch(token)
		if strings.ToLower(parts[2]) != "getwml" || parts[1] != "" {
			return token
		}
		id, err := strconv.ParseInt(parts[3], 10, 64)
		if err != nil || id <= 0 || s.WML == nil {
			failure = fmt.Errorf("%w: invalid or unbound getwml block", ErrNativeHomepagePending)
			return token
		}
		if stack[id] {
			failure = fmt.Errorf("%w: getwml cycle at block %d", ErrNativeHomepagePending, id)
			return token
		}
		block, err := s.WML.ReadNativeHomepageWML(ctx, page.envelope.Site.SiteID, id, page.display.Ver.String())
		if err != nil {
			var missing *NativeHomepageWMLMissingError
			if errors.As(err, &missing) && missing.ID == id {
				return ""
			}
			failure = err
			return token
		}
		stack[id] = true
		block, err = s.expandWML(ctx, page, block, stack, depth+1)
		delete(stack, id)
		if err != nil {
			failure = err
			return token
		}
		return block
	})
	if failure != nil {
		return "", failure
	}
	if len(result) > nativeLayoutMaxSource {
		return "", fmt.Errorf("%w: expanded getwml display size", ErrNativeHomepagePending)
	}
	return result, nil
}
