package httpapp

import (
	"encoding/base64"
	"encoding/binary"
	"errors"

	"kelin-go/internal/legacy"
)

type linkDesktopObjectFormatterPage struct {
	Page               *linkDesktopPagePersisterPage
	Keys               *linkDesktopMachineKey
	ContainsEncrypted  func() (bool, error)
	RequiresEncryption func() (bool, error)
	EnableMAC          func() (bool, error)
	ClientIdentifier   func() (uint32, error)
	ViewStateUserKey   func() (legacy.Text, error)
}

type linkDesktopObjectStringFormatter struct {
	Page   *linkDesktopObjectFormatterPage
	Keys   *linkDesktopMachineKey
	MacKey []byte
}

type linkDesktopObjectFormatterViewStateError struct {
	PersistedState legacy.Text
	MACValidation  bool
}

func (*linkDesktopObjectFormatterViewStateError) Error() string {
	return "ViewStateException: MAC validation failed"
}
func (*linkDesktopObjectFormatterViewStateError) isLinkDesktopViewStateException() {}

// Preserve the observed exception type/inner graph, not the localized ASPX
// error HTML or UseLastUnhandledErrorFormatter, which remain separate work.
type linkDesktopObjectFormatterMACError struct {
	Inner *linkDesktopObjectFormatterViewStateError
}

func (*linkDesktopObjectFormatterMACError) Error() string {
	return "HttpException: ViewState MAC validation failed"
}
func (e *linkDesktopObjectFormatterMACError) Unwrap() error { return e.Inner }

func bindLinkDesktopPageObjectFormatter(page *linkDesktopPagePersisterPage, policy *linkDesktopObjectFormatterPage) error {
	if page == nil || policy == nil || policy.Page != page || policy.Keys == nil || page.CreateFormatter != nil {
		return linkDesktopStateObjectPending("Page ObjectStateFormatter owner/config/factory mismatch")
	}
	page.CreateFormatter = func() (*linkDesktopPersisterFormatter, error) {
		formatter := &linkDesktopObjectStringFormatter{Page: policy, Keys: policy.Keys}
		return &linkDesktopPersisterFormatter{Serialize: formatter.serialize, Deserialize: formatter.deserialize}, nil
	}
	return nil
}

func (f *linkDesktopObjectStringFormatter) macKeyModifier() ([]byte, error) {
	if f.MacKey != nil {
		return f.MacKey, nil
	}
	if f.Page == nil {
		return nil, nil
	}
	if f.Page.ClientIdentifier == nil || f.Page.ViewStateUserKey == nil {
		return nil, linkDesktopStateObjectPending("Page client state identifier/UserKey")
	}
	identifier, err := f.Page.ClientIdentifier()
	if err != nil {
		return nil, err
	}
	text, err := f.Page.ViewStateUserKey()
	if err != nil {
		return nil, err
	}
	f.MacKey = make([]byte, 4+2*len(text))
	// CLR Encoding.Unicode uses replacement fallback for lone surrogates.
	for i, unit := range text {
		if unit >= 0xd800 && unit <= 0xdbff {
			if i+1 == len(text) || text[i+1] < 0xdc00 || text[i+1] > 0xdfff {
				unit = 0xfffd
			}
		} else if unit >= 0xdc00 && unit <= 0xdfff && (i == 0 || text[i-1] < 0xd800 || text[i-1] > 0xdbff) {
			unit = 0xfffd
		}
		binary.LittleEndian.PutUint16(f.MacKey[4+2*i:], unit)
	}
	binary.LittleEndian.PutUint32(f.MacKey, identifier)
	return f.MacKey, nil
}

func linkDesktopObjectFormatterFlag(getter func() (bool, error), name string) (bool, error) {
	if getter == nil {
		return false, linkDesktopStateObjectPending(name)
	}
	return getter()
}

