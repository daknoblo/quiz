package quiz

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
)

func (s *Server) invitation(q *Quiz) string {
	mac := hmac.New(sha256.New, []byte(s.config.APIToken))
	_, _ = mac.Write([]byte("quiz-invitation-v1\x00" + q.ID + "\x00" + q.PIN))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (s *Server) validInvitation(q *Quiz, token string) bool {
	return len(token) == 43 && equalSecret(token, s.invitation(q))
}
