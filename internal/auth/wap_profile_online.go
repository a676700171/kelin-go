package auth

import (
	"errors"

	"kelin-go/internal/legacy"
)

var ErrWAPProfileOnlinePending = errors.New("original profile online helper dependency is pending")

type WAPProfileOnlineSteps struct {
	ConvertInt32 func(legacy.Text) (int32, error)
}

func wapProfileOnlineConcat(parts ...legacy.Text) legacy.Text {
	result := legacy.Text{}
	for _, part := range parts {
		result = append(result, part...)
	}
	return result
}

// GetWAPProfileOnline is WapTool.GetOnline's exact ordinal flag and raw URL.
func GetWAPProfileOnline(httpStart, flag, sex legacy.Text) (legacy.Text, error) {
	status, alt := "off", "OFFLINE"
	if len(flag) == 1 && flag[0] == '1' {
		status, alt = "on", "ONLINE"
	}
	text := legacy.TextFromString
	return wapProfileOnlineConcat(text("<img src=\""), httpStart, text("NetImages/"+status), sex, text(".gif\" alt=\""+alt+"\"/>")), nil
}

// ConvertWAPProfileOnlineInt32ZhCN preserves Convert.ToInt32(string)'s null
// default and the captured Framework NumberStyles.Integer grammar.
func ConvertWAPProfileOnlineInt32ZhCN(value legacy.Text) (int32, error) {
	if value == nil {
		return 0, nil
	}
	number, err := legacy.ParseCLRInt64ZhCN(value)
	if err != nil {
		return 0, err
	}
	if number < -2147483648 || number > 2147483647 {
		return 0, legacy.ErrCLROverflow
	}
	return int32(number), nil
}

// GetWAPProfileOLTimePic retains the original reverse threshold scan and
// catch(Exception)->empty. An unfinished converter is not a business failure.
func GetWAPProfileOLTimePic(httpStart, lvlTimeImg legacy.Text, myTimes int64, p WAPProfileOnlineSteps) (legacy.Text, error) {
	empty := legacy.Text{}
	if len(lvlTimeImg) == 0 {
		return empty, nil
	}
	parts := splitUnits(lvlTimeImg, '_')
	thresholds := splitUnits(parts[0], '|')
	if len(parts) < 2 {
		return empty, nil
	}
	images := splitUnits(parts[1], '|')
	convert := p.ConvertInt32
	if convert == nil {
		convert = ConvertWAPProfileOnlineInt32ZhCN
	}
	for index := len(thresholds) - 1; index >= 0; index-- {
		value, err := convert(thresholds[index])
		if err != nil {
			if errors.Is(err, ErrWAPProfileOnlinePending) {
				return nil, err
			}
			return empty, nil
		}
		// mul is Int32 before conv.i8 in the original IL, not Int64 days.
		threshold := int64(int32(uint32(value) * uint32(86400)))
		if myTimes <= threshold {
			continue
		}
		if index >= len(images) {
			return empty, nil
		}
		text := legacy.TextFromString
		return wapProfileOnlineConcat(text("<img src=\""), httpStart, text("bbs/medal/"), images[index], text("\" alt=\".\"/>")), nil
	}
	return empty, nil
}
