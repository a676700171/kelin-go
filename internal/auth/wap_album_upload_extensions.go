package auth

import (
	"fmt"
	"slices"

	"kelin-go/internal/legacy"
)

const wapAlbumDangerousExtensions = "|.asa|.asp|.aspx|.ashx|.asmx|.axd|.cer|.cdx|.config|.cs|.cshtml|.dll|.exe|.hta|.htaccess|.jsp|.php|.phtml|.pl|.py|.rb|.shtml|.soap|.svc|.vb|.vbs|.wsf|"

// Only the PageWap method body; its caller owns the separate PageWap Ensure.
func WAPAlbumUploadDangerousExtension(extension legacy.Text, lower func(legacy.Text) (legacy.Text, error), startsWith WAPCultureStartsWith, indexOf WAPCultureIndexOf) (bool, error) {
	if extension == nil {
		return true, nil
	}
	value, err := TrimWAPVersionAuto(extension)
	if err != nil {
		return false, err
	}
	if lower == nil {
		return false, fmt.Errorf("%w: dangerous extension Lower", ErrWAPAlbumUploadPending)
	}
	value, err = lower(value)
	if err != nil {
		return false, err
	}
	if value != nil && len(value) == 0 {
		return true, nil
	}
	if value == nil {
		return false, legacy.ErrCLRNullString
	}
	if startsWith == nil {
		return false, fmt.Errorf("%w: dangerous extension StartsWith", ErrWAPAlbumUploadPending)
	}
	dotted, err := startsWith(value, legacy.TextFromString("."))
	if err != nil {
		return false, err
	}
	if !dotted {
		value = append(legacy.TextFromString("."), value...)
	}
	if indexOf == nil {
		return false, fmt.Errorf("%w: dangerous extension IndexOf", ErrWAPAlbumUploadPending)
	}
	needle := append(legacy.TextFromString("|"), value...)
	needle = append(needle, '|')
	index, err := indexOf(legacy.TextFromString(wapAlbumDangerousExtensions), needle)
	return index >= 0, err
}

func wapAlbumUploadTrimDots(value legacy.Text) legacy.Text {
	for len(value) > 0 && value[0] == '.' {
		value = value[1:]
	}
	return value
}

// Only the WapTool method body; even its null/empty fast path needs caller Ensure.
func WAPAlbumUploadExtensionListed(list, extension legacy.Text, lower func(legacy.Text) (legacy.Text, error)) (bool, error) {
	if len(extension) == 0 {
		return false, nil
	}
	value, err := TrimWAPVersionAuto(extension)
	if err != nil {
		return false, err
	}
	if lower == nil {
		return false, fmt.Errorf("%w: listed extension Lower", ErrWAPAlbumUploadPending)
	}
	value, err = lower(wapAlbumUploadTrimDots(value))
	if err != nil {
		return false, err
	}
	if list == nil {
		list = legacy.TextFromString("")
	}
	list, err = lower(list)
	if err != nil {
		return false, err
	}
	if list == nil {
		return false, legacy.ErrCLRNullString
	}
	start := 0
	for index := 0; index <= len(list); index++ {
		if index != len(list) && list[index] != '|' && list[index] != ',' && list[index] != ';' && list[index] != ' ' {
			continue
		}
		token, err := TrimWAPVersionAuto(list[start:index])
		if err != nil {
			return false, err
		}
		token = wapAlbumUploadTrimDots(token)
		if value != nil && slices.Equal(token, value) {
			return true, nil
		}
		start = index + 1
	}
	return false, nil
}