func (f *linkDesktopObjectStringFormatter) serialize(value any) (legacy.Text, error) {
	data, err := encodeLinkDesktopStateObject(value)
	if err != nil {
		return nil, err
	}
	count := len(data)
	if f.Page != nil {
		encrypt, err := linkDesktopObjectFormatterFlag(f.Page.RequiresEncryption, "Page.RequiresViewStateEncryptionInternal")
		if err != nil {
			return nil, err
		}
		if encrypt {
			if f.Keys == nil {
				return nil, linkDesktopStateObjectPending("ObjectStateFormatter resolved machine keys")
			}
			modifier, err := f.macKeyModifier()
			if err != nil {
				return nil, err
			}
			data, err = f.Keys.crypt(true, data, modifier, 0, count, 1, false, !f.Keys.LegacyEncryption)
			if err != nil {
				return nil, err
			}
			return legacy.TextFromString(base64.StdEncoding.EncodeToString(data)), nil
		}
	}
	mac := f.MacKey != nil
	if f.Page != nil {
		var err error
		mac, err = linkDesktopObjectFormatterFlag(f.Page.EnableMAC, "Page.EnableViewStateMac")
		if err != nil {
			return nil, err
		}
		mac = mac || f.MacKey != nil
	}
	if mac {
		modifier, err := f.macKeyModifier()
		if err != nil {
			return nil, err
		}
		data, err = f.Keys.encoded(data, modifier, 0, &count)
		if err != nil {
			return nil, err
		}
	}
	return legacy.TextFromString(base64.StdEncoding.EncodeToString(data[:count])), nil
}

func linkDesktopCLRBase64(text legacy.Text) ([]byte, error) {
	if text == nil {
		return nil, linkDesktopStateFailure("ArgumentNullException", "Convert.FromBase64String")
	}
	clean := make([]byte, 0, len(text))
	for _, unit := range text {
		switch unit {
		case ' ', '\t', '\r', '\n':
			continue
		}
		if unit > 127 {
			return nil, linkDesktopStateFailure("FormatException", "Convert.FromBase64String")
		}
		clean = append(clean, byte(unit))
	}
	data, err := base64.StdEncoding.DecodeString(string(clean))
	if err != nil {
		return nil, linkDesktopStateFailure("FormatException", "Convert.FromBase64String")
	}
	return data, nil
}

func (f *linkDesktopObjectStringFormatter) deserialize(text legacy.Text) (any, error) {
	if len(text) == 0 {
		return nil, linkDesktopStateFailure("ArgumentNullException", "serializedState")
	}
	data, err := linkDesktopCLRBase64(text)
	if err != nil {
		return nil, err
	}
	count := len(data)
	err = func() error {
		if f.Page != nil {
			encrypted, err := linkDesktopObjectFormatterFlag(f.Page.ContainsEncrypted, "Page.ContainsEncryptedViewState")
			if err != nil {
				return err
			}
			if encrypted {
				if f.Keys == nil {
					return linkDesktopStateObjectPending("ObjectStateFormatter resolved machine keys")
				}
				modifier, err := f.macKeyModifier()
				if err != nil {
					return err
				}
				data, err = f.Keys.crypt(false, data, modifier, 0, count, 1, false, !f.Keys.LegacyEncryption)
				count = len(data)
				return err
			}
		}
		mac := f.MacKey != nil
		if f.Page != nil {
			var err error
			mac, err = linkDesktopObjectFormatterFlag(f.Page.EnableMAC, "Page.EnableViewStateMac")
			if err != nil {
				return err
			}
			mac = mac || f.MacKey != nil
		}
		if mac {
			modifier, err := f.macKeyModifier()
			if err != nil {
				return err
			}
			data, err = f.Keys.decoded(data, modifier, 0, count, &count)
			return err
		}
		return nil
	}()
	if err != nil {
		if errors.Is(err, errLinkDesktopStateObjectPending) {
			return nil, err
		}
		return nil, &linkDesktopObjectFormatterMACError{Inner: &linkDesktopObjectFormatterViewStateError{PersistedState: append(legacy.Text(nil), text...), MACValidation: true}}
	}
	// Only verified payload bytes reach the object parser. Extra authenticated
	// stream bytes are allowed by the original Deserialize(Stream) method.
	value, _, err := decodeLinkDesktopStateObject(data[:count])
	return value, err
}
