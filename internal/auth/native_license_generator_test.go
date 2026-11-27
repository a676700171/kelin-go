package auth

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

type nativeLicenseTestProvider struct {
	configuredErr, signErr, desErr error
	approved                       bool
	checks, signs, encryptions     int
	div                            bool
	password, machine, content     legacy.Text
}

func (p *nativeLicenseTestProvider) LicenseGenerationConfigured(context.Context) error {
	return p.configuredErr
}
func (p *nativeLicenseTestProvider) CheckLicensePassword(_ context.Context, div bool, value legacy.Text) (bool, error) {
	p.checks++
	p.div, p.password = div, append(legacy.Text{}, value...)
	return p.approved, nil
}
func (p *nativeLicenseTestProvider) SignLicenseMachine(_ context.Context, value legacy.Text) ([]byte, error) {
	p.signs++
	p.machine = append(legacy.Text{}, value...)
	return []byte{1, 2, 3, 4}, p.signErr
}
func (p *nativeLicenseTestProvider) EncryptLicenseContent(_ context.Context, value legacy.Text) ([]byte, error) {
	p.encryptions++
	p.content = append(legacy.Text{}, value...)
	return []byte{5, 6, 7, 8, 9, 10, 11, 12}, p.desErr
}

type nativeLicenseTestJournal struct {
	count               int32
	entries             []string
	appendErr, countErr error
	increments          int
}

func (j *nativeLicenseTestJournal) ReadLicenseGenerationCount(context.Context) int32 { return j.count }
func (j *nativeLicenseTestJournal) AppendLicenseGenerationLog(_ context.Context, entry string) error {
	j.entries = append(j.entries, entry)
	return j.appendErr
}
func (j *nativeLicenseTestJournal) IncrementLicenseGenerationCount(context.Context) (int32, error) {
	j.increments++
	if j.countErr != nil {
		return 0, j.countErr
	}
	j.count++
	return j.count, nil
}
func nativeLicenseTestInput() NativeLicenseGenerationInput {
	return NativeLicenseGenerationInput{Domain: legacy.TextFromString("  sample.test  "), MachineCode: legacy.TextFromString(" MACHINE "), VersionID: "3", Password: legacy.TextFromString(" TEST-ONLY-PASSWORD ")}
}
func nativeLicenseTestService(p *nativeLicenseTestProvider, j *nativeLicenseTestJournal) NativeLicenseGenerationService {
	return NativeLicenseGenerationService{Provider: p, Journal: j, Now: func() time.Time { return time.Date(2026, 11, 19, 2, 3, 4, 0, time.FixedZone("test", 8*3600)) }}
}
func nativeLicenseTestSession(generated *bool) NativeLicenseGenerationSession {
	return NativeLicenseGenerationSession{Generated: func() (bool, error) { return *generated, nil }, MarkGenerated: func() error { *generated = true; return nil }}
}

func TestNativeLicenseValidationOrderAndVersionPasswordRouting(t *testing.T) {
	for _, item := range []struct {
		change  func(*NativeLicenseGenerationInput)
		message string
	}{
		{func(in *NativeLicenseGenerationInput) { in.Domain = nil; in.MachineCode = nil }, "\u8bf7\u8f93\u5165\u57df\u540d\uff01"},
		{func(in *NativeLicenseGenerationInput) {
			in.MachineCode = nil
			in.LicenseID = legacy.TextFromString("bad")
		}, "\u8bf7\u8f93\u5165\u673a\u5668\u7801\uff01"},
		{func(in *NativeLicenseGenerationInput) { in.LicenseID = legacy.TextFromString("-1"); in.Password = nil }, "\u6388\u6743ID\u5fc5\u987b\u662f\u6570\u5b57\uff01"},
		{func(in *NativeLicenseGenerationInput) { in.Password = nil }, "\u8bf7\u8f93\u5165\u5bf9\u5e94\u7248\u672c\u7684\u6388\u6743\u5bc6\u7801\uff01"},
	} {
		p, j := &nativeLicenseTestProvider{approved: true}, &nativeLicenseTestJournal{}
		in := nativeLicenseTestInput()
		item.change(&in)
		got, err := nativeLicenseTestService(p, j).Generate(context.Background(), in, NativeLicenseGenerationMetadata{})
		if err != nil || got.Outcome != "WARNING" || got.Message != item.message || p.checks != 0 || p.signs != 0 || len(j.entries) != 0 {
			t.Fatal("original validation order changed", got, err)
		}
	}
	for _, version := range []string{"0", "1", "3", "5"} {
		p, j := &nativeLicenseTestProvider{}, &nativeLicenseTestJournal{}
		in := nativeLicenseTestInput()
		in.VersionID = version
		got, err := nativeLicenseTestService(p, j).Generate(context.Background(), in, NativeLicenseGenerationMetadata{})
		if err != nil || got.Outcome != "ERROR" || p.div != (version == "3") || p.password.String() != "TEST-ONLY-PASSWORD" || p.signs != 0 || j.increments != 0 {
			t.Fatal("password routing/Trim/write gate changed", version, got, err)
		}
	}
}

