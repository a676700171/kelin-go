package licensing

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/idna"
)

const SelfPrefix = "KELIN-SELF-V1."
const selfProduct = "kelin-go"
const maxIssuedLicenses = 10000
const maxAuthoritySize = 32 << 20

var domainLabel = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)
var requestIDPattern = regexp.MustCompile(`^[a-f0-9]{32}$`)
var featurePattern = regexp.MustCompile(`^[a-z0-9_]{1,32}$`)

var (
	ErrSelfInput     = errors.New("invalid self-owned license fields")
	ErrSelfSignature = errors.New("untrusted or modified self-owned license")
	ErrSelfBinding   = errors.New("self-owned license domain or site does not match")
	ErrSelfExpired   = errors.New("self-owned license has expired or is not yet valid")
	ErrSelfRevoked   = errors.New("self-owned license was revoked")
	ErrSelfUnknown   = errors.New("self-owned license record not found")
	ErrSelfReplay    = errors.New("issuance form already used with different fields")
)

type SelfClaims struct {
	Product   string   `json:"product"`
	Issuer    string   `json:"issuer"`
	ID        string   `json:"id"`
	Domain    string   `json:"domain"`
	SiteID    int64    `json:"site_id"`
	Version   string   `json:"version"`
	Features  []string `json:"features"`
	IssuedAt  int64    `json:"issued_at"`
	ExpiresAt int64    `json:"expires_at"`
}

func (c SelfClaims) HasFeature(feature string) bool {
	for _, f := range c.Features {
		if f == feature {
			return true
		}
	}
	return false
}

type IssueInput struct {
	Domain          string
	SiteID          int64
	Version         string
	Features        []string
	ExpiresAt       int64
	Note, RequestID string
}

type IssuedRecord struct {
	Code      string `json:"code"`
	Note      string `json:"note"`
	RequestID string `json:"request_id"`
	RevokedAt int64  `json:"revoked_at"`
}

type authorityState struct {
	Schema     int            `json:"schema"`
	PublicKey  string         `json:"public_key"`
	Seed       string         `json:"private_seed,omitempty"`
	Records    []IssuedRecord `json:"records"`
	ActiveCode string         `json:"active_code"`
}

// Authority is independent from the original vendor key, format and schema.
// Recipient deployments configure only this issuer's trusted public key.
type Authority struct {
	mu       sync.RWMutex
	path     string
	canIssue bool
	public   ed25519.PublicKey
	private  ed25519.PrivateKey
	state    authorityState
}

