package auth

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"kelin-go/internal/legacy"
)

var ErrNativeLicenseGenerationDependency = errors.New("original native license generation provider unavailable")

type NativeLicenseGenerationInput struct {
	Domain, MachineCode, LicenseID, Password legacy.Text
	VersionID                                string
}

type NativeLicenseGenerationProvider interface {
	LicenseGenerationConfigured(context.Context) error
	CheckLicensePassword(context.Context, bool, legacy.Text) (bool, error)
	SignLicenseMachine(context.Context, legacy.Text) ([]byte, error)
	EncryptLicenseContent(context.Context, legacy.Text) ([]byte, error)
}

type NativeLicenseGenerationJournal interface {
	ReadLicenseGenerationCount(context.Context) int32
	AppendLicenseGenerationLog(context.Context, string) error
	IncrementLicenseGenerationCount(context.Context) (int32, error)
}

type NativeLicenseGenerationSession struct {
	Generated     func() (bool, error)
	MarkGenerated func() error
}

type NativeLicenseGenerationMetadata struct {
	IP, UserAgent    string
	UserAgentMissing bool
	Session          NativeLicenseGenerationSession
}

type NativeLicenseGenerationResult struct {
	Domain, MachineCode, VersionID, LicenseID, License string
	Message, Outcome                                   string
	Count                                              int32
	SessionAccessed                                    bool
	SignatureExecuted, SignatureSucceeded              bool
	EncryptionExecuted, EncryptionSucceeded            bool
}

type NativeLicenseGenerationService struct {
	Provider NativeLicenseGenerationProvider
	Journal  NativeLicenseGenerationJournal
	Now      func() time.Time
}

func NativeLicenseVersionName(version string) string {
	switch version {
	case "0":
		return "\u4f01\u4e1a\u7248"
	case "1":
		return "\u6807\u51c6\u7248"
	case "3":
		return "DIV\u7248"
	case "5":
		return "\u6e90\u7801\u7248"
	default:
		return "\u672a\u77e5\u7248"
	}
}

func NativeLicenseDefaultID(version string) string {
	if version == "0" {
		return "10581"
	}
	return "10487"
}

func NativeLicenseModuleList(version string) string {
	switch version {
	case "0", "5":
		return "art|bbs|pic|dow|rin|vid|wml|sho|gue|cha|lin|adl|pai|air|hot|gon|rol"
	case "1":
		return "art|bbs|pic|dow|rin|vid|wml|sho|gue|cha|lin|adl"
	default:
		return "art|bbs|dow|wml|gue|lin"
	}
}

func NativeLicenseDESContent(domain legacy.Text, version string, id legacy.Text) legacy.Text {
	if len(id) == 0 {
		id = legacy.TextFromString(NativeLicenseDefaultID(version))
	}
	sites := "1000"
	if version == "0" {
		sites = "0"
	}
	content := append(legacy.Text{}, id...)
	content = append(content, legacy.TextFromString("|"+version+"|"+sites+"|")...)
	content = append(content, domain...)
	return append(content, legacy.TextFromString("|"+NativeLicenseModuleList(version))...)
}

// Regex \d in the original operates on CLR chars, not supplementary runes.
func nativeLicenseIDDigits(value legacy.Text) bool {
	for _, unit := range value {
		if !unicode.Is(unicode.Nd, rune(unit)) {
			return false
		}
	}
	return len(value) != 0
}

