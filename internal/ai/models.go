package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"sort"
	"strings"
)

// ListModels needs no preselected model and sends no generation payload.
func ListModels(ctx context.Context, cfg ClientConfig) ([]string, error) {
	c, err := newEndpointClient(cfg)
	if err != nil {
		return nil, err
	}
	if err := c.validateCredentials("models"); err != nil {
		return nil, err
	}
	suffix, err := ProtocolEndpointSuffix(c.protocol)
	if err != nil {
		return nil, err
	}
	base := strings.TrimSuffix(c.endpoint, suffix) + "/models"
	endpoint := base
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	var models []string
	seen := make(map[string]bool)
	// Bound pagination and construct each URL locally. Never follow a server URL.
	for page := 0; page < 20; page++ {
		body, err := c.requestJSON(ctx, http.MethodGet, endpoint, nil, "models")
		if err != nil {
			return nil, err
		}
		var result struct {
			Data    []struct{ ID string }
			HasMore bool   `json:"has_more"`
			LastID  string `json:"last_id"`
		}
		if json.Unmarshal(body, &result) != nil || result.Data == nil {
			return nil, NewError(ErrIncompatibleProtocol, "models", "invalid model list")
		}
		prev := len(models)
		for _, entry := range result.Data {
			id, err := validateModel(entry.ID)
			if err != nil || len(id) > 512 || seen[id] || ContainsAPIKey(id, c.apiKey) || ContainsPrivateKeyMarker(id) {
				continue
			}
			seen[id] = true
			models = append(models, id)
		}
		if c.protocol != ProtocolAnthropic || !result.HasMore || len(models) == prev || !seen[result.LastID] {
			break
		}
		endpoint = base + "?after_id=" + url.QueryEscape(result.LastID)
	}
	if len(models) == 0 {
		return nil, NewError(ErrEmptyResponse, "models", "no usable models")
	}
	sort.Strings(models)
	return models, nil
}