func OpenAuthority(path, trustedPublicKey string, canIssue bool) (*Authority, error) {
	a := &Authority{path: path, canIssue: canIssue, state: authorityState{Schema: 1}}
	if path == "" && canIssue {
		return nil, ErrReadOnly
	}
	f, err := os.Open(path)
	if err == nil {
		defer f.Close()
		info, statErr := f.Stat()
		if statErr != nil || info.Size() > maxAuthoritySize {
			return nil, errors.New("self-license configuration is too large or unreadable")
		}
		if err := decodeStrict(io.LimitReader(f, maxAuthoritySize), &a.state); err != nil {
			return nil, errors.New("invalid self-license configuration")
		}
	} else if path != "" && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("open self-license configuration: %w", err)
	} else {
		if trustedPublicKey != "" {
			a.state.PublicKey = trustedPublicKey
		}
		if canIssue {
			if trustedPublicKey != "" {
				return nil, errors.New("issuer private key is missing; refusing to replace the trusted public key")
			}
			public, private, err := ed25519.GenerateKey(rand.Reader)
			if err != nil {
				return nil, err
			}
			a.state.PublicKey = base64.StdEncoding.EncodeToString(public)
			a.state.Seed = base64.StdEncoding.EncodeToString(private.Seed())
			// Exclusive creation prevents two server processes replacing a key.
			data, err := json.MarshalIndent(a.state, "", "  ")
			if err != nil {
				return nil, err
			}
			out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
			if err != nil {
				return nil, fmt.Errorf("create self-license issuer: %w", err)
			}
			_, err = out.Write(append(data, '\n'))
			if err == nil {
				err = out.Sync()
			}
			closeErr := out.Close()
			if err == nil {
				err = closeErr
			}
			if err != nil {
				return nil, errors.New("self-license issuer write failed; preserve the file for recovery")
			}
		}
	}
	if a.state.Schema != 1 || len(a.state.Records) > maxIssuedLicenses {
		return nil, errors.New("unsupported self-license configuration")
	}
	if a.state.PublicKey != "" {
		key, err := base64.StdEncoding.DecodeString(a.state.PublicKey)
		if err != nil || len(key) != ed25519.PublicKeySize {
			return nil, ErrSelfSignature
		}
		a.public = ed25519.PublicKey(key)
	}
	if trustedPublicKey != "" && a.state.PublicKey != trustedPublicKey {
		return nil, ErrSelfSignature
	}
	if a.state.Seed != "" {
		seed, err := base64.StdEncoding.DecodeString(a.state.Seed)
		if err != nil || len(seed) != ed25519.SeedSize {
			return nil, ErrSelfSignature
		}
		a.private = ed25519.NewKeyFromSeed(seed)
		if !a.private.Public().(ed25519.PublicKey).Equal(a.public) {
			return nil, ErrSelfSignature
		}
	}
	if canIssue && len(a.private) == 0 {
		return nil, errors.New("self-license issuer key is unavailable")
	}
	seen := make(map[string]bool)
	requests := make(map[string]bool)
	for _, record := range a.state.Records {
		claims, err := a.decode(record.Code)
		if err != nil || seen[claims.ID] || requests[record.RequestID] || !requestIDPattern.MatchString(record.RequestID) || len(record.Note) > 400 || record.RevokedAt < 0 {
			return nil, errors.New("invalid self-license issuance records")
		}
		seen[claims.ID], requests[record.RequestID] = true, true
	}
	if a.state.ActiveCode != "" {
		if _, err := a.decode(a.state.ActiveCode); err != nil {
			return nil, err
		}
	}
	return a, nil
}

func (a *Authority) KeyInfo() (string, string, bool) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.keyID(), a.state.PublicKey, a.canIssue && len(a.private) != 0
}

func (a *Authority) keyID() string {
	h := sha256.Sum256(a.public)
	return hex.EncodeToString(h[:])[:16]
}

func NormalizeDomain(domain string) (string, error) {
	domain = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(domain)), ".")
	if ip := net.ParseIP(domain); ip != nil {
		return ip.String(), nil
	}
	if domain == "" || strings.ContainsAny(domain, ":/\\?#@* \t\r\n") {
		return "", ErrSelfInput
	}
	domain, err := idna.Lookup.ToASCII(domain)
	if err != nil || len(domain) > 253 {
		return "", ErrSelfInput
	}
	for _, label := range strings.Split(domain, ".") {
		if !domainLabel.MatchString(label) {
			return "", ErrSelfInput
		}
	}
	return domain, nil
}

