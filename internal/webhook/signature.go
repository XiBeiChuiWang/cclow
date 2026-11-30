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

// SignIngress binds a request to its destination, even if bindings share keys.
// Newlines are framing delimiters; IDs containing controls are rejected.
func SignIngress(binding, timestamp, eventID string, body []byte, key string) string {
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte("cclow-ingress-v1\n" + timestamp + "\n" + binding + "\n" + eventID + "\n"))
	mac.Write(body)
	return "v1=" + hex.EncodeToString(mac.Sum(nil))
}
func VerifyIngress(binding, timestamp, eventID, signature string, body []byte, key string, at time.Time) bool {
	seconds, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil || binding == "" || eventID == "" || len(eventID) > 256 || key == "" || at.Sub(time.Unix(seconds, 0)).Abs() > 300*time.Second || strings.ContainsAny(binding+eventID, "\r\n\x00") || !strings.HasPrefix(signature, "v1=") {
		return false
	}
	actual, err := hex.DecodeString(strings.TrimPrefix(signature, "v1="))
	if err != nil || len(actual) != sha256.Size {
		return false
	}
	expected, _ := hex.DecodeString(strings.TrimPrefix(SignIngress(binding, timestamp, eventID, body, key), "v1="))
	return hmac.Equal(actual, expected)
}
