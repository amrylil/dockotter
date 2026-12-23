package webhook

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func signGitHub(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func TestVerifyGitHubSignature(t *testing.T) {
	body := []byte(`{"ref":"refs/heads/main"}`)
	secret := "top-secret-webhook"
	validSig := signGitHub(secret, body)

	if !VerifyGitHubSignature(secret, body, validSig) {
		t.Fatal("expected valid signature to succeed")
	}
	if VerifyGitHubSignature("", body, validSig) {
		t.Fatal("expected empty secret to fail")
	}
	if VerifyGitHubSignature(secret, body, "sha1=deadbeef") {
		t.Fatal("expected missing sha256= prefix to fail")
	}
	if VerifyGitHubSignature(secret, body, "sha256=not-hex") {
		t.Fatal("expected invalid hex to fail")
	}
	if VerifyGitHubSignature("wrong-secret", body, validSig) {
		t.Fatal("expected mismatched secret to fail")
	}
	if VerifyGitHubSignature(secret, []byte(`{"ref":"refs/heads/dev"}`), validSig) {
		t.Fatal("expected tampered body to fail")
	}
}

func TestVerifyGitLabToken(t *testing.T) {
	if !VerifyGitLabToken("abc123", "abc123") {
		t.Fatal("expected matching token to succeed")
	}
	if VerifyGitLabToken("", "") {
		t.Fatal("expected empty secret/token to fail")
	}
	if VerifyGitLabToken("abc123", "abc124") {
		t.Fatal("expected wrong token to fail")
	}
}

func TestParsePushPayloads(t *testing.T) {
	ghBody := []byte(`{
		"ref": "refs/heads/main",
		"after": "0000",
		"head_commit": {
			"id": "abcdef123456",
			"message": "feat: deploy app\n\nbody details"
		}
	}`)
	ghInfo, err := ParseGitHubPush(ghBody)
	if err != nil {
		t.Fatalf("ParseGitHubPush failed: %v", err)
	}
	if ghInfo.Ref != "refs/heads/main" || ghInfo.CommitHash != "abcdef123456" || ghInfo.CommitMessage != "feat: deploy app" {
		t.Fatalf("unexpected GitHub push info: %+v", ghInfo)
	}

	glBody := []byte(`{
		"ref": "refs/heads/production",
		"checkout_sha": "111222",
		"commits": [
			{"id": "111222", "title": "fix: prod patch"}
		]
	}`)
	glInfo, err := ParseGitLabPush(glBody)
	if err != nil {
		t.Fatalf("ParseGitLabPush failed: %v", err)
	}
	if glInfo.Ref != "refs/heads/production" || glInfo.CommitHash != "111222" || glInfo.CommitMessage != "fix: prod patch" {
		t.Fatalf("unexpected GitLab push info: %+v", glInfo)
	}
}

func TestParseImageTag(t *testing.T) {
	body := []byte(`{"ref":"refs/heads/main","image_tag":" abc123 "}`)
	gh, err := ParseGitHubPush(body)
	if err != nil || gh.ImageTag != "abc123" {
		t.Errorf("github = %+v, %v", gh, err)
	}
	gl, err := ParseGitLabPush(body)
	if err != nil || gl.ImageTag != "abc123" {
		t.Errorf("gitlab = %+v, %v", gl, err)
	}
}