// HostDomain uses the actual HTTP host, not forwarding headers or form input.
// Validation/canonicalization remains in NormalizeDomain and the signed check.
func HostDomain(host string) string {
	if strings.ContainsAny(host, "/\\?#@") {
		return host
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return strings.Trim(host, "[]")
}

func normalizeIssue(input IssueInput, now time.Time) (IssueInput, error) {
	domain, err := NormalizeDomain(input.Domain)
	if err != nil {
		return input, err
	}
	input.Domain = domain
	switch input.Version {
	case "0", "1", "2", "3":
	default:
		return input, ErrSelfInput
	}
	if input.SiteID <= 0 || now.Unix() < 1 || len(input.Note) > 400 || !requestIDPattern.MatchString(input.RequestID) {
		return input, ErrSelfInput
	}
	if input.ExpiresAt != 0 && input.ExpiresAt <= now.Unix() {
		return input, ErrSelfInput
	}
	if len(input.Features) > 32 {
		return input, ErrSelfInput
	}
	features := make(map[string]bool)
	for _, f := range input.Features {
		f = strings.ToLower(strings.TrimSpace(f))
		if !featurePattern.MatchString(f) {
			return input, ErrSelfInput
		}
		features[f] = true
	}
	input.Features = make([]string, 0, len(features))
	for f := range features {
		input.Features = append(input.Features, f)
	}
	sort.Strings(input.Features)
	return input, nil
}

func (a *Authority) Issue(input IssueInput, now time.Time) (SelfClaims, string, error) {
	input, err := normalizeIssue(input, now)
	if err != nil {
		return SelfClaims{}, "", err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.canIssue || len(a.private) == 0 {
		return SelfClaims{}, "", ErrReadOnly
	}
	for _, record := range a.state.Records {
		if record.RequestID != input.RequestID {
			continue
		}
		claims, err := a.decode(record.Code)
		if err != nil {
			return SelfClaims{}, "", err
		}
		if claims.Domain != input.Domain || claims.SiteID != input.SiteID || claims.Version != input.Version || claims.ExpiresAt != input.ExpiresAt || strings.Join(claims.Features, ",") != strings.Join(input.Features, ",") || record.Note != input.Note {
			return SelfClaims{}, "", ErrSelfReplay
		}
		return claims, record.Code, nil
	}
	if len(a.state.Records) >= maxIssuedLicenses {
		return SelfClaims{}, "", errors.New("self-license issuance limit reached")
	}
	var id [12]byte
	if _, err := rand.Read(id[:]); err != nil {
		return SelfClaims{}, "", err
	}
	claims := SelfClaims{Product: selfProduct, Issuer: a.keyID(), ID: hex.EncodeToString(id[:]), Domain: input.Domain, SiteID: input.SiteID, Version: input.Version, Features: input.Features, IssuedAt: now.Unix(), ExpiresAt: input.ExpiresAt}
	payload, err := json.Marshal(claims)
	if err != nil {
		return SelfClaims{}, "", err
	}
	encoded := base64.RawURLEncoding.EncodeToString(payload)
	code := SelfPrefix + encoded + "." + base64.RawURLEncoding.EncodeToString(ed25519.Sign(a.private, []byte(SelfPrefix+encoded)))
	next := a.state
	next.Records = append(append([]IssuedRecord{}, a.state.Records...), IssuedRecord{Code: code, Note: input.Note, RequestID: input.RequestID})
	if err := a.commit(next); err != nil {
		return SelfClaims{}, "", err
	}
	return claims, code, nil
}

func (a *Authority) decode(code string) (SelfClaims, error) {
	var claims SelfClaims
	if len(code) > 8192 || !strings.HasPrefix(code, SelfPrefix) || len(a.public) != ed25519.PublicKeySize {
		return claims, ErrSelfSignature
	}
	parts := strings.Split(strings.TrimPrefix(code, SelfPrefix), ".")
	if len(parts) != 2 {
		return claims, ErrSelfSignature
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || !ed25519.Verify(a.public, []byte(SelfPrefix+parts[0]), signature) {
		return claims, ErrSelfSignature
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil || decodeStrict(strings.NewReader(string(payload)), &claims) != nil {
		return claims, ErrSelfSignature
	}
	if claims.Product != selfProduct || claims.Issuer != a.keyID() || !regexp.MustCompile(`^[a-f0-9]{24}$`).MatchString(claims.ID) || claims.IssuedAt < 1 || claims.ExpiresAt < 0 {
		return claims, ErrSelfSignature
	}
	validated, err := normalizeIssue(IssueInput{Domain: claims.Domain, SiteID: claims.SiteID, Version: claims.Version, Features: claims.Features, ExpiresAt: claims.ExpiresAt, RequestID: strings.Repeat("0", 32)}, time.Unix(claims.IssuedAt, 0))
	if err != nil || validated.Domain != claims.Domain || strings.Join(validated.Features, ",") != strings.Join(claims.Features, ",") {
		return claims, ErrSelfSignature
	}
	return claims, nil
}

func (a *Authority) check(code, domain string, siteID int64, now time.Time) (SelfClaims, error) {
	claims, err := a.decode(code)
	if err != nil {
		return claims, err
	}
	normalized, err := NormalizeDomain(domain)
	if err != nil || claims.Domain != normalized || claims.SiteID != siteID {
		return claims, ErrSelfBinding
	}
	if now.Unix() < claims.IssuedAt || (claims.ExpiresAt != 0 && now.Unix() >= claims.ExpiresAt) {
		return claims, ErrSelfExpired
	}
	found := false
	for _, record := range a.state.Records {
		if record.Code != code {
			continue
		}
		found = true
		if record.RevokedAt != 0 {
			return claims, ErrSelfRevoked
		}
		break
	}
	if a.canIssue && !found {
		return claims, ErrSelfUnknown
	}
	return claims, nil
}

func (a *Authority) Check(code, domain string, siteID int64, now time.Time) (SelfClaims, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.check(strings.TrimSpace(code), domain, siteID, now)
}

func (a *Authority) Activate(code, domain string, siteID int64, now time.Time) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	code = strings.TrimSpace(code)
	if _, err := a.check(code, domain, siteID, now); err != nil {
		return err
	}
	next := a.state
	next.ActiveCode = code
	return a.commit(next)
}

func (a *Authority) Active(domain string, siteID int64, now time.Time) (SelfClaims, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.state.ActiveCode == "" {
		return SelfClaims{}, ErrSelfUnknown
	}
	return a.check(a.state.ActiveCode, domain, siteID, now)
}

// ActiveDeployment selects the signed deployment before PageWap normalizes
// the requested site. It does not authorize an arbitrary requested site:
// subsequent page checks must still use Active with the final page SiteID.
func (a *Authority) ActiveDeployment(domain string, now time.Time) (SelfClaims, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.state.ActiveCode == "" {
		return SelfClaims{}, ErrSelfUnknown
	}
	claims, err := a.decode(a.state.ActiveCode)
	if err != nil {
		return SelfClaims{}, err
	}
	return a.check(a.state.ActiveCode, domain, claims.SiteID, now)
}

func (a *Authority) Deactivate() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	next := a.state
	next.ActiveCode = ""
	return a.commit(next)
}

func (a *Authority) Revoke(id string, now time.Time) error {
	if now.Unix() < 1 {
		return ErrSelfInput
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.canIssue {
		return ErrReadOnly
	}
	next := a.state
	next.Records = append([]IssuedRecord{}, a.state.Records...)
	for i, record := range next.Records {
		claims, err := a.decode(record.Code)
		if err != nil || claims.ID != id {
			continue
		}
		if record.RevokedAt != 0 {
			return nil
		}
		next.Records[i].RevokedAt = now.Unix()
		return a.commit(next)
	}
	return ErrSelfUnknown
}

type SelfRecordView struct {
	Claims             SelfClaims
	Code, Note, Status string
}

func (a *Authority) Records(now time.Time, offset, limit int) ([]SelfRecordView, int) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	total := len(a.state.Records)
	offset = max(0, min(offset, total))
	limit = max(0, min(limit, 100))
	views := make([]SelfRecordView, 0, limit)
	for i := total - 1 - offset; i >= max(0, total-offset-limit); i-- {
		record := a.state.Records[i]
		claims, err := a.decode(record.Code)
		if err != nil {
			continue
		}
		status := "有效"
		if record.RevokedAt != 0 {
			status = "已撤销"
		} else if now.Unix() < claims.IssuedAt {
			status = "尚未生效"
		} else if claims.ExpiresAt != 0 && now.Unix() >= claims.ExpiresAt {
			status = "已到期"
		}
		views = append(views, SelfRecordView{Claims: claims, Code: record.Code, Note: record.Note, Status: status})
	}
	return views, total
}

func (a *Authority) commit(next authorityState) error {
	if a.path == "" {
		return ErrReadOnly
	}
	data, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	if len(data)+1 > maxAuthoritySize {
		return errors.New("self-license configuration size limit reached")
	}
	if err = atomicLicenseFile(a.path, data); err != nil {
		return err
	}
	a.state = next
	return nil
}

func decodeStrict(r io.Reader, target any) error {
	d := json.NewDecoder(r)
	d.DisallowUnknownFields()
	if err := d.Decode(target); err != nil {
		return err
	}
	var extra any
	if !errors.Is(d.Decode(&extra), io.EOF) {
		return errors.New("unexpected JSON trailer")
	}
	return nil
}
