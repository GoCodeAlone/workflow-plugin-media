package internal

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	core "github.com/GoCodeAlone/workflow-plugin-compute-core/protocol"
)

type RestreamTarget struct {
	BaseURL string
	KeyRef  string
}

type RestreamCommand struct {
	URL     string
	SafeLog string
}

type CredentialResolver func(ref string) (string, error)

func RestreamPush(target RestreamTarget, lease core.Lease, resolve CredentialResolver) (RestreamCommand, error) {
	base := strings.TrimRight(strings.TrimSpace(target.BaseURL), "/")
	if base == "" {
		return RestreamCommand{}, errors.New("base URL is required")
	}
	if _, err := url.ParseRequestURI(base); err != nil {
		return RestreamCommand{}, fmt.Errorf("base URL: %w", err)
	}
	if !allowedPushTarget(base, lease.AllowedPushTargets) {
		return RestreamCommand{}, fmt.Errorf("push target %q is not allowed by lease", base)
	}
	if strings.TrimSpace(target.KeyRef) == "" {
		return RestreamCommand{}, errors.New("key ref is required")
	}
	key, err := resolve(target.KeyRef)
	if err != nil {
		return RestreamCommand{}, fmt.Errorf("resolve key ref: %w", err)
	}
	if strings.TrimSpace(key) == "" {
		return RestreamCommand{}, errors.New("resolved key is empty")
	}
	return RestreamCommand{
		URL:     base + "/" + strings.TrimLeft(key, "/"),
		SafeLog: base + "/(creds redacted)",
	}, nil
}

func allowedPushTarget(base string, allowed []string) bool {
	for _, candidate := range allowed {
		if strings.TrimRight(strings.TrimSpace(candidate), "/") == base {
			return true
		}
	}
	return false
}