func (s NativeLicenseGenerationService) Generate(ctx context.Context, input NativeLicenseGenerationInput, metadata NativeLicenseGenerationMetadata) (result NativeLicenseGenerationResult, err error) {
	if ctx == nil || s.Journal == nil || s.Now == nil {
		return result, ErrNativeLicenseGenerationDependency
	}
	domain, machine, id, password := input.Domain.Trim(), input.MachineCode.Trim(), input.LicenseID.Trim(), input.Password.Trim()
	result = NativeLicenseGenerationResult{Domain: domain.String(), MachineCode: machine.String(), VersionID: input.VersionID, LicenseID: id.String(), Count: s.Journal.ReadLicenseGenerationCount(ctx)}
	message := func(outcome, text string) (NativeLicenseGenerationResult, error) {
		result.Outcome, result.Message = outcome, text
		return result, nil
	}
	if len(domain) == 0 {
		return message("WARNING", "\u8bf7\u8f93\u5165\u57df\u540d\uff01")
	}
	if len(machine) == 0 {
		return message("WARNING", "\u8bf7\u8f93\u5165\u673a\u5668\u7801\uff01")
	}
	if len(id) != 0 && !nativeLicenseIDDigits(id) {
		return message("WARNING", "\u6388\u6743ID\u5fc5\u987b\u662f\u6570\u5b57\uff01")
	}
	if len(password) == 0 {
		return message("WARNING", "\u8bf7\u8f93\u5165\u5bf9\u5e94\u7248\u672c\u7684\u6388\u6743\u5bc6\u7801\uff01")
	}
	if s.Provider == nil {
		return result, ErrNativeLicenseGenerationDependency
	}
	if err := s.Provider.LicenseGenerationConfigured(ctx); err != nil {
		return result, err
	}
	approved, err := s.Provider.CheckLicensePassword(ctx, input.VersionID == "3", password)
	if err != nil {
		return result, err
	}
	if !approved {
		if input.VersionID == "3" {
			return message("ERROR", "DIV\u7248\u6388\u6743\u5bc6\u7801\u9519\u8bef\uff01")
		}
		return message("ERROR", "\u9ad8\u7ea7\u7248\u672c\uff08\u4f01\u4e1a/\u6807\u51c6/\u6e90\u7801\u7248\uff09\u6388\u6743\u5bc6\u7801\u9519\u8bef\uff01")
	}
	if len(id) == 0 {
		id = legacy.TextFromString(NativeLicenseDefaultID(input.VersionID))
		result.LicenseID = id.String()
	}
	result.SignatureExecuted = true
	signature, signErr := s.Provider.SignLicenseMachine(ctx, machine)
	if signErr != nil || len(signature) == 0 {
		result.License = "RSA\u7b7e\u540d\u751f\u6210\u5931\u8d25"
	} else {
		result.SignatureSucceeded = true
		result.EncryptionExecuted = true
		ciphertext, encryptionErr := s.Provider.EncryptLicenseContent(ctx, NativeLicenseDESContent(domain, input.VersionID, id))
		desText := base64.StdEncoding.EncodeToString(ciphertext)
		if encryptionErr != nil {
			desText = "\u52a0\u5bc6\u9519\u8bef: " + encryptionErr.Error()
		} else {
			result.EncryptionSucceeded = len(ciphertext) != 0
		}
		result.License = strings.TrimRight(base64.StdEncoding.EncodeToString(signature), "=") + "=" + desText
	}
	result.Outcome = "GENERATED"
	ip, browser := metadata.IP, metadata.UserAgent
	if ip == "" {
		ip = "\u672a\u77e5IP"
	}
	if metadata.UserAgentMissing {
		browser = "\u672a\u77e5\u6d4f\u89c8\u5668"
	}
	entry := fmt.Sprintf("\u65f6\u95f4: %s\nIP\u5730\u5740: %s\n\u6d4f\u89c8\u5668: %s\n\u57df\u540d: %s\n\u673a\u5668\u7801: %s\n\u7248\u672c: %s\n\u6388\u6743ID: %s\n------------------------\n", s.Now().Format("2006-01-02 15:04:05"), ip, browser, result.Domain, result.MachineCode, result.VersionID, result.LicenseID)
	// As in LogOperation, count is reached only after a successful log append.
	if s.Journal.AppendLicenseGenerationLog(ctx, entry) == nil && metadata.Session.Generated != nil && metadata.Session.MarkGenerated != nil {
		result.SessionAccessed = true
		generated, readErr := metadata.Session.Generated()
		if readErr == nil && !generated {
			if _, writeErr := s.Journal.IncrementLicenseGenerationCount(ctx); writeErr == nil {
				_ = metadata.Session.MarkGenerated()
			}
		}
	}
	result.Count = s.Journal.ReadLicenseGenerationCount(ctx)
	return result, nil
}
