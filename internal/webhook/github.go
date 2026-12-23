package webhook

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
)

// GitHubPushInfo summarizes relevant commit metadata from a GitHub push payload.
type GitHubPushInfo struct {
	Ref           string
	CommitHash    string
	CommitMessage string
	// ImageTag is not part of GitHub's payload; a workflow that builds the image adds it.
	ImageTag string
}

// VerifyGitHubSignature validates X-Hub-Signature-256 (`sha256=<hex>`) in constant time.
func VerifyGitHubSignature(secret string, body []byte, signatureHeader string) bool {
	if secret == "" {
		return false
	}
	sigHex, ok := strings.CutPrefix(strings.TrimSpace(signatureHeader), "sha256=")
	if !ok || sigHex == "" {
		return false
	}

	gotMAC, err := hex.DecodeString(sigHex)
	if err != nil {
		return false
	}

	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	expectedMAC := mac.Sum(nil)

	return hmac.Equal(gotMAC, expectedMAC)
}

type githubPushPayload struct {
	Ref        string `json:"ref"`
	After      string `json:"after"`
	ImageTag   string `json:"image_tag"`
	HeadCommit *struct {
		ID      string `json:"id"`
		Message string `json:"message"`
	} `json:"head_commit"`
}

// ParseGitHubPush extracts ref and head commit metadata from a GitHub push event body.
func ParseGitHubPush(body []byte) (*GitHubPushInfo, error) {
	var payload githubPushPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("decode github push payload: %w", err)
	}
	info := &GitHubPushInfo{
		Ref:        strings.TrimSpace(payload.Ref),
		CommitHash: strings.TrimSpace(payload.After),
		ImageTag:   strings.TrimSpace(payload.ImageTag),
	}
	if payload.HeadCommit != nil {
		if payload.HeadCommit.ID != "" {
			info.CommitHash = strings.TrimSpace(payload.HeadCommit.ID)
		}
		info.CommitMessage = firstLine(payload.HeadCommit.Message)
	}
	return info, nil
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if idx := strings.IndexAny(s, "\r\n"); idx >= 0 {
		return strings.TrimSpace(s[:idx])
	}
	return s
}
