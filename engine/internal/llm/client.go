package llm

import (
	"context"
	"strings"
	"time"
)

// Settings are the user's choices: which provider, with which key, and which model for each role (found once with ListModels and
// ResolveRoleModels, then kept).
type Settings struct {
	Provider       string // "claude", "openai" or "ollama"
	APIKey         string
	OllamaEndpoint string
	FastModel      string
	ReplyModel     string
}

// Client sends each call to the model of its role.
type Client struct {
	p        Provider
	settings Settings
}

// NewClient builds the provider the settings name. It makes no network call.
func NewClient(s Settings, opts ...Option) (*Client, error) {
	var p Provider
	switch strings.ToLower(strings.TrimSpace(s.Provider)) {
	case "claude":
		p = NewAnthropic(s.APIKey, opts...)
	case "openai":
		p = NewOpenAI(s.APIKey, opts...)
	case "ollama":
		o, err := NewOllama(s.OllamaEndpoint, opts...)
		if err != nil {
			return nil, err
		}
		p = o
	default:
		return nil, &Error{Kind: KindInvalid, Reason: "unknown AI provider " + s.Provider}
	}
	return &Client{p: p, settings: s}, nil
}

// NewClientWith wraps any provider (the mock, in tests).
func NewClientWith(p Provider, s Settings) *Client { return &Client{p: p, settings: s} }

// IsLocal says the client talks to a model on the user's own side (a local server), whose answers need a plainer, narrower safety
// check than a cloud model's (safety.LocalSafetyMode).
func (c *Client) IsLocal() bool {
	return c != nil && strings.EqualFold(strings.TrimSpace(c.settings.Provider), "ollama")
}

// Model is the model a role would use.
func (c *Client) Model(r Role) string {
	m := c.settings.FastModel
	if r == RoleReply {
		m = c.settings.ReplyModel
	}
	if m == "" { // a client with only one model uses it for both
		if r == RoleReply {
			return c.settings.FastModel
		}
		return c.settings.ReplyModel
	}
	return m
}

// Complete makes the call. Without a deadline of its own the call gets one that fits its role (a reply may think for minutes; a local
// model on a slow machine may need much longer).
func (c *Client) Complete(ctx context.Context, req Request) (*Response, error) {
	if req.Role == "" {
		req.Role = RoleFast
	}
	model := c.Model(req.Role)
	if model == "" {
		return nil, &Error{Kind: KindInvalid, Reason: "no model has been chosen"}
	}
	if _, has := ctx.Deadline(); !has {
		d := 90 * time.Second
		if req.Role == RoleReply {
			d = 10 * time.Minute
		}
		if strings.EqualFold(c.settings.Provider, "ollama") {
			d = 20 * time.Minute
		}
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, d)
		defer cancel()
	}
	return c.p.Complete(ctx, model, req)
}
