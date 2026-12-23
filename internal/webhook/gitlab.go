package webhook

import (
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"strings"
)

// GitLabPushInfo summarizes relevant commit metadata from a GitLab Push Hook payload.
type GitLabPushInfo struct {
	Ref           string
	CommitHash    string
	CommitMessage string
	// ImageTag is not part of GitLab's payload; a pipeline that builds the image adds it.
	ImageTag string
}

// VerifyGitLabToken validates X-Gitlab-Token against secret in constant time.
func VerifyGitLabToken(secret, tokenHeader string) bool {
	if secret == "" || tokenHeader == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(secret), []byte(tokenHeader)) == 1
}

type gitlabPushPayload struct {
	Ref         string `json:"ref"`
	CheckoutSHA string `json:"checkout_sha"`
	After       string `json:"after"`
	ImageTag    string `json:"image_tag"`
	Commits     []struct {
		ID      string `json:"id"`
		Message string `json:"message"`
		Title   string `json:"title"`
	} `json:"commits"`
}

// ParseGitLabPush extracts ref and latest commit metadata from a GitLab Push Hook body.
func ParseGitLabPush(body []byte) (*GitLabPushInfo, error) {
	var payload gitlabPushPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("decode gitlab push payload: %w", err)
	}
	info := &GitLabPushInfo{
		Ref:        strings.TrimSpace(payload.Ref),
		CommitHash: strings.TrimSpace(payload.CheckoutSHA),
		ImageTag:   strings.TrimSpace(payload.ImageTag),
	}
	if info.CommitHash == "" {
		info.CommitHash = strings.TrimSpace(payload.After)
	}
	if len(payload.Commits) > 0 {
		last := payload.Commits[len(payload.Commits)-1]
		if last.ID != "" {
			info.CommitHash = strings.TrimSpace(last.ID)
		}
		if last.Title != "" {
			info.CommitMessage = strings.TrimSpace(last.Title)
		} else {
			info.CommitMessage = firstLine(last.Message)
		}
	}
	return info, nil
}
