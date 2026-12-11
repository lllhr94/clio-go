package pi

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"unicode"

	"github.com/lllhr94/clio-go/internal/agent"
	"github.com/lllhr94/clio-go/internal/credentials"
	"github.com/sky-valley/pi/ai"
	_ "github.com/sky-valley/pi/ai/providers" // register pi's streaming APIs
)

const Compatible = "openai-compatible"

var errOfficialAddress = errors.New("只有 openai-compatible 类型可以填写自定义地址。")

// Providers lists the catalog services with a working chat API and an
// official endpoint that can be used with a single key.
func Providers() []string {
	var providers []string
	for _, provider := range ai.GetProviders() {
		if len(Models(provider)) > 0 {
			providers = append(providers, provider)
		}
	}
	return append(providers, Compatible)
}

func Models(provider string) []string {
	var ids []string
	for _, m := range ai.GetModels(provider) {
		if directModel(m) {
			ids = append(ids, m.ID)
		}
	}
	return ids
}

// Configure validates an instance's endpoint before the caller reads a key.
// Catalog paths may vary across APIs, but the key is bound to a single origin.
func Configure(provider, baseURL string) (credentials.ModelKey, error) {
	if provider == Compatible {
		endpoint, err := parseEndpoint(baseURL)
		if err != nil {
			return credentials.ModelKey{}, err
		}
		return credentials.ModelKey{Provider: provider, BaseURL: strings.TrimRight(endpoint.String(), "/"), Origin: origin(endpoint)}, nil
	}
	if baseURL != "" {
		return credentials.ModelKey{}, errOfficialAddress
	}
	var bound string
	for _, model := range ai.GetModels(provider) {
		if directModel(model) {
			endpoint, _ := parseEndpoint(model.BaseURL)
			if bound != "" && origin(endpoint) != bound {
				return credentials.ModelKey{}, agent.ErrUnknownService
			}
			bound = origin(endpoint)
		}
	}
	if bound == "" {
		return credentials.ModelKey{}, agent.ErrUnknownService
	}
	return credentials.ModelKey{Provider: provider, Origin: bound}, nil
}

func resolveModel(instance, modelID string, key credentials.ModelKey) (*ai.Model, error) {
	var model *ai.Model
	if key.Provider == Compatible {
		// A different endpoint or instance must not replay model-native
		// thinking signatures from another service's tool checkpoints.
		scope := sha256.Sum256([]byte(instance + "\n" + key.BaseURL))
		model = &ai.Model{ID: modelID, Name: modelID, Provider: fmt.Sprintf("%s-%x", Compatible, scope),
			Api: ai.APIOpenAICompletions, BaseURL: key.BaseURL, Input: []string{"text"},
			Compat: []byte(`{"supportsUsageInStreaming":false,"supportsStore":false,"supportsStrictMode":false,"requiresNonNullAssistantContent":true}`)}
	} else {
		if key.BaseURL != "" || key.Keyless {
			return nil, agent.ErrKeyBinding
		}
		model = ai.GetModel(key.Provider, modelID)
		if !directModel(model) {
			return nil, agent.ErrUnknownModel
		}
	}
	endpoint, err := parseEndpoint(model.BaseURL)
	if err != nil {
		return nil, err
	}
	if origin(endpoint) != key.Origin {
		return nil, agent.ErrKeyBinding
	}
	return model, nil
}

func directModel(model *ai.Model) bool {
	if model == nil || ai.GetModelType(model) != ai.ModelTypeChat || strings.ContainsAny(model.BaseURL, "{}") {
		return false
	}
	api, ok := ai.GetApiProvider(model.Api)
	if !ok || api.StreamSimple == nil {
		return false
	}
	endpoint, err := parseEndpoint(model.BaseURL)
	return err == nil && endpoint.Scheme == "https"
}

func parseEndpoint(raw string) (*url.URL, error) {
	if strings.ContainsAny(raw, "\\?#") || strings.IndexFunc(raw, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	}) >= 0 {
		return nil, agent.ErrServiceAddress
	}
	u, err := url.Parse(raw)
	if err != nil || origin(u) == "" {
		return nil, agent.ErrServiceAddress
	}
	return u, nil
}

func origin(u *url.URL) string {
	if u == nil || u.Opaque != "" || u.User != nil || u.Hostname() == "" {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	switch u.Scheme {
	case "https":
		if port == "" {
			port = "443"
		}
	case "http":
		if port == "" {
			port = "80"
		}
	default:
		return ""
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return ""
	}
	return u.Scheme + "://" + net.JoinHostPort(host, strconv.Itoa(n))
}
