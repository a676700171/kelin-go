package httpapp

import (
	"crypto/subtle"
	"encoding/json"
	"strconv"

	"kelin-go/internal/auth"
)

const nativeWAPLinkModifyProofKey = "NativeLinkModify:" + nativeWAPLinkModifyPath
const nativeWAPLinkModifyIssuanceKey = nativeWAPLinkModifyProofKey + ":IssuanceV1"

// This is a server-session record of an issued form, not an authorization
// result. The lifecycle and existing manager/password/model/update guards
// must still establish and verify the real authenticated frame afterward.
type nativeWAPLinkModifyIssuance struct {
	SessionID     string `json:"session_id"`
	Site          string `json:"site"`
	Class         string `json:"class"`
	Record        string `json:"record"`
	SID           string `json:"sid"`
	Token         string `json:"token"`
	Proof         string `json:"proof"`
	HasSessionSID bool   `json:"has_session_sid"`
	SessionSID    string `json:"session_sid"`
}

// Caller holds the writable-session request lock, exactly as token issuance.
func rememberNativeWAPLinkModifyForm(session *ASPNETSession, frame *auth.WAPLoadBodyState, id int64, proof, token string) error {
	if !nativeWAPLinkModifyFrame(frame, id) || !nativeWAPLinkModifySessionActive(session) || !nativeWAPLinkModifyHex(proof) || !nativeWAPLinkModifyHex(token) {
		return errWAPLinkModifyNativeDenied
	}
	issued := nativeWAPLinkModifyIssuance{SessionID: session.ID(), Site: frame.SiteID.String(), Class: frame.ClassID.String(), Record: strconv.FormatInt(id, 10), SID: frame.SID.String(), Token: token, Proof: proof}
	issued.SessionSID, issued.HasSessionSID = session.GetString("sid1")
	data, err := json.Marshal(issued)
	if err != nil {
		return err
	}
	if !session.SetString(nativeWAPLinkModifyIssuanceKey, string(data)) {
		return errWAPLinkModifyNativeDenied
	}
	return nil
}

// Execute only after genuine Open+LockRequest and before assembling or running
// any page lifecycle callback. No request user ID or authentication callback
// is consulted: the proof is limited to this session's prior form issuance.
func nativeWAPLinkModifyPreflight(h *WAPHomepageHTTP, session *ASPNETSession) error {
	if h == nil || h.context == nil || h.context.Request == nil || h.context.Request.URL == nil {
		return errWAPLinkModifyNativeDenied
	}
	if h.context.Request.URL.Path != nativeWAPLinkModifyPath {
		return nil
	}
	values, err := h.Values()
	if err != nil {
		return err
	}
	write, err := nativeWAPLinkModifyRequest(h.context.Request.Method, values)
	if err != nil {
		return err
	}
	if !write {
		return nil
	}
	if !nativeWAPLinkModifySessionActive(session) {
		return errWAPLinkModifyNativeDenied
	}
	raw, exists := session.GetString(nativeWAPLinkModifyIssuanceKey)
	if !exists {
		return errWAPLinkModifyNativeDenied
	}
	var issued nativeWAPLinkModifyIssuance
	if json.Unmarshal([]byte(raw), &issued) != nil || issued.SessionID != session.ID() || !nativeWAPLinkModifyHex(issued.Token) || !nativeWAPLinkModifyHex(issued.Proof) {
		return errWAPLinkModifyNativeDenied
	}
	stored, exists := session.GetString(nativeWAPLinkModifyProofKey)
	currentSID, hasSessionSID := session.GetString("sid1")
	if !exists || stored != issued.Proof+":"+issued.Token ||
		hasSessionSID != issued.HasSessionSID || currentSID != issued.SessionSID ||
		values.Form.Get("siteid").String() != issued.Site || values.Form.Get("classid").String() != issued.Class ||
		values.Form.Get("id").String() != issued.Record || values.Form.Get("sid").String() != issued.SID ||
		subtle.ConstantTimeCompare([]byte(values.Form.Get("csrf").String()), []byte(issued.Token)) != 1 {
		return errWAPLinkModifyNativeDenied
	}
	return nil
}
