package llm

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
)

const ollamaDefault = "http://127.0.0.1:11434"

// OllamaTuning is how calls to a model on this computer are set up. The defaults are what the shipped engine uses; only tests change them,
// to measure what each setting is worth.
var OllamaTuning = OllamaTuningSettings{NumCtx: 8192, JudgeTemperature: floatPtr(0), JudgeSeed: intPtr(1), UseSchema: true}

type OllamaTuningSettings struct {
	NumCtx           int      // context window in tokens; 0 leaves the server's default
	JudgeTemperature *float64 // for calls that ask for JSON; nil leaves the server's default
	JudgeSeed        *int
	UseSchema        bool  // enforce Request.Schema where one is given
	Think            *bool // nil leaves the server's default; false asks a thinking model not to think (the live battery sets it for qwen3-type models)
}

func floatPtr(f float64) *float64 { return &f }
func intPtr(i int) *int           { return &i }

// Ollama is a local model server. The endpoint is the user's choice (usually the machine itself), so it is checked: http or https, a host,
// no credentials, no query.
type Ollama struct {
	d       *doer
	baseURL string
}

// NormalizeOllamaEndpoint validates an endpoint and returns it without a trailing slash; "" gives the default.
func NormalizeOllamaEndpoint(endpoint string) (string, error) {
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" {
		return ollamaDefault, nil
	}
	u, err := url.Parse(endpoint)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("the Ollama address must look like http://127.0.0.1:11434")
	}
	return strings.TrimRight(u.String(), "/"), nil
}

func NewOllama(endpoint string, opts ...Option) (*Ollama, error) {
	e, err := NormalizeOllamaEndpoint(endpoint)
	if err != nil {
		return nil, err
	}
	o := applyOptions(opts)
	return &Ollama{d: o.doer(""), baseURL: e}, nil
}

func (o *Ollama) Complete(ctx context.Context, model string, req Request) (*Response, error) {
	if err := req.validate(); err != nil {
		return nil, err
	}
	msgs := []map[string]string{}
	if req.System != "" {
		msgs = append(msgs, map[string]string{"role": "system", "content": req.System})
	}
	for _, m := range req.Messages {
		msgs = append(msgs, map[string]string{"role": m.Role, "content": m.Content})
	}
	opts := map[string]any{"num_predict": ceiling(req.MaxTokens, 2048)}
	t := OllamaTuning
	if t.NumCtx > 0 {
		opts["num_ctx"] = t.NumCtx // Ollama's own default is 4096 and it silently drops the start of a longer prompt
	}
	if req.JSON || req.Schema != nil {
		// a judgement has one right answer: no sampling noise, and the same answer for the same input
		if t.JudgeTemperature != nil {
			opts["temperature"] = *t.JudgeTemperature
		}
		if t.JudgeSeed != nil {
			opts["seed"] = *t.JudgeSeed
		}
	}
	body := map[string]any{"model": model, "messages": msgs, "stream": false, "options": opts}
	switch {
	case req.Schema != nil && t.UseSchema:
		body["format"] = req.Schema // the server only lets the model write text that fits the schema
	case req.JSON || req.Schema != nil:
		body["format"] = "json"
	}
	if t.Think != nil {
		body["think"] = *t.Think
	}
	raw, _ := json.Marshal(body)
	res, err := o.d.post(ctx, o.baseURL+"/api/chat", nil, raw, nil)
	if err != nil {
		return nil, err
	}
	var out struct {
		Model   string `json:"model"`
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
		DoneReason string `json:"done_reason"`
		In         int    `json:"prompt_eval_count"`
		Out        int    `json:"eval_count"`
	}
	if err := json.Unmarshal(res.body, &out); err != nil {
		return nil, &Error{Kind: KindServer, Status: res.status, Reason: "the answer could not be read"}
	}
	out.Message.Content = stripThinking(out.Message.Content)
	if strings.TrimSpace(out.Message.Content) == "" {
		return nil, &Error{Kind: KindEmpty, Status: res.status, Reason: "the model returned no text"}
	}
	if out.Model == "" {
		out.Model = model
	}
	return &Response{Text: out.Message.Content, Model: out.Model, StopReason: out.DoneReason, InputTokens: out.In, OutputTokens: out.Out}, nil
}

// stripThinking removes a leading <think>...</think> block that some thinking models write into the answer text (newer servers return
// the thinking in a field of its own). An unclosed block means the model ran out of room while thinking: nothing of the answer exists.
func stripThinking(s string) string {
	t := strings.TrimSpace(s)
	if !strings.HasPrefix(t, "<think>") {
		return s
	}
	if i := strings.Index(t, "</think>"); i >= 0 {
		return strings.TrimSpace(t[i+len("</think>"):])
	}
	return ""
}
