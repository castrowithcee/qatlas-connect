package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

const (
	uncertainChange = "; the change may have been applied, read the current state before repeating it"
	rereadAdvice    = "; read the current state before repeating it"
)

// changesAtTheLimit are the ways a change surfaces once its limit passed, with the message it must give.
var changesAtTheLimit = map[string]struct {
	fail func(ctx context.Context) error
	want string
}{
	"a provider that did not answer": {
		fail: func(ctx context.Context) error { return provider.Transport("send message", "Fake", ctx.Err()) },
		want: "send message: Fake did not answer in time" + rereadAdvice,
	},
	"a provider that says the change is uncertain": {
		fail: func(context.Context) error {
			return &provider.Error{Class: provider.ClassTimeout, Op: "send message",
				Message: "Fake did not answer in time" + uncertainChange}
		},
		want: "send message: Fake did not answer in time" + uncertainChange,
	},
	"an answer cut off by the limit": {
		fail: func(context.Context) error {
			return &provider.Error{Class: provider.ClassInvalidResponse, Op: "send message",
				Message: "Fake sent an unreadable answer" + uncertainChange}
		},
		want: "send message: Fake sent an unreadable answer" + uncertainChange,
	},
	"a bare context error": {
		fail: func(ctx context.Context) error { return ctx.Err() },
		want: "the request did not finish within 50ms" + rereadAdvice,
	},
}

// A change that ran into the limit may have been applied: the CLI and MCP keep what the provider said about
// it and never suggest repeating it unread.
func TestChangeAtItsLimitIsNotToBeRepeatedUnread(t *testing.T) {
	limit := callLimit(50 * time.Millisecond)
	for name, tt := range changesAtTheLimit {
		tt.want = strings.Replace(tt.want, "50ms", limit.String(), 1)
		registry, path := mcpSendRegistryWith(t, func(ctx context.Context, _ *config.Resolved, _ *secret.Resolver,
			_ *redact.Redactor, _ json.RawMessage) (any, error) {
			<-ctx.Done()
			return nil, tt.fail(ctx)
		})
		options := func() *Options {
			return &Options{Config: path, Input: strings.NewReader(""), Redactor: &redact.Redactor{},
				Secrets: callSecrets(path, nil)}
		}
		t.Run(name+"/CLI", func(t *testing.T) {
			shortenInvokeTimeout(t, limit)
			var stdout, stderr bytes.Buffer
			opts := options()
			code := run(newRootCommand(opts, registry), opts, []string{"invoke", "fake.messages.send", "--connection",
				"target", "--arg", "text=hi", "--confirm", "--config", path}, &stdout, &stderr)

			want := "qconnect: timeout: " + tt.want + "\n" + unsureStep + "\n"
			if code != exitRuntime || stdout.Len() != 0 || !strings.HasPrefix(stderr.String(), want) ||
				strings.Contains(stderr.String(), "try again") {
				t.Errorf("exit=%d stdout=%q stderr=%q, want prefix %q", code, stdout.String(), stderr.String(), want)
			}
		})
		t.Run(name+"/MCP", func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			server := newMCPServer(options(), registry, &stdout, &stderr)
			server.timeout = limit
			input := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{` + mcpTestMeta + `,"name":"invoke","arguments":{"operation":"fake.messages.send","connection":"target","arguments":{"text":"hi"},"confirm":true}}}` + "\n"
			if err := server.serve(context.Background(), strings.NewReader(input)); err != nil {
				t.Fatal(err)
			}
			result := toolResultFrom(t, decodeMCPResponses(t, stdout.String())["1"])
			if text := result.Content[0].Text; !result.IsError || text != "timeout: "+tt.want {
				t.Errorf("text = %q, want %q", text, "timeout: "+tt.want)
			}
		})
	}
}

// mcpSendRegistry offers fake.messages.send, a create tool that requires confirmation and an explicit
// connection, through the connection target.
func mcpSendRegistry(t *testing.T) (*capability.Registry, string) {
	t.Helper()
	return mcpSendRegistryWith(t, func(context.Context, *config.Resolved, *secret.Resolver, *redact.Redactor,
		json.RawMessage) (any, error) {
		return map[string]any{"ok": true}, nil
	})
}

func mcpSendRegistryWith(t *testing.T, handler capability.Handler) (*capability.Registry, string) {
	t.Helper()
	registry := capability.NewRegistry()
	if err := registry.RegisterProvider(config.ProviderMetadata{
		ID: "fake", Name: "Fake", DefaultEffects: []config.Effect{config.EffectCreate},
	}, nil); err != nil {
		t.Fatal(err)
	}
	descriptor := capability.Descriptor{
		ID: "fake.messages.send", Version: 1, Description: "Send a fake message", Provider: "fake",
		Risk: capability.Risk{
			Effect: capability.EffectCreate, Idempotency: capability.IdempotencyNonIdempotent,
			Confirmation: capability.ConfirmationRequired, OpenWorld: true, DataSensitivity: "message",
		},
		InputSchema:  json.RawMessage(`{"type":"object","properties":{"text":{"type":"string"}},"required":["text"],"additionalProperties":false}`),
		OutputSchema: json.RawMessage(`{"type":"object","properties":{"ok":{"type":"boolean"}},"required":["ok"],"additionalProperties":false}`),
	}
	if err := registry.Register("fake", capability.Operation{Descriptor: descriptor, Handler: handler}); err != nil {
		t.Fatal(err)
	}
	return registry, vaulted(t, registry, writeConfig(t, `version: 4
services:
  fake:
    provider: fake
    base_url: https://example.invalid
credentials:
  sender:
    type: keyring
connections:
  target:
    service: fake
    credential: sender
defaults: {}
`))
}
