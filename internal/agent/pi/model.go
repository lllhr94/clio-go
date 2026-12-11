package pi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync/atomic"

	"github.com/lllhr94/clio-go/internal/agent"
	"github.com/lllhr94/clio-go/internal/credentials"
	"github.com/sky-valley/pi/ai"
)

type engine struct {
	instance, modelID string
	keys              credentials.Store
	tailnet           TailnetDialer
}

func New(instance, modelID string, keys credentials.Store) agent.Engine {
	return engine{instance: instance, modelID: modelID, keys: keys}
}

func NewWithTailnet(instance, modelID string, keys credentials.Store, tailnet TailnetDialer) agent.Engine {
	return engine{instance: instance, modelID: modelID, keys: keys, tailnet: tailnet}
}

func (e engine) Run(ctx context.Context, input agent.RunInput, emit func(string) error) (agent.RunResult, error) {
	if e.instance == "" {
		return agent.RunResult{}, agent.ErrNoService
	}
	if strings.TrimSpace(e.modelID) == "" {
		return agent.RunResult{}, agent.ErrNoModel
	}
	key, err := credentials.LoadModelKey(e.keys, e.instance)
	switch {
	case errors.Is(err, credentials.ErrMissing):
		return agent.RunResult{}, agent.ErrNoKey
	case errors.Is(err, credentials.ErrUnsafeFile):
		return agent.RunResult{}, credentials.ErrUnsafeFile
	case errors.Is(err, credentials.ErrInvalidFile):
		return agent.RunResult{}, credentials.ErrInvalidFile
	case errors.Is(err, credentials.ErrInvalidRecord):
		return agent.RunResult{}, credentials.ErrInvalidRecord
	case err != nil:
		return agent.RunResult{}, agent.ErrKeyStore
	}
	defer clear(key.Key)
	model, err := resolveModel(e.instance, e.modelID, key)
	if err != nil {
		return agent.RunResult{}, err
	}
	request := &modelRequest{model: model, key: key, client: modelClient}
	if strings.HasPrefix(key.Origin, "http://") {
		switch {
		case e.tailnet != nil:
			request.client = tailnetHTTPClient(e.tailnet, !key.Keyless)
			defer request.client.CloseIdleConnections()
		case key.Keyless:
			request.client = anonymousHTTP
		default:
			request.client = keyedHTTP
		}
	}
	return request.run(ctx, input, emit)
}

type modelRequest struct {
	model    *ai.Model
	key      credentials.ModelKey
	client   *http.Client
	status   atomic.Int32
	attempt  atomic.Bool
	rejected atomic.Bool
	insecure atomic.Bool
}

func (r *modelRequest) Do(req *http.Request) (*http.Response, error) {
	if r.key.Origin == "" || origin(req.URL) != r.key.Origin || req.Method != http.MethodPost {
		r.rejected.Store(true)
		return nil, agent.ErrKeyBinding
	}
	// pi emulates SDK settings such as *_CUSTOM_HEADERS and organization IDs.
	// Rebuild headers before adding the node's only credential for this call.
	beta := req.Header.Get("Anthropic-Beta")
	req = req.Clone(req.Context())
	req.Host = req.URL.Host
	req.Header = make(http.Header)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	for _, name := range []string{"User-Agent", "Editor-Version", "Editor-Plugin-Version", "Copilot-Integration-Id", "NVCF-POLL-SECONDS"} {
		if value := r.model.Headers[name]; value != nil {
			req.Header.Set(name, *value)
		}
	}
	authHeader, authPrefix := "Authorization", "Bearer "
	switch r.model.Api {
	case ai.APIAnthropicMessages:
		req.Header.Set("Anthropic-Version", "2023-06-01")
		if beta != "" {
			req.Header.Set("Anthropic-Beta", beta)
		}
		if r.model.Provider != "github-copilot" {
			authHeader, authPrefix = "X-Api-Key", ""
		}
	case ai.APIGoogleGenerativeAI:
		authHeader, authPrefix = "X-Goog-Api-Key", ""
	}
	if !r.key.Keyless {
		req.Header.Set(authHeader, authPrefix+string(r.key.Key))
	}
	r.attempt.Store(true)
	resp, err := r.client.Do(req)
	if err == nil {
		r.status.Store(int32(resp.StatusCode))
	} else if errors.Is(err, agent.ErrInsecureHTTP) {
		r.insecure.Store(true)
	}
	return resp, err
}

func (request *modelRequest) run(ctx context.Context, input agent.RunInput, emit func(string) error) (agent.RunResult, error) {
	model, key := request.model, request.key
	api, ok := ai.GetApiProvider(model.Api)
	if !ok || api.StreamSimple == nil {
		return agent.RunResult{}, agent.ErrUnknownModel
	}
	stream := func(ctx context.Context, model *ai.Model, req ai.TranscriptContext, opts *ai.SimpleStreamOptions) *ai.AssistantMessageEventStream {
		opts.APIKey = "provided-by-node-transport"
		opts.HTTPClient = request
		// Suppress any env-sourced beta value. pi adds its own computed
		// per-request value after processing these default headers.
		opts.Headers = ai.ProviderHeaders{"anthropic-beta": nil}
		opts.OnPayload = normalizePayload(key.Provider == Compatible)
		if (model.Api == ai.APIOpenAICompletions && model.Provider != "openai") || model.Api == ai.APIPiMessages {
			req.Messages = combineUserText(req.Messages)
		}
		req.Messages = redactToolResults(req.Messages, string(key.Key))
		return api.StreamSimple(ctx, model, req, opts)
	}
	var emitErr error
	emitted := false
	result, err := runLoop(ctx, model, stream, input, func(text string) error {
		emitted = emitted || strings.TrimSpace(text) != ""
		emitErr = emit(text)
		return emitErr
	})
	if emitErr != nil {
		return agent.RunResult{}, emitErr
	}
	if ctx.Err() != nil {
		return agent.RunResult{}, ctx.Err()
	}
	if err == nil && (emitted || result.Paused != nil) {
		return result, nil
	}
	if request.rejected.Load() {
		return agent.RunResult{}, agent.ErrKeyBinding
	}
	if request.insecure.Load() {
		return agent.RunResult{}, agent.ErrInsecureHTTP
	}
	if errors.Is(err, agent.ErrSave) {
		return agent.RunResult{}, agent.ErrSave
	}
	switch request.status.Load() {
	case 0:
		if request.attempt.Load() {
			return agent.RunResult{}, agent.ErrNetwork
		}
	case http.StatusUnauthorized:
		return agent.RunResult{}, agent.ErrInvalidKey
	case http.StatusForbidden:
		return agent.RunResult{}, agent.ErrForbidden
	case http.StatusTooManyRequests:
		return agent.RunResult{}, agent.ErrRateLimit
	case http.StatusOK:
		if emitted {
			return agent.RunResult{}, agent.ErrStream
		}
	}
	return agent.RunResult{}, agent.ErrModel
}
