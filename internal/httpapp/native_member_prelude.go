package httpapp

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

var ErrNativeMemberPrelude = errors.New("native member common effect dependency unavailable or unconfirmed")

type NativeMemberCommonBinding struct{ ServerUUID, Schema, Actor string }
type NativeMemberCommonReceipt = repository.NativeMemberCommonEffectsReceipt
type NativeMemberCommonResult struct {
	MoneyName      legacy.Text
	Receipts       []NativeMemberCommonReceipt
	Diagnostics    []string
	RetryForbidden bool
}
type NativeMemberCommonStore interface {
	ApplyMedal(context.Context, NativeMemberCommonBinding, int64, int64, legacy.Text, legacy.Text, string) (NativeMemberCommonReceipt, error)
	IncrementClass(context.Context, NativeMemberCommonBinding, int64, int64) (NativeMemberCommonReceipt, error)
	DeleteOnline(context.Context, NativeMemberCommonBinding, *legacy.WAPDelOnlineParameters) (NativeMemberCommonReceipt, error)
}
type NativeMemberCommonEffectsAdapter struct {
	Repository repository.NativeMemberCommonEffectsRepository
}

func nativeCommonBinding(binding NativeMemberCommonBinding) repository.NativeMemberCommonEffectsBinding {
	return repository.NativeMemberCommonEffectsBinding{ServerUUID: binding.ServerUUID, Schema: binding.Schema, Actor: binding.Actor}
}
func (a NativeMemberCommonEffectsAdapter) ApplyMedal(ctx context.Context, b NativeMemberCommonBinding, s, u int64, before, after legacy.Text, stage string) (NativeMemberCommonReceipt, error) {
	return a.Repository.ApplyMedal(ctx, nativeCommonBinding(b), s, u, before, after, stage)
}
func (a NativeMemberCommonEffectsAdapter) IncrementClass(ctx context.Context, b NativeMemberCommonBinding, s, c int64) (NativeMemberCommonReceipt, error) {
	return a.Repository.IncrementClass(ctx, nativeCommonBinding(b), s, c)
}
func (a NativeMemberCommonEffectsAdapter) DeleteOnline(ctx context.Context, b NativeMemberCommonBinding, p *legacy.WAPDelOnlineParameters) (NativeMemberCommonReceipt, error) {
	return a.Repository.DeleteOnline(ctx, nativeCommonBinding(b), p)
}

type NativeMemberGUIDPlan struct {
	Value  legacy.Text
	Cookie string
}

func PlanNativeMemberGUID(incoming legacy.Text, now time.Time) (NativeMemberGUIDPlan, error) {
	value := slices.Clone(incoming[:min(len(incoming), 16)])
	if len(value) != 0 {
		return NativeMemberGUIDPlan{Value: value}, nil
	}
	var prefix [3]byte
	if _, err := rand.Read(prefix[:]); err != nil {
		return NativeMemberGUIDPlan{}, err
	}
	local := now.In(legacy.Shanghai())
	value = legacy.TextFromString(hex.EncodeToString(prefix[:]) + fmt.Sprintf("%02d%02d%02d%02d%02d", local.Day(), local.Hour(), local.Minute(), local.Second(), local.Nanosecond()/10000000))
	expires, err := legacy.AddLegacyYear(local)
	if err != nil {
		return NativeMemberGUIDPlan{}, err
	}
	cookie := (&http.Cookie{Name: "GUID", Value: value.String(), Path: "/", Expires: expires}).String()
	if cookie == "" {
		return NativeMemberGUIDPlan{}, ErrNativeMemberPrelude
	}
	return NativeMemberGUIDPlan{Value: value, Cookie: cookie}, nil
}

type NativeMemberMedalFrame struct {
	SiteID, UserID, Money, Expr int64
	MoneyName, Version          legacy.Text
	PhaseFilter                 legacy.NativeMemberInputFilter
}
type NativeMemberClassTailFrame struct {
	SiteID, ClassModelID                    int64
	SiteText, ClassText, PathInfo, Interval legacy.Text
}
type NativeMemberPreludeExecutor struct {
	Binding NativeMemberCommonBinding
	Store   NativeMemberCommonStore
	IndexOf auth.WAPCultureIndexOf
}

func selectNativeMemberMedal(thresholds, images legacy.Text, score int64) legacy.Text {
	rules, names := strings.Split(thresholds.String(), ","), strings.Split(images.String(), ",")
	for n := len(rules) - 1; n >= 0; n-- {
		threshold, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(rules[n]))
		if err != nil || threshold < math.MinInt32 || threshold > math.MaxInt32 {
			return legacy.Text{}
		}
		if score > threshold {
			if n >= len(names) {
				return legacy.Text{}
			}
			return legacy.TextFromString(names[n])
		}
	}
	return legacy.Text{}
}

