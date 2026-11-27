package httpapp

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const nativeWAPLinkModifyPath = "/link/admin_wapmodify.html"

var errWAPLinkModifyNativeDenied = fmt.Errorf("%w: native Link modify request denied", auth.ErrWAPLinkPending)

func nativeWAPLinkModifyNumber(value string, zero bool) bool {
	n, err := strconv.ParseInt(value, 10, 64)
	return err == nil && (n > 0 || zero && n == 0) && strconv.FormatInt(n, 10) == value
}

func nativeWAPLinkModifyHex(value string) bool {
	if len(value) != 64 {
		return false
	}
	for _, c := range value {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// The native HTML password prompt resumes a read, never a captured mutation.
func nativeWAPLinkModifyRequest(method string, values legacy.RequestValues) (bool, error) {
	if method != http.MethodGet && method != http.MethodPost || method == http.MethodGet && len(values.Form) != 0 {
		return false, errWAPLinkModifyNativeDenied
	}
	fields := make(map[string]string)
	seen := make(map[string]bool)
	shares := 0
	for _, collection := range []legacy.Values{values.Query, values.Form} {
		for _, param := range collection {
			name := param.Name.String()
			lower := strings.ToLower(name)
			if seen[lower] {
				return false, errWAPLinkModifyNativeDenied
			}
			seen[lower] = true
			switch name {
			case "siteid", "classid", "id", "page", "sid", "action", "needpassword", "go",
				"book_title", "book_author", "book_pub", "book_content", "redirectURL", "book_img", "book_file", "csrf", "bt":
			default:
				if !strings.HasPrefix(name, "toshare") || len(name) > len("toshare")+32 || len(name) == len("toshare") {
					return false, errWAPLinkModifyNativeDenied
				}
				for _, digit := range name[len("toshare"):] {
					if digit < '0' || digit > '9' {
						return false, errWAPLinkModifyNativeDenied
					}
				}
				shares++
			}
			fields[name] = param.Value.String()
		}
	}
	write := fields["action"] == "gomod"
	if write {
		if method != http.MethodPost || len(values.Query) != 0 || !nativeWAPLinkModifyHex(fields["csrf"]) {
			return false, errWAPLinkModifyNativeDenied
		}
		for _, name := range []string{"book_title", "book_author", "book_pub", "book_content", "redirectURL"} {
			if _, exists := fields[name]; !exists {
				return false, errWAPLinkModifyNativeDenied
			}
		}
		for _, name := range []string{"book_img", "book_file", "sid", "bt"} {
			if _, exists := fields[name]; !exists {
				return false, errWAPLinkModifyNativeDenied
			}
		}
		if shares != 1 {
			return false, errWAPLinkModifyNativeDenied
		}
		if _, exists := fields["needpassword"]; exists {
			return false, errWAPLinkModifyNativeDenied
		}
		if _, exists := fields["go"]; exists {
			return false, errWAPLinkModifyNativeDenied
		}
	} else {
		if fields["action"] != "" && fields["action"] != "go" {
			return false, errWAPLinkModifyNativeDenied
		}
		for name := range fields {
			switch name {
			case "siteid", "classid", "id", "page", "sid", "action":
			case "go":
				if method != http.MethodPost || len(values.Query) != 0 || fields["needpassword"] == "" {
					return false, errWAPLinkModifyNativeDenied
				}
			case "needpassword":
				if method != http.MethodPost || len(values.Query) != 0 {
					return false, errWAPLinkModifyNativeDenied
				}
			default:
				return false, errWAPLinkModifyNativeDenied
			}
		}
	}
	if !nativeWAPLinkModifyNumber(fields["siteid"], false) || !nativeWAPLinkModifyNumber(fields["id"], false) ||
		!nativeWAPLinkModifyNumber(fields["classid"], true) {
		return false, errWAPLinkModifyNativeDenied
	}
	page, present := fields["page"]
	if write && !present || present && !nativeWAPLinkModifyNumber(page, false) {
		return false, errWAPLinkModifyNativeDenied
	}
	return write, nil
}

func nativeWAPLinkModifyFrame(frame *auth.WAPLoadBodyState, id int64) bool {
	return frame != nil && frame.SIDReadState != nil && id > 0 && (len(frame.SID1) > 0 || len(frame.SID1Session) > 0) &&
		nativeWAPLinkModifyNumber(frame.SiteID.String(), false) && nativeWAPLinkModifyNumber(frame.ClassID.String(), true) &&
		nativeWAPLinkModifyNumber(frame.UserID.String(), false)
}

func nativeWAPLinkModifySessionActive(session *ASPNETSession) bool {
	if session == nil || session.store == nil || session.store.now == nil {
		return false
	}
	session.store.mu.Lock()
	defer session.store.mu.Unlock()
	entry := session.store.entries[session.id]
	return entry != nil && entry == session.entry && entry.expires.After(session.store.now())
}

// Parent holds the writable-session request lock across issuance and mutation.
func nativeWAPLinkModifyToken(session *ASPNETSession, frame *auth.WAPLoadBodyState, id int64, issue bool) (string, error) {
	if !nativeWAPLinkModifyFrame(frame, id) || !nativeWAPLinkModifySessionActive(session) {
		return "", errWAPLinkModifyNativeDenied
	}
	member, err := nativeWAPLinkModifyMemberIdentity(session, frame)
	if err != nil {
		return "", err
	}
	const key = nativeWAPLinkModifyProofKey
	bound := strings.Join([]string{nativeWAPLinkModifyPath, frame.SiteID.String(), frame.ClassID.String(), frame.UserID.String(), member.String(), strconv.FormatInt(id, 10)}, "\x00")
	digest := sha256.Sum256([]byte(bound))
	proof := hex.EncodeToString(digest[:])
	old, _ := session.GetString(key)
	if binding, token, ok := strings.Cut(old, ":"); ok && binding == proof && nativeWAPLinkModifyHex(token) {
		if issue {
			if err := rememberNativeWAPLinkModifyForm(session, frame, id, proof, token); err != nil {
				return "", err
			}
		}
		return token, nil
	}
	if !issue {
		return "", errWAPLinkModifyNativeDenied
	}
	var data [32]byte
	if _, err := rand.Read(data[:]); err != nil {
		return "", err
	}
	token := hex.EncodeToString(data[:])
	if !session.SetString(key, proof+":"+token) {
		return "", errWAPLinkModifyNativeDenied
	}
	if err := rememberNativeWAPLinkModifyForm(session, frame, id, proof, token); err != nil {
		return "", err
	}
	return token, nil
}

// SIDReadState clears SID1 after restoring the normal session-held SID. In
// that path only use SID1Session when it exactly matches the genuine session
// item; no request UID or caller-supplied membership seal is introduced.
func nativeWAPLinkModifyMemberIdentity(session *ASPNETSession, frame *auth.WAPLoadBodyState) (legacy.Text, error) {
	if frame == nil || frame.SIDReadState == nil {
		return nil, errWAPLinkModifyNativeDenied
	}
	if len(frame.SID1) > 0 {
		return frame.SID1, nil
	}
	stored, exists := session.GetText("sid1")
	if !exists || len(frame.SID1Session) == 0 || !slices.Equal(stored, frame.SID1Session) {
		return nil, errWAPLinkModifyNativeDenied
	}
	return frame.SID1Session, nil
}

func checkNativeWAPLinkModifyForm(method string, values legacy.RequestValues, frame *auth.WAPLoadBodyState, id int64, token string) error {
	write, err := nativeWAPLinkModifyRequest(method, values)
	if err != nil || !write || !nativeWAPLinkModifyFrame(frame, id) || !nativeWAPLinkModifyHex(token) {
		return errWAPLinkModifyNativeDenied
	}
	if values.Form.Get("siteid").String() != frame.SiteID.String() || values.Form.Get("classid").String() != frame.ClassID.String() ||
		values.Form.Get("id").String() != strconv.FormatInt(id, 10) ||
		subtle.ConstantTimeCompare([]byte(values.Form.Get("csrf").String()), []byte(token)) != 1 {
		return errWAPLinkModifyNativeDenied
	}
	if sid := values.Form.Get("sid"); sid != nil && sid.String() != frame.SID.String() {
		return errWAPLinkModifyNativeDenied
	}
	return nil
}
