package auth

import (
	"slices"
	"strings"

	"kelin-go/internal/legacy"
)

type NativeClanChatSubmitSteps struct {
	Waiting    func() (bool, error)
	Write      func(legacy.Text) error
	SetContent func(legacy.Text) error
	Visit      func() error
}

func SubmitNativeClanChat(content, previous legacy.Text, steps NativeClanChatSubmitSteps) (info string, err error) {
	if content == nil || steps.Waiting == nil || steps.Write == nil || steps.SetContent == nil || steps.Visit == nil {
		return "", ErrNativeClanArithmetic
	}
	if len(content.Trim()) == 0 {
		info = "NULL"
	} else if strings.Contains(content.String(), "$(") {
		info = "ERR_FORMAT"
	} else if previous != nil && slices.Equal(content, previous) {
		info = "REPEAT"
	} else {
		waiting, e := steps.Waiting()
		if e != nil {
			return "", e
		}
		if waiting {
			info = "WAITING"
		} else {
			value := slices.Clone(content)
			if len(value) > 400 {
				value = value[:400]
			}
			if e = steps.Write(value); e != nil {
				return "", e
			}
			info = "OK"
			if e = steps.SetContent(value); e != nil {
				return info, e
			}
		}
	}
	if err = steps.Visit(); err != nil {
		return info, err
	}
	return info, nil
}
