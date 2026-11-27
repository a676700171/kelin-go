package httpapp

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type nativeMemberCountProcess struct {
	ip                                           map[string]string
	weatherDay                                   string
	city, city1, city2, search, browser, network string
	bookID                                       int64
}

func (s *nativeMemberCountProcess) resetClassification() {
	s.city, s.city1, s.city2, s.search, s.browser, s.network = "\u5176\u5b83", "\u5176\u5b83", "\u5176\u5b83", "\u5176\u5b83", "\u5176\u5b83", "\u5176\u5b83"
	s.bookID = 0
}

// Count has independent static Close/Detail settings and process state, not
// PageWap's request flags. Keep one service across requests in the same process.
type NativeMemberCountService struct {
	mu            sync.Mutex
	binding       NativeMemberVisitBinding
	store         repository.NativeMemberCountStore
	matching      auth.WAPCultureSteps
	close, detail legacy.Text
	now           func() time.Time
	state         nativeMemberCountProcess
}

var _ NativeMemberCountExecutor = (*NativeMemberCountService)(nil)

func NewNativeMemberCountService(store repository.NativeMemberCountStore, binding NativeMemberVisitBinding, settings *legacy.AppSettings, matching auth.WAPCultureSteps, now func() time.Time) (*NativeMemberCountService, error) {
	if nativeMemberLoginMissing(store) || settings == nil || matching.IndexOf == nil || matching.StartsWith == nil || now == nil || binding.ServerUUID == "" || binding.Schema == "" || binding.Actor == "" {
		return nil, ErrNativeMemberVisitUnavailable
	}
	close, err := settings.GetAppString(legacy.TextFromString("KL_VisiteCount_Close"))
	if err != nil {
		return nil, err
	}
	detail, err := settings.GetAppString(legacy.TextFromString("KL_VisiteCount_Detail"))
	if err != nil {
		return nil, err
	}
	s := &NativeMemberCountService{store: store, binding: binding, matching: matching, close: slices.Clone(close), detail: slices.Clone(detail), now: now}
	s.state.ip = make(map[string]string)
	s.state.resetClassification()
	return s, nil
}

func nativeCountReceipt(receipt repository.NativeMemberCountReceipt) NativeMemberVisitReceipt {
	return NativeMemberVisitReceipt{Stage: receipt.Stage, Attempted: receipt.Attempted, Confirmed: receipt.Confirmed, Affected: receipt.Affected}
}

func (s *NativeMemberCountService) ExecuteNativeMemberCount(ctx context.Context, binding NativeMemberVisitBinding, frame NativeMemberCountFrame) (NativeMemberVisitResult, error) {
	return s.executeNativeCount(ctx, binding, frame, 0)
}

