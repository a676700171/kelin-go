package httpapp

import (
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Only four unchanged native CLR4.8/zh-CN frames are admitted. These are not
// Add's stacks or a serializer for errors from arbitrary callbacks.
func bindBookReplyShowClassNativeException(p auth.WAPBookReplyShowClassSteps) auth.WAPBookReplyShowClassSteps {
	if p.ExceptionString != nil {
		return p
	}
	prior, defaultParse := p.Observe, p.ParseInt32 == nil
	var active error
	var raw string
	p.Observe = func(event *auth.WAPBookReplyEvent) error {
		caught := event != nil && event.Stage == "outer-catch" && event.Offset == 0x0a77
		savedCause, savedRaw := active, raw
		active, raw = nil, ""
		if prior != nil {
			if err := prior(event); err != nil {
				return err
			}
		}
		if caught {
			active, raw = savedCause, savedRaw
			return nil
		}
		if event == nil {
			return nil
		}
		if event.Stage == "model-getter" && len(event.Args) == 2 {
			owner, ok := event.Args[0].(string)
			if model, modelOK := event.Args[1].(*auth.WAPClassModel); ok && owner == "class" && modelOK && model == nil && event.Name == "ismodel" && event.Offset == 0x0140 {
				active, raw = legacy.ErrCLRNullString, bookReplyShowClassNativeNull
			}
			if ok && owner == "site" && event.Name == "MaxPerPage_Default" && event.Offset == 0x09c3 {
				model, modelOK := event.Args[1].(*auth.WAPUserModel)
				if event.Args[1] == nil || modelOK && model == nil {
					active, raw = legacy.ErrCLRNullString, bookReplyShowClassNativeNull
				}
			}
		}
		if defaultParse && event.Stage == "parse" && event.Name == "Int32" && event.Offset == 0x05a5 && len(event.Args) == 1 {
			if value, ok := event.Args[0].(legacy.Text); ok {
				switch {
				case slices.Equal(value, legacy.TextFromString("junk")):
					active, raw = legacy.ErrCLRFormat, bookReplyShowClassNativeFormat
				case slices.Equal(value, legacy.TextFromString("2147483648")):
					active, raw = legacy.ErrCLROverflow, bookReplyShowClassNativeOverflow
				}
			}
		}
		return nil
	}
	p.ExceptionString = func(cause error) (legacy.Text, error) {
		if cause == nil || active == nil || cause != active {
			return nil, auth.ErrWAPBookReplyPending
		}
		return legacy.TextFromString(raw), nil
	}
	return p
}
