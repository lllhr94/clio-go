package pi

import (
	"context"
	"errors"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/lllhr94/clio-go/internal/agent"
	"github.com/lllhr94/clio-go/internal/credentials"
	"github.com/sky-valley/pi/ai"
	"github.com/sky-valley/pi/ai/providers"
)

type openAI struct {
	keys    credentials.Store
	baseURL string
}

// OpenAI resolves the node's key when it invokes the model.
func OpenAI(keys credentials.Store) agent.Engine {
	return openAI{keys: keys, baseURL: "https://api.openai.com/v1"}
}

var modelClient = &http.Client{
	Timeout:       5 * time.Minute,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// pi also supports credentials and custom headers from SDK environment
// settings. Send only the node's credential to the configured endpoint.
type openAIRequest struct {
	key    []byte
	status atomic.Int32
}

func (r *openAIRequest) Do(req *http.Request) (*http.Response, error) {
	req.Header = make(http.Header)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Authorization", "Bearer "+string(r.key))
	resp, err := modelClient.Do(req)
	if err == nil {
		r.status.Store(int32(resp.StatusCode))
	}
	return resp, err
}

func (e openAI) Run(ctx context.Context, input agent.RunInput, emit func(string) error) (agent.RunResult, error) {
	key, err := e.keys.Load()
	if errors.Is(err, credentials.ErrMissing) || (err == nil && len(key) == 0) {
		return agent.RunResult{}, agent.ErrNoKey
	}
	if err != nil {
		return agent.RunResult{}, agent.ErrKeyStore
	}
	request := &openAIRequest{key: key}
	model := &ai.Model{
		ID: "gpt-5.4-mini", Name: "GPT-5.4 mini", Provider: "openai",
		Api: "openai-completions", BaseURL: e.baseURL, Reasoning: true,
		MaxTokens: 128000, ContextWindow: 400000,
	}
	stream := func(ctx context.Context, model *ai.Model, req ai.TranscriptContext, opts *ai.SimpleStreamOptions) *ai.AssistantMessageEventStream {
		opts.APIKey = "provided-by-node-transport"
		opts.HTTPClient = request
		return providers.StreamSimpleOpenAICompletions(ctx, model, req, opts)
	}
	var emitErr error
	emitted := false
	result, err := runLoop(ctx, model, stream, input, func(text string) error {
		emitted = emitted || text != ""
		emitErr = emit(text)
		return emitErr
	})
	if emitErr != nil {
		return agent.RunResult{}, emitErr
	}
	if ctx.Err() != nil {
		return agent.RunResult{}, ctx.Err()
	}
	if err == nil {
		return result, nil
	}
	switch request.status.Load() {
	case 0:
		return agent.RunResult{}, agent.ErrNetwork
	case http.StatusUnauthorized:
		return agent.RunResult{}, agent.ErrInvalidKey
	case http.StatusForbidden:
		return agent.RunResult{}, agent.ErrForbidden
	case http.StatusTooManyRequests:
		return agent.RunResult{}, agent.ErrRateLimit
	case http.StatusOK:
		// A 200 can still carry an HTML page, a non-SSE body or an SSE error
		// event. Only promise kept text when some text was actually kept.
		if emitted {
			return agent.RunResult{}, agent.ErrStream
		}
		return agent.RunResult{}, agent.ErrModel
	default:
		return agent.RunResult{}, agent.ErrModel
	}
}
