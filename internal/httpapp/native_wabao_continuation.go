package httpapp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
)

const nativeWaBaoPausedRebateKey = "NativeWaBaoManagementPausedRebate"

// This record is created only after the original gate actually stopped before
// Business.Rebate. It contains command fields, never a submitted password.
type nativeWaBaoPausedRebate struct {
	SiteID, ClassID, SID string
	UserID               int64
	Command              frontend.WaBaoRebateCommand
	State                string
}

func nativeWaBaoRawRebateCommand(p NativeWaBaoRequest) frontend.WaBaoRebateCommand {
	value := func(key string) string { return p.Values.RawValue(key).String() }
	return frontend.WaBaoRebateCommand{SiteID: value("siteid"), ClassID: value("classid"), SID: value("sid"), Action: value("action"), Type: value("type"), Num: value("num"), Percent: value("per"), Message: value("message")}
}

func nativeWaBaoRebateCommand(p NativeWaBaoRequest) (frontend.WaBaoRebateCommand, error) {
	var values [8]string
	for i, key := range []string{"siteid", "classid", "sid", "action", "type", "num", "per", "message"} {
		value, err := p.Value(key)
		if err != nil {
			return frontend.WaBaoRebateCommand{}, err
		}
		values[i] = value
	}
	return frontend.WaBaoRebateCommand{SiteID: values[0], ClassID: values[1], SID: values[2], Action: values[3], Type: values[4], Num: values[5], Percent: values[6], Message: values[7]}, nil
}

func nativeWaBaoPausedRecord(p NativeWaBaoRequest) (nativeWaBaoPausedRebate, bool, error) {
	if p.session == nil {
		return nativeWaBaoPausedRebate{}, false, auth.ErrNativeWaBaoDependency
	}
	raw, found := p.session.GetString(nativeWaBaoPausedRebateKey)
	if !found || raw == "" {
		return nativeWaBaoPausedRebate{}, false, nil
	}
	var record nativeWaBaoPausedRebate
	if err := json.Unmarshal([]byte(raw), &record); err != nil {
		return record, true, auth.ErrNativeWaBaoDependency
	}
	if record.State != "pending" && record.State != "consumed" {
		return record, true, auth.ErrNativeWaBaoDependency
	}
	return record, true, nil
}

func nativeWaBaoStorePaused(p NativeWaBaoRequest, record nativeWaBaoPausedRebate) error {
	raw, err := json.Marshal(record)
	if err != nil {
		return err
	}
	if p.session == nil || !p.session.SetString(nativeWaBaoPausedRebateKey, string(raw)) {
		return auth.ErrNativeWaBaoDependency
	}
	return nil
}

func nativeWaBaoPauseRebate(p NativeWaBaoRequest, command frontend.WaBaoRebateCommand) error {
	original, err := nativeWaBaoRebateCommand(p)
	if err != nil {
		return err
	}
	if original != command || command.Action != "gomod" || p.Actor.UserID <= 0 || p.Denied {
		return auth.ErrNativeWaBaoDependency
	}
	record := nativeWaBaoPausedRebate{SiteID: p.Context.SiteID, ClassID: p.Context.ClassID, SID: p.Context.SID, UserID: p.Actor.UserID, Command: command, State: "pending"}
	previous, found, err := nativeWaBaoPausedRecord(p)
	if err != nil {
		return err
	}
	if found && previous.SiteID == record.SiteID && previous.ClassID == record.ClassID && previous.SID == record.SID && previous.UserID == record.UserID && previous.Command == command && previous.State == "consumed" {
		return auth.ErrNativeWaBaoDependency
	}
	return nativeWaBaoStorePaused(p, record)
}

func nativeWaBaoMatchingPaused(p NativeWaBaoRequest, command frontend.WaBaoRebateCommand) (nativeWaBaoPausedRebate, error) {
	record, found, err := nativeWaBaoPausedRecord(p)
	if err != nil {
		return record, err
	}
	if !found || record.State != "pending" || record.SiteID != p.Context.SiteID || record.ClassID != p.Context.ClassID || record.SID != p.Context.SID || record.UserID != p.Actor.UserID || record.Command != command {
		return record, auth.ErrNativeWaBaoDependency
	}
	return record, nil
}

func (s NativeWaBaoService) SubmitWaBaoManagementPassword(ctx context.Context, r *http.Request, page frontend.WaBaoPage) (frontend.WaBaoResult, error) {
	if page != frontend.WaBaoRanking && page != frontend.WaBaoRebate {
		return frontend.WaBaoResult{}, auth.ErrNativeWaBaoDependency
	}
	p, result, err := s.start(ctx, r, page)
	if err != nil {
		return result, err
	}
	if p.Release != nil {
		defer p.Release()
	}
	if r.Method != http.MethodPost {
		return result, auth.ErrNativeWaBaoDependency
	}
	password, err := p.Value("needpassword")
	if err != nil {
		return result, err
	}
	goValue, err := p.Value("go")
	if err != nil {
		return result, err
	}
	if password == "" && goValue == "" && page != frontend.WaBaoRanking {
		return result, auth.ErrNativeWaBaoDependency
	}
	action, err := p.Value("action")
	if err != nil {
		return result, err
	}
	var command frontend.WaBaoRebateCommand
	var paused nativeWaBaoPausedRebate
	if action == "gomod" {
		if page != frontend.WaBaoRebate {
			return result, auth.ErrNativeWaBaoDependency
		}
		command, err = nativeWaBaoRebateCommand(p)
		if err != nil {
			return result, err
		}
		if err = nativeWaBaoCommandContext(p, command.SiteID, command.ClassID, command.SID, true); err != nil {
			return result, err
		}
	} else if action != "" {
		return result, auth.ErrNativeWaBaoDependency
	}
	if page == frontend.WaBaoRanking {
		kind, e := p.Value("type")
		if e != nil {
			return result, e
		}
		if kind != "2" {
			return result, auth.ErrNativeWaBaoDependency
		}
	}
	err = s.load(ctx, r, p, &result)
	var stopped *nativeWaBaoManagementStopped
	if errors.As(err, &stopped) {
		return result, nil
	}
	if err != nil {
		return result, err
	}
	if action != "gomod" {
		return result, nil
	}
	paused, err = nativeWaBaoMatchingPaused(p, command)
	if err != nil {
		return result, err
	}
	// The source holds the real ASPNETSession request lock. Consume before the
	// first recipient query/write; even nil-query OK or partial failure cannot
	// reopen this password continuation as another monetary execution.
	paused.State = "consumed"
	if err = nativeWaBaoStorePaused(p, paused); err != nil {
		return frontend.WaBaoResult{}, err
	}
	out, cause := s.Business.Rebate(ctx, p.Actor, command.Type, command.Num, command.Percent, command.Message)
	if err = s.outcome(ctx, p, &result, out, cause); err != nil {
		return result, err
	}
	return result, nil
}
