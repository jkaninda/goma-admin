package services

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"testing"
)

func TestVerifyWebhook(t *testing.T) {
	body := []byte(`{"ref":"refs/heads/main"}`)
	mac := hmac.New(sha256.New, []byte("s3cret"))
	mac.Write(body)
	sig := hex.EncodeToString(mac.Sum(nil))

	cases := []struct {
		name   string
		header http.Header
		want   bool
	}{
		{"github", http.Header{"X-Hub-Signature-256": {"sha256=" + sig}}, true},
		{"github wrong", http.Header{"X-Hub-Signature-256": {"sha256=" + sig[:60] + "0000"}}, false},
		{"gitea", http.Header{"X-Gitea-Signature": {sig}}, true},
		{"gitlab", http.Header{"X-Gitlab-Token": {"s3cret"}}, true},
		{"gitlab wrong", http.Header{"X-Gitlab-Token": {"nope"}}, false},
		{"generic", http.Header{"X-Goma-Webhook-Token": {"s3cret"}}, true},
		{"none", http.Header{}, false},
	}
	for _, tc := range cases {
		if got := verifyWebhook(tc.header, body, "s3cret"); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}
