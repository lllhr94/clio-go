package pi

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/lllhr94/clio-go/internal/agent"
	"github.com/lllhr94/clio-go/internal/credentials"
	"github.com/sky-valley/pi/ai"
)

func TestCatalogModelSelection(t *testing.T) {
	for provider, api := range map[string]ai.Api{
		"openai": ai.APIOpenAIResponses, "anthropic": ai.APIAnthropicMessages,
		"deepseek": ai.APIOpenAICompletions, "google": ai.APIGoogleGenerativeAI, "radius": ai.APIPiMessages,
	} {
		t.Run(provider, func(t *testing.T) {
			if !slices.Contains(Providers(), provider) {
				t.Fatal("provider missing from catalog")
			}
			key, err := Configure(provider, "")
			if err != nil {
				t.Fatal(err)
			}
			ids := Models(provider)
			id := ids[len(ids)-1]
			model, err := resolveModel(provider, id, key)
			if err != nil || model.ID != id || model.Api != api || model.Provider != provider {
				t.Fatal("resolved a different model or API", err)
			}
			if _, err := resolveModel(provider, "model-outside-catalog", key); !errors.Is(err, agent.ErrUnknownModel) {
				t.Fatal("an unknown model resolved", err)
			}
		})
	}
	for _, provider := range []string{"azure", "amazon-bedrock", "google-vertex"} {
		if slices.Contains(Providers(), provider) {
			t.Errorf("unexpected catalog service %s", provider)
		}
	}
	if _, err := Configure("openai", "https://elsewhere.invalid/v1"); err == nil {
		t.Fatal("catalog provider address overridden")
	}
}

func TestCompatibleEndpointPolicy(t *testing.T) {
	for address, want := range map[string]string{
		"https://Example.INVALID/v1/":     "https://example.invalid:443",
		"https://example.invalid:0443/v1": "https://example.invalid:443",
		"http://localhost":                "http://localhost:80",
		"http://127.0.1.2:1234/v1":        "http://127.0.1.2:1234",
		"http://[::1]:8080/v1":            "http://[::1]:8080",
	} {
		key, err := Configure(Compatible, address)
		if err != nil || key.Origin != want {
			t.Errorf("valid endpoint %s rejected or misbound: %v", address, err)
		}
	}
	for _, address := range []string{"", "https://", "ftp://localhost",
		"https://user:fixture@localhost", "https://example.invalid/?key=fixture", "https://example.invalid/#", "https://exa mple.invalid", "https://example.invalid/\n",
		`https://example.invalid\@other.invalid`, "https://example.invalid:70000", "https://example.invalid:0"} {
		if _, err := Configure(Compatible, address); !errors.Is(err, agent.ErrServiceAddress) {
			t.Fatal("invalid endpoint accepted or echoed")
		}
	}
}

func TestKeyOriginCheckedBeforeSending(t *testing.T) {
	var received atomic.Int32
	sink := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { received.Add(1) }))
	defer sink.Close()
	input := agent.RunInput{Prompt: "test"}
	quiet := func(string) error { return nil }
	engine := New("relay", "local-model", new(fixtureKey))
	t.Setenv("OPENAI_API_KEY", "ambient-fixture")
	if _, err := engine.Run(t.Context(), input, quiet); !errors.Is(err, agent.ErrNoKey) {
		t.Fatal("fallback to ambient authentication", err)
	}
	key, err := Configure(Compatible, sink.URL)
	if err != nil {
		t.Fatal(err)
	}
	key.Origin = "http://localhost:80"
	key.Key = []byte(testKey)
	keys := new(fixtureKey)
	if err := key.Save(keys); err != nil {
		t.Fatal(err)
	}
	engine = New("relay", "local-model", keys)
	if _, err := engine.Run(t.Context(), input, quiet); !errors.Is(err, agent.ErrKeyBinding) || received.Load() != 0 {
		t.Fatal("key sent to an unbound endpoint", err)
	}
	model := &ai.Model{Api: ai.APIOpenAICompletions}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, sink.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := (&modelRequest{model: model, key: key}).Do(req); !errors.Is(err, agent.ErrKeyBinding) || received.Load() != 0 {
		t.Fatal("transport did not reject the changed destination", err)
	}
}

func TestRedirectsNeverSendKeyOrTranscript(t *testing.T) {
	for _, crossOrigin := range []bool{false, true} {
		var redirected atomic.Int32
		sink := func(http.ResponseWriter, *http.Request) { redirected.Add(1) }
		target := httptest.NewServer(http.HandlerFunc(sink))
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/moved" {
				sink(w, r)
				return
			}
			location := "/moved"
			if crossOrigin {
				location = target.URL
			}
			http.Redirect(w, r, location, http.StatusTemporaryRedirect)
		}))
		engine, _ := compatibleEngine(t, server.URL)
		_, err := engine.Run(t.Context(), agent.RunInput{Prompt: "private prompt"}, func(string) error { return nil })
		server.Close()
		target.Close()
		if !errors.Is(err, agent.ErrModel) || redirected.Load() != 0 {
			t.Fatal("model request followed a redirect", err)
		}
	}
}

func TestLegacyOpenAIKeyRemainsBoundToOfficialOrigin(t *testing.T) {
	vault := &fixtureKey{data: []byte("fixture-legacy")}
	key, err := credentials.LoadModelKey(vault, "openai")
	if err != nil || key.Provider != "openai" || key.BaseURL != "" || key.Origin != "https://api.openai.com:443" {
		t.Fatal("legacy credential changed scope", err)
	}
	if _, err := credentials.LoadModelKey(vault, "relay"); !errors.Is(err, credentials.ErrInvalidRecord) {
		t.Fatal("legacy key interpreted as another service's key", err)
	}
}