func TestNativeLicenseOriginalDefaultsModulesAndUnicodeDigits(t *testing.T) {
	for _, version := range []string{"0", "1", "3", "5"} {
		p, j := &nativeLicenseTestProvider{approved: true}, &nativeLicenseTestJournal{}
		in := nativeLicenseTestInput()
		in.VersionID = version
		in.Domain = legacy.TextFromString(" a|b ")
		got, err := nativeLicenseTestService(p, j).Generate(context.Background(), in, NativeLicenseGenerationMetadata{})
		wantSites := "1000"
		if version == "0" {
			wantSites = "0"
		}
		if err != nil || got.Outcome != "GENERATED" || !got.SignatureSucceeded || !got.EncryptionSucceeded || p.content.String() != NativeLicenseDefaultID(version)+"|"+version+"|"+wantSites+"|a|b|"+NativeLicenseModuleList(version) || p.machine.String() != "MACHINE" {
			t.Fatal("original payload or defaults changed", version, got, err)
		}
	}
	for _, id := range []legacy.Text{legacy.TextFromString("001"), legacy.TextFromString("\u0661\u0662"), legacy.TextFromString("\uff11\uff12")} {
		p, j := &nativeLicenseTestProvider{approved: true}, &nativeLicenseTestJournal{}
		in := nativeLicenseTestInput()
		in.LicenseID = id
		got, err := nativeLicenseTestService(p, j).Generate(context.Background(), in, NativeLicenseGenerationMetadata{})
		if err != nil || got.LicenseID != id.String() || got.Outcome != "GENERATED" {
			t.Fatal("original Unicode Nd ID was coerced/rejected", got, err)
		}
	}
	if nativeLicenseIDDigits(legacy.Text{0xd835, 0xdfce}) || nativeLicenseIDDigits(legacy.TextFromString("1|2")) {
		t.Fatal("supplementary/invalid original CLR char digits accepted")
	}
}

func TestNativeLicenseSessionLogCountAndIgnoredJournalFailures(t *testing.T) {
	p, j := &nativeLicenseTestProvider{approved: true}, &nativeLicenseTestJournal{}
	generated := false
	meta := NativeLicenseGenerationMetadata{IP: "127.0.0.1", UserAgentMissing: true, Session: nativeLicenseTestSession(&generated)}
	for range 2 {
		got, err := nativeLicenseTestService(p, j).Generate(context.Background(), nativeLicenseTestInput(), meta)
		if err != nil || got.Count != 1 || !got.SessionAccessed || !generated {
			t.Fatal("same session repeated count", got, err)
		}
	}
	if len(j.entries) != 2 || j.increments != 1 || !strings.Contains(j.entries[0], "2026-11-19 02:03:04\n") || !strings.Contains(j.entries[0], "\u672a\u77e5\u6d4f\u89c8\u5668") || strings.Contains(j.entries[0], "TEST-ONLY-PASSWORD") {
		t.Fatal("original journal entry/effect order changed", j)
	}
	for _, stage := range []string{"append", "count"} {
		p, j := &nativeLicenseTestProvider{approved: true}, &nativeLicenseTestJournal{}
		if stage == "append" {
			j.appendErr = errors.New("test append failure")
		} else {
			j.countErr = errors.New("test count failure")
		}
		generated := false
		got, err := nativeLicenseTestService(p, j).Generate(context.Background(), nativeLicenseTestInput(), NativeLicenseGenerationMetadata{Session: nativeLicenseTestSession(&generated)})
		if err != nil || got.Outcome != "GENERATED" || generated || got.Count != 0 || stage == "append" && got.SessionAccessed {
			t.Fatal("journal failure blocked generation or marked session", stage, got, err)
		}
	}
}

func TestNativeLicenseConfiguredCryptoFailuresKeepOriginalOuterResult(t *testing.T) {
	for _, stage := range []string{"rsa", "des"} {
		p, j := &nativeLicenseTestProvider{approved: true}, &nativeLicenseTestJournal{}
		if stage == "rsa" {
			p.signErr = errors.New("actual test signing failure")
		} else {
			p.desErr = errors.New("actual test encryption failure")
		}
		generated := false
		got, err := nativeLicenseTestService(p, j).Generate(context.Background(), nativeLicenseTestInput(), NativeLicenseGenerationMetadata{Session: nativeLicenseTestSession(&generated)})
		if err != nil || got.Outcome != "GENERATED" || got.Message != "" || !got.SignatureExecuted || got.EncryptionSucceeded || got.Count != 1 || !generated || len(j.entries) != 1 {
			t.Fatal("configured original failure was reclassified or fabricated", stage, got, err)
		}
		if stage == "rsa" && (got.License != "RSA\u7b7e\u540d\u751f\u6210\u5931\u8d25" || got.SignatureSucceeded || got.EncryptionExecuted || p.encryptions != 0) {
			t.Fatal("RSA failure did not retain original short-circuit", got)
		}
		if stage == "des" && (!got.SignatureSucceeded || !got.EncryptionExecuted || !strings.Contains(got.License, "=\u52a0\u5bc6\u9519\u8bef: actual test encryption failure")) {
			t.Fatal("DES error string or proof flags changed", got)
		}
	}
}

func TestNativeLicenseUnconfiguredProviderNeverReportsOuterSuccess(t *testing.T) {
	for _, missing := range []bool{true, false} {
		p, j := &nativeLicenseTestProvider{approved: true, configuredErr: ErrNativeLicenseGenerationDependency}, &nativeLicenseTestJournal{}
		s := nativeLicenseTestService(p, j)
		if missing {
			s.Provider = nil
		}
		got, err := s.Generate(context.Background(), nativeLicenseTestInput(), NativeLicenseGenerationMetadata{})
		if !errors.Is(err, ErrNativeLicenseGenerationDependency) || got.Outcome == "GENERATED" || got.SignatureExecuted || got.EncryptionExecuted || len(j.entries) != 0 || p.checks != 0 || p.signs != 0 {
			t.Fatal("unconfigured dependency became an original executed result", got, err)
		}
	}
}
