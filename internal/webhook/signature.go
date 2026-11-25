// Package webhook defines the versioned raw-byte authentication shared by ingress and delivery.
package webhook

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"time"
)

func Sign(timestamp, eventID string, body []byte, key string) string {
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(timestamp + "." + eventID + "."))
	mac.Write(body)
	return "v1=" + hex.EncodeToString(mac.Sum(nil))
}
func Verify(timestamp, eventID, signature string, body []byte, key string, at time.Time) bool {
	seconds, e := strconv.ParseInt(timestamp, 10, 64)
	if e != nil || eventID == "" || len(eventID) > 256 || key == "" || at.Sub(time.Unix(seconds, 0)).Abs() > 300*time.Second || !strings.HasPrefix(signature, "v1=") {
		return false
	}
	actual, e := hex.DecodeString(strings.TrimPrefix(signature, "v1="))
	if e != nil || len(actual) != sha256.Size {
		return false
	}
	expected, _ := hex.DecodeString(strings.TrimPrefix(Sign(timestamp, eventID, body, key), "v1="))
	return hmac.Equal(actual, expected)
}