func (s *NativeMemberPreludeExecutor) ExecuteAutoMedals(ctx context.Context, frame NativeMemberMedalFrame) (out NativeMemberCommonResult, err error) {
	out.MoneyName = slices.Clone(frame.MoneyName)
	if frame.UserID == 0 {
		return out, nil
	}
	if ctx == nil || s == nil || nativeMemberLoginMissing(s.Store) || s.IndexOf == nil || frame.SiteID <= 0 || frame.UserID < 0 || frame.MoneyName == nil {
		return out, ErrNativeMemberPrelude
	}
	for _, phase := range []struct {
		threshold, images int32
		score             int64
		stage             string
	}{{42, 43, frame.Money, "money-medal"}, {44, 45, frame.Expr, "experience-medal"}} {
		candidate := selectNativeMemberMedal(legacy.WAPSiteDefault(frame.Version, phase.threshold), legacy.WAPSiteDefault(frame.Version, phase.images), phase.score)
		if len(candidate) == 0 {
			continue
		}
		index, err := s.IndexOf(out.MoneyName, candidate)
		if err != nil {
			return out, err
		}
		if index >= 0 {
			continue
		}
		filtered, err := frame.PhaseFilter.ToHtm(candidate)
		if err != nil {
			return out, err
		}
		before := slices.Clone(out.MoneyName)
		out.MoneyName = append(append(slices.Clone(before), '|'), filtered...)
		receipt, err := s.Store.ApplyMedal(ctx, s.Binding, frame.SiteID, frame.UserID, before, slices.Clone(out.MoneyName), phase.stage)
		out.Receipts = append(out.Receipts, receipt)
		out.RetryForbidden = out.RetryForbidden || receipt.Attempted
		if err != nil || !receipt.Attempted || !receipt.Confirmed {
			return out, errors.Join(ErrNativeMemberPrelude, err)
		}
	}
	return out, nil
}

func (s *NativeMemberPreludeExecutor) ExecuteClassTail(ctx context.Context, frame NativeMemberClassTailFrame) (out NativeMemberCommonResult, err error) {
	if ctx == nil || s == nil || nativeMemberLoginMissing(s.Store) || s.IndexOf == nil {
		return out, ErrNativeMemberPrelude
	}
	failed := func(stage string, receipt NativeMemberCommonReceipt, cause error) (NativeMemberCommonResult, error) {
		if receipt.Stage != "" {
			out.Receipts = append(out.Receipts, receipt)
		}
		out.RetryForbidden = out.RetryForbidden || receipt.Attempted
		out.Diagnostics = append(out.Diagnostics, "common effect failed at "+stage)
		return out, nil
	}
	if frame.ClassModelID != 0 {
		index, err := s.IndexOf(frame.PathInfo, legacy.TextFromString("wapindex"))
		if err != nil {
			return failed("class-path", NativeMemberCommonReceipt{}, err)
		}
		if index > 0 {
			receipt, err := s.Store.IncrementClass(ctx, s.Binding, frame.SiteID, frame.ClassModelID)
			if err != nil || !receipt.Confirmed {
				return failed("class-hits", receipt, err)
			}
			out.Receipts = append(out.Receipts, receipt)
		}
	}
	if frame.ClassText.String() == "0" {
		parameters, err := legacy.PrepareWAPDelOnlineParameters(frame.SiteText, frame.Interval, legacy.WAPDelOnlineSQLZeroEqual)
		if err != nil {
			return failed("del-online-parameters", NativeMemberCommonReceipt{}, err)
		}
		if !parameters.Skip {
			receipt, err := s.Store.DeleteOnline(ctx, s.Binding, parameters)
			if err != nil || !receipt.Confirmed {
				return failed("del-online", receipt, err)
			}
			out.Receipts = append(out.Receipts, receipt)
		}
	}
	return out, nil
}

// Uses the original token as configured, while lowercasing each incoming value.
// Values are the already-decoded request, never a second read of POST body.
func nativeMemberCheckInput(r *http.Request, values legacy.RequestValues, tokens legacy.Text) (bool, error) {
	for _, token := range strings.Split(tokens.String(), "|") {
		if strings.TrimSpace(token) == "" {
			continue
		}
		for _, group := range []legacy.Values{values.Form, values.Query} {
			seen := map[string]bool{}
			for _, parameter := range group {
				key := ""
				if parameter.Name != nil {
					key = parameter.Name.String()
				}
				if seen[key] {
					continue
				}
				seen[key] = true
				value := group.Get(key)
				if parameter.Name == nil {
					value = parameter.Value
				}
				lower, err := legacy.CLRLowerZhCN(value)
				if err != nil {
					return false, err
				}
				if strings.Contains(lower.String(), token) {
					return true, nil
				}
			}
		}
		for _, cookie := range r.Cookies() {
			lower, err := legacy.CLRLowerZhCN(legacy.TextFromString(cookie.Value))
			if err != nil {
				return false, err
			}
			if strings.Contains(lower.String(), token) {
				return true, nil
			}
		}
	}
	return false, nil
}
