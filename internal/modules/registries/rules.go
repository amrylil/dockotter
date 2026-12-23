package registries

import (
	"strings"

	"github.com/amrylil/dockpilot/internal/apperr"
	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/docker"
)

// Input holds the settings of a registry as a client sends them. An empty user removes that login;
// an empty token keeps the stored one.
type Input struct {
	Name      string `json:"name"`
	Host      string `json:"host"`
	PushUser  string `json:"push_user"`
	PushToken string `json:"push_token"`
	PullUser  string `json:"pull_user"`
	PullToken string `json:"pull_token"`
}

// build validates in on top of base and returns the registry it describes. New tokens are checked
// but not stored in it: they still have to be encrypted.
func build(in Input, base db.Registry) (*db.Registry, error) {
	reg := base
	reg.Name = strings.TrimSpace(in.Name)
	if reg.Name == "" {
		return nil, apperr.Invalid("name is required")
	}
	host, err := docker.NormalizeRegistryHost(in.Host)
	if err != nil {
		return nil, apperr.Invalid(err.Error())
	}
	if base.Host != "" && host != base.Host {
		// Never offer stored tokens to a different host.
		reg.PushTokenEnc, reg.PullTokenEnc = "", ""
	}
	reg.Host = host

	if reg.PushUser, reg.PushTokenEnc, err = buildLogin("push", in.PushUser, in.PushToken, reg.PushTokenEnc); err != nil {
		return nil, err
	}
	if reg.PullUser, reg.PullTokenEnc, err = buildLogin("pull", in.PullUser, in.PullToken, reg.PullTokenEnc); err != nil {
		return nil, err
	}
	if reg.PushUser == "" && reg.PullUser == "" {
		return nil, apperr.Invalid("a push or pull login is required")
	}
	return &reg, nil
}

// buildLogin returns the user of one login and the stored token to keep for it.
func buildLogin(label, user, token, stored string) (string, string, error) {
	user, token = strings.TrimSpace(user), strings.TrimSpace(token)
	switch {
	case user == "" && token != "":
		return "", "", apperr.Invalid(label + "_user is required with " + label + "_token")
	case user == "":
		return "", "", nil
	case token == "" && stored == "":
		return "", "", apperr.Invalid(label + "_token is required")
	default:
		return user, stored, nil
	}
}
