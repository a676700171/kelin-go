package httpapp

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
)

func adminCSRFToken(page *adminPageContext, key string) (string, error) {
	if token, _ := page.session.GetString(key); token != "" {
		return token, nil
	}
	var data [32]byte
	if _, err := rand.Read(data[:]); err != nil {
		return "", err
	}
	token := hex.EncodeToString(data[:])
	if !page.session.SetString(key, token) {
		return "", ErrCompatibilityPending
	}
	return token, nil
}

func adminCSRFValid(page *adminPageContext, token string) bool {
	return token != "" && subtle.ConstantTimeCompare([]byte(page.values.Form.Get("csrf").String()), []byte(token)) == 1
}

func adminCSRFRejected(page *adminPageContext) Response {
	response := page.htmlResponse("表单已失效，请重新打开页面后提交。")
	response.Status = 403
	return response
}
