package trusttunnel

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"sync/atomic"

	"github.com/sagernet/sing/common/auth"
	sHTTP "github.com/sagernet/sing/protocol/http"
)

// BasicAuthorization returns the proxy-authorization value for the credentials.
//
// The official endpoint looks the header value up as a string in a map keyed by
// the standard, padded base64 of "user:pass", so the encoding has to be exactly
// that one.
func BasicAuthorization(username string, password string) string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(username+":"+password))
}

// userTable holds the server's credentials and can be replaced at runtime.
// Passwords are kept as digests, so that they are compared in constant time
// whatever their length.
type userTable struct {
	passwords atomic.Pointer[map[string][][sha256.Size]byte]
}

func (t *userTable) update(users []auth.User) {
	passwords := make(map[string][][sha256.Size]byte, len(users))
	for _, user := range users {
		passwords[user.Username] = append(passwords[user.Username], sha256.Sum256([]byte(user.Password)))
	}
	t.passwords.Store(&passwords)
}

// verify parses a proxy-authorization value and checks it against the table.
// The comparison is on the parsed credentials, so a non-canonical base64 of
// correct credentials is accepted where the official endpoint would refuse it.
func (t *userTable) verify(authorization string) (string, bool) {
	passwords := t.passwords.Load()
	if passwords == nil || authorization == "" {
		return "", false
	}
	username, password, ok := sHTTP.ParseBasicAuth(authorization)
	if !ok {
		return "", false
	}
	digest := sha256.Sum256([]byte(password))
	candidates, known := (*passwords)[username]
	if !known {
		// An unknown user costs the same comparison as a wrong password.
		candidates = make([][sha256.Size]byte, 1)
	}
	var matched int
	for i := range candidates {
		matched |= subtle.ConstantTimeCompare(digest[:], candidates[i][:])
	}
	if !known || matched != 1 {
		return "", false
	}
	return username, true
}