// types is supplied only by the retained member-zero facade or typed link
// entrypoint. One shared service retains the original process-static IP cache
// and classification state across those callers.
func (s *NativeMemberCountService) executeNativeCount(ctx context.Context, binding NativeMemberVisitBinding, frame NativeMemberCountFrame, types int64) (out NativeMemberVisitResult, err error) {
	out.Stage = "Count dependencies"
	defer func() {
		if err != nil {
			out.Returned = false
			for _, receipt := range out.Receipts {
				out.RetryForbidden = out.RetryForbidden || receipt.Attempted
			}
			err = &NativeMemberVisitError{Stage: out.Stage, RetryForbidden: out.RetryForbidden, Cause: err}
		}
	}()
	if s == nil || ctx == nil || s.store == nil || s.now == nil || s.binding != binding {
		return out, ErrNativeMemberVisitUnavailable
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	if s.close.String() == "1" {
		out.Returned, out.Stage = true, "Count closed"
		return out, nil
	}
	if frame.SiteID <= 0 || frame.UserID < 0 || types < 0 {
		return out, ErrNativeMemberVisitUnavailable
	}
	// Original Count.SaveCount receives the nullable constructor wml title.
	if frame.Title != nil && !slices.Equal(frame.Title, legacy.TextFromString(frame.Title.String())) {
		return out, ErrNativeMemberVisitUnavailable
	}
	for _, value := range []legacy.Text{frame.URL, frame.WelcomeURL, frame.UA, frame.IP, frame.UserStartTime, frame.Host, frame.Owner, frame.Mobile, frame.GUID, frame.City, frame.ClassName} {
		if value == nil || !slices.Equal(value, legacy.TextFromString(value.String())) {
			return out, ErrNativeMemberVisitUnavailable
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return out, err
	}
	storeBinding := repository.NativeMemberCountBinding{ServerUUID: binding.ServerUUID, Schema: binding.Schema, Actor: binding.Actor}
	var op repository.NativeMemberCountOperation
	if types == 0 {
		op, err = s.store.OpenNativeMemberCount(ctx, storeBinding)
	} else {
		op, err = repository.OpenNativeLinkCount(ctx, s.store, storeBinding, repository.NativeLinkCountScope{SiteID: frame.SiteID, LinkID: types})
	}
	if err != nil {
		return out, err
	}
	if nativeMemberLoginMissing(op) {
		return out, ErrNativeMemberVisitUnavailable
	}
	defer func() {
		if closeErr := op.Close(); closeErr != nil {
			out.Stage = "Count connection close"
			err = errors.Join(err, closeErr)
		}
	}()
	out.Stage = "Count daily read"
	before, receipt, err := op.ReadDaily(frame.SiteID, types)
	out.Receipts = append(out.Receipts, nativeCountReceipt(receipt))
	if err != nil || !receipt.Confirmed {
		return out, errors.Join(ErrNativeMemberVisitUnconfirmed, err)
	}
	row := repository.NativeMemberCountDaily{SiteID: frame.SiteID}
	if before != nil {
		row = before.Model
	}
	s.state.bookID = row.ID
	row.SiteID, row.Types, row.Date = frame.SiteID, types, s.now()
	row.Counters[0] += 1 + frame.OtherPageCount
	first := len(frame.UserStartTime) == 0
	if first {
		row.Counters[1]++
		row.Counters[2]++
	} else {
		if start, parseErr := legacy.ParseCLRVisitGeneralDateZhCN(frame.UserStartTime); parseErr == nil {
			if now, clockErr := legacy.CLRBusinessDateTime(s.now(), 2); clockErr == nil {
				if ticks, subtractErr := legacy.CLRDateTimeSubtract(now, start); subtractErr == nil {
					minutes := (ticks / 600000000 % 60) % 30
					if minutes > 0 {
						row.Counters[2] += minutes
					}
				}
			}
		}
		// Source changes only a local userStartTime, not Session's old start.
	}
	out.Stage = "Count process classification"
	day := strconv.Itoa(s.now().In(legacy.Shanghai()).Day())
	if s.state.weatherDay != day {
		clear(s.state.ip)
		s.state.weatherDay = day
	}
	key, needle := strconv.FormatInt(frame.SiteID, 10), frame.IP.String()+"."+strconv.FormatInt(types, 10)
	if !strings.Contains(s.state.ip[key], needle) {
		row.Counters[3]++
		s.state.ip[key] += needle
	}
	out.Receipts = append(out.Receipts, NativeMemberVisitReceipt{Stage: "Count process state", Attempted: true, Confirmed: true})
	if err := s.classify(&row, frame); err != nil {
		return out, err
	}
	out.Stage = "Count daily save"
	id, receipt, err := op.SaveDaily(before, row)
	out.Receipts = append(out.Receipts, nativeCountReceipt(receipt))
	if err != nil || !receipt.Confirmed || id <= 0 {
		return out, errors.Join(ErrNativeMemberVisitUnconfirmed, err)
	}
	s.state.bookID = id
	out.Stage = "Count site totals"
	receipt, err = op.AddSiteTotals(frame.Owner, frame.OtherPageCount+1, first)
	out.Receipts = append(out.Receipts, nativeCountReceipt(receipt))
	if err != nil || !receipt.Confirmed {
		return out, errors.Join(ErrNativeMemberVisitUnconfirmed, err)
	}
	if s.detail.String() != "1" {
		s.state.resetClassification()
		out.Returned, out.Stage = true, ""
		return out, nil
	}
	out.Stage = "Count detail model"
	from, err := s.detailSource(frame)
	if err != nil {
		return out, err
	}
	model := repository.NativeMemberCountDetail{SiteID: frame.SiteID, Types: types, BookID: s.state.bookID, UserID: frame.UserID,
		URL: slices.Clone(frame.URL), WelcomeURL: slices.Clone(frame.WelcomeURL), From: legacy.TextFromString(from),
		Search: legacy.TextFromString(s.state.search), SearchKey: legacy.Text{}, UA: slices.Clone(frame.UA), Browser: legacy.TextFromString(s.state.browser),
		IP: slices.Clone(frame.IP), City1: legacy.TextFromString(s.state.city1), City2: legacy.TextFromString(s.state.city2), Network: legacy.TextFromString(s.state.network),
		Mobile: slices.Clone(frame.Mobile), GUID: slices.Clone(frame.GUID), ClassName: nativeMemberVisitLeft(frame.ClassName, 50), Title: nativeMemberVisitLeft(frame.Title, 50), Date: s.now()}
	out.Stage = "Count detail insert"
	receipt, err = op.InsertDetail(model)
	out.Receipts = append(out.Receipts, nativeCountReceipt(receipt))
	if err != nil {
		var insertion *repository.NativeMemberCountDetailError
		if !errors.As(err, &insertion) || !receipt.Attempted {
			return out, err
		}
		if insertion.RepairRequired {
			return out, errors.Join(repository.ErrNativeMemberCountRepairUnavailable, err)
		}
		// Source suppresses ordinary INSERT errors; retain the unconfirmed detail
		// receipt rather than asserting that every optional write succeeded.
		out.Receipts[len(out.Receipts)-1].Suppressed = true
		err = nil
	} else if !receipt.Confirmed {
		return out, ErrNativeMemberVisitUnconfirmed
	}
	s.state.resetClassification()
	out.Returned, out.Stage = true, ""
	return out, nil
}

func (s *NativeMemberCountService) contains(source legacy.Text, token string) (bool, error) {
	n, err := s.matching.IndexOf(source, legacy.TextFromString(token))
	return n >= 0, err
}

func (s *NativeMemberCountService) classify(row *repository.NativeMemberCountDaily, frame NativeMemberCountFrame) error {
	s.state.city = frame.City.String()
	if s.state.city != "" {
		province := strings.SplitN(s.state.city, "\u7701", 2)[0]
		city := strings.SplitN(strings.ReplaceAll(s.state.city, province+"\u7701", ""), "\u5e02", 2)[0]
		s.state.city1, s.state.city2 = strings.SplitN(province, " ", 2)[0], strings.SplitN(city, " ", 2)[0]
		for _, place := range []struct{ token, label string }{{"\u5317\u4eac", "\u5317\u4eac"}, {"\u4e0a\u6d77", "\u4e0a\u6d77"}, {"\u5929\u6d25", "\u5929\u6d25"}, {"\u91cd\u5e86", "\u91cd\u5e86"}, {"\u5185\u8499\u53e4", "\u5185\u8499"}, {"\u5b81\u590f", "\u5b81\u590f"}, {"\u65b0\u7586", "\u65b0\u7586"}, {"\u897f\u85cf", "\u897f\u85cf"}, {"\u5e7f\u897f", "\u5e7f\u897f"}} {
			found, err := s.contains(legacy.TextFromString(s.state.city1), place.token)
			if err != nil {
				return err
			}
			if found {
				s.state.city1 = place.label
				break
			}
		}
	}
	welcome, err := legacy.CLRLowerZhCN(frame.WelcomeURL)
	if err != nil {
		return err
	}
	for n, search := range []struct{ token, label string }{{"google", "\u8c37\u6b4c"}, {"soso", "\u641c\u641c"}, {"baidu", "\u767e\u5ea6"}, {"sogou", "\u641c\u72d7"}, {"yahoo", "\u96c5\u864e"}, {"bing", "\u5fc5\u5e94"}, {"youdao", "\u6709\u9053"}, {"gougou", "\u72d7\u72d7"}} {
		found, err := s.contains(welcome, search.token)
		if err != nil {
			return err
		}
		if found {
			row.Counters[n+4]++
			s.state.search = search.label
		}
	}
	for n, city := range []string{"\u5317\u4eac", "\u4e0a\u6d77", "\u5e7f\u5dde", "\u6df1\u5733"} {
		found, err := s.contains(frame.City, city)
		if err != nil {
			return err
		}
		if found {
			row.Counters[n+12]++
		}
	}
	for _, network := range []struct {
		label string
		index int
	}{{"\u7535\u4fe1", 18}, {"\u79fb\u52a8", 16}, {"\u8054\u901a", 17}, {"\u94c1\u901a", -1}, {"\u7f51\u901a", -1}} {
		found, err := s.contains(frame.City, network.label)
		if err != nil {
			return err
		}
		if found {
			if network.index >= 0 {
				row.Counters[network.index]++
			}
			s.state.network = network.label
		}
	}
	ua, err := legacy.CLRLowerZhCN(frame.UA)
	if err != nil {
		return err
	}
	for _, browser := range []struct {
		label string
		index int
	}{{"safari", 19}, {"chrome", 20}, {"opera", 21}, {"uc", 23}, {"qq", 24}, {"window", 22}} {
		found, err := s.contains(ua, browser.label)
		if err != nil {
			return err
		}
		if found {
			row.Counters[browser.index]++
			s.state.browser = browser.label
			break
		}
	}
	return nil
}

func (s *NativeMemberCountService) detailSource(frame NativeMemberCountFrame) (string, error) {
	if len(frame.Mobile) == 11 {
		return "\u4fe1\u606f\u4e0b\u884c", nil
	}
	if len(frame.WelcomeURL) == 0 {
		return "\u76f4\u63a5\u8bbf\u95ee", nil
	}
	n, err := s.matching.IndexOf(frame.WelcomeURL, legacy.TextFromString("_QR"))
	if err != nil {
		return "", err
	}
	if n == 0 {
		return "\u4e8c\u7ef4\u7801", nil
	}
	if s.state.search != "" && s.state.search != "\u5176\u5b83" {
		return "\u641c\u7d22\u5f15\u64ce", nil
	}
	welcome, err := legacy.CLRLowerZhCN(frame.WelcomeURL)
	if err != nil {
		return "", err
	}
	for _, scheme := range []string{"http://", "https://"} {
		starts, err := s.matching.StartsWith(welcome, append(legacy.TextFromString(scheme), frame.Host...))
		if err != nil {
			return "", err
		}
		if !starts {
			return "\u5916\u90e8\u94fe\u63a5", nil
		}
	}
	return "\u672c\u7ad9\u94fe\u63a5", nil
}
