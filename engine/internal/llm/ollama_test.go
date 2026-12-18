package llm

import (
	"context"
	"errors"
	"testing"
)

func TestOllamaEndpointsAreChecked(t *testing.T) {
	good := map[string]string{
		"":                            "http://127.0.0.1:11434",
		"http://127.0.0.1:11434":      "http://127.0.0.1:11434",
		"http://127.0.0.1:11434/":     "http://127.0.0.1:11434",
		"http://localhost:11434":      "http://localhost:11434",
		"https://ollama.example.org":  "https://ollama.example.org",
		"  http://192.168.1.20:11434": "http://192.168.1.20:11434",
	}
	for in, want := range good {
		got, err := NormalizeOllamaEndpoint(in)
		if err != nil || got != want {
			t.Errorf("%q -> %q, %v (want %q)", in, got, err, want)
		}
	}
	for _, bad := range []string{"ftp://x", "file:///etc/passwd", "http://user:pass@127.0.0.1:11434", "http://127.0.0.1:11434?x=1", "http://", "127.0.0.1:11434", "/api", "http://127.0.0.1:11434#a", "javascript:alert(1)"} {
		if got, err := NormalizeOllamaEndpoint(bad); err == nil {
			t.Errorf("%q was accepted as %q", bad, got)
		}
	}
	if _, err := NewOllama("ftp://x"); err == nil {
		t.Error("NewOllama accepted a bad endpoint")
	}
}

func TestOllamaCallHasTheRightShape(t *testing.T) {
	f := newFake(t, ok(`{"model":"mistral:latest","message":{"role":"assistant","content":"Well."},"done_reason":"stop","prompt_eval_count":7,"eval_count":2}`))
	o, err := NewOllama(f.srv.URL, f.opts()...)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := o.Complete(context.Background(), "mistral:latest", Request{System: "persona", Messages: userMsg("hi"), JSON: true})
	if err != nil || resp.Text != "Well." || resp.InputTokens != 7 || resp.OutputTokens != 2 || resp.StopReason != "stop" {
		t.Fatalf("%v %+v", err, resp)
	}
	got := f.last()
	if got.Path != "/api/chat" || got.Body["stream"] != false || got.Body["format"] != "json" {
		t.Fatalf("%s %v", got.Path, got.Body)
	}
	msgs, _ := got.Body["messages"].([]any)
	if len(msgs) != 2 || msgs[0].(map[string]any)["role"] != "system" {
		t.Fatalf("%v", msgs)
	}
	if np, _ := got.Body["options"].(map[string]any)["num_predict"].(float64); np < 2048 {
		t.Fatalf("num_predict %v", np)
	}
	if got.Headers.Get("Authorization") != "" || got.Headers.Get("x-api-key") != "" {
		t.Fatal("a credential was sent to a local server")
	}
}

func TestOllamaFailuresAreClassified(t *testing.T) {
	f := newFake(t, status(404, `{"error":"model 'nope' not found, try pulling it first"}`))
	o, _ := NewOllama(f.srv.URL, f.opts()...)
	if _, err := o.Complete(context.Background(), "nope", Request{Messages: userMsg("x")}); !errors.Is(err, ErrModelGone) {
		t.Fatalf("%v", err)
	}
	f = newFake(t, ok(`{"message":{"content":""}}`))
	o, _ = NewOllama(f.srv.URL, f.opts()...)
	if _, err := o.Complete(context.Background(), "m", Request{Messages: userMsg("x")}); !errors.Is(err, ErrEmpty) {
		t.Fatalf("%v", err)
	}
	f = newFake(t, ok(`not json`))
	o, _ = NewOllama(f.srv.URL, f.opts()...)
	if _, err := o.Complete(context.Background(), "m", Request{Messages: userMsg("x")}); !errors.Is(err, ErrServer) {
		t.Fatalf("%v", err)
	}
}

func TestOllamaJudgementCallsAreSteadyAndConstrained(t *testing.T) {
	one := ok(`{"model":"m","message":{"role":"assistant","content":"{}"},"done_reason":"stop"}`)
	f := newFake(t, one, one)
	o, _ := NewOllama(f.srv.URL, f.opts()...)
	schema := map[string]any{"type": "object"}
	if _, err := o.Complete(context.Background(), "m", Request{Messages: userMsg("hi"), JSON: true, Schema: schema}); err != nil {
		t.Fatal(err)
	}
	b := f.last().Body
	opts, _ := b["options"].(map[string]any)
	if opts["num_ctx"] != float64(8192) || opts["temperature"] != float64(0) || opts["seed"] != float64(1) {
		t.Fatalf("options %v", opts)
	}
	if fm, ok := b["format"].(map[string]any); !ok || fm["type"] != "object" {
		t.Fatalf("a schema was given and the format is %v", b["format"])
	}
	// a reply (no JSON asked) is not made deterministic and gets no format
	if _, err := o.Complete(context.Background(), "m", Request{Messages: userMsg("hi")}); err != nil {
		t.Fatal(err)
	}
	b = f.last().Body
	opts, _ = b["options"].(map[string]any)
	if _, has := opts["temperature"]; has || b["format"] != nil || opts["num_ctx"] != float64(8192) {
		t.Fatalf("reply call: %v %v", opts, b["format"])
	}
}

func TestOllamaThinkingCanBeSwitchedOffAndItsTextIsNeverTheAnswer(t *testing.T) {
	old := OllamaTuning
	t.Cleanup(func() { OllamaTuning = old })
	one := ok(`{"model":"m","message":{"role":"assistant","content":"<think>let me see</think>\n{\"a\":1}"},"done_reason":"stop"}`)
	f := newFake(t, one, one, ok(`{"model":"m","message":{"role":"assistant","content":"<think>never closed"},"done_reason":"length"}`))
	o, _ := NewOllama(f.srv.URL, f.opts()...)
	// by default nothing is said about thinking
	resp, err := o.Complete(context.Background(), "m", Request{Messages: userMsg("hi"), JSON: true})
	if err != nil || resp.Text != `{"a":1}` {
		t.Fatalf("%q %v", resp.Text, err)
	}
	if _, has := f.last().Body["think"]; has {
		t.Fatal("think was sent although nothing asked for it")
	}
	off := false
	OllamaTuning.Think = &off
	if _, err := o.Complete(context.Background(), "m", Request{Messages: userMsg("hi"), JSON: true}); err != nil {
		t.Fatal(err)
	}
	if v, has := f.last().Body["think"]; !has || v != false {
		t.Fatalf("think = %v", v)
	}
	// a block that never closes leaves no answer: an empty answer, not the model's thoughts
	if _, err := o.Complete(context.Background(), "m", Request{Messages: userMsg("hi"), JSON: true}); err == nil {
		t.Fatal("an unfinished thought was taken for an answer")
	}
}
