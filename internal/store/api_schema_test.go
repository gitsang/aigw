package store

import (
	"testing"

	"github.com/gitsang/aigw/internal/apischema"
)

func TestResolveAPISchemaDefaults(t *testing.T) {
	// Without any declaration every LLM schema is enabled and the audio
	// schemas stay disabled.
	schema := ResolveAPISchema(nil, nil)
	for _, id := range []string{apischema.ChatCompletions, apischema.Responses, apischema.Messages, apischema.Interactions} {
		entry, ok := schema[id]
		if !ok || !entry.Enabled {
			t.Errorf("%s: entry = %+v, want enabled by default", id, entry)
		}
		if entry.Endpoint != apischema.MustLookup(id).DefaultEndpoint {
			t.Errorf("%s: endpoint = %q, want default endpoint", id, entry.Endpoint)
		}
	}
	for _, id := range []string{apischema.AudioTranscriptions, apischema.AudioSpeech} {
		entry, ok := schema[id]
		if !ok {
			t.Fatalf("%s: missing from resolved schema", id)
		}
		if entry.Enabled {
			t.Errorf("%s: enabled = true, want disabled by default", id)
		}
	}

	// An explicit false declaration disables the schema.
	schema = ResolveAPISchema(APISchema{
		apischema.ChatCompletions: {Enabled: false},
	}, nil)
	if schema[apischema.ChatCompletions].Enabled {
		t.Error("chat.completions: enabled = true, want false after explicit disable")
	}
	if !schema[apischema.Responses].Enabled {
		t.Error("responses: undeclared LLM schema should stay enabled")
	}
	if schema[apischema.AudioTranscriptions].Enabled || schema[apischema.AudioSpeech].Enabled {
		t.Error("audio schemas should stay disabled when not declared")
	}

	// An explicit true declaration enables an audio schema with its default
	// endpoint.
	schema = ResolveAPISchema(APISchema{
		apischema.AudioTranscriptions: {Enabled: true},
	}, nil)
	entry := schema[apischema.AudioTranscriptions]
	if !entry.Enabled || entry.Endpoint != apischema.MustLookup(apischema.AudioTranscriptions).DefaultEndpoint {
		t.Errorf("audio.transcriptions: entry = %+v, want enabled with default endpoint", entry)
	}
	if schema[apischema.AudioSpeech].Enabled {
		t.Error("audio.speech: undeclared audio schema should stay disabled")
	}

	// An empty model declaration falls back to the provider declaration, and
	// a model endpoint overrides the provider endpoint.
	schema = ResolveAPISchema(nil, APISchema{
		apischema.AudioSpeech: {Enabled: true, Endpoint: "/custom/speech"},
	})
	entry = schema[apischema.AudioSpeech]
	if !entry.Enabled || entry.Endpoint != "/custom/speech" {
		t.Errorf("audio.speech: entry = %+v, want provider endpoint", entry)
	}

	schema = ResolveAPISchema(
		APISchema{apischema.AudioSpeech: {Enabled: true, Endpoint: "/model/speech"}},
		APISchema{apischema.AudioSpeech: {Enabled: true, Endpoint: "/provider/speech"}},
	)
	if got := schema[apischema.AudioSpeech].Endpoint; got != "/model/speech" {
		t.Errorf("audio.speech: endpoint = %q, want model override", got)
	}
}

func TestChooseUpstreamAPISchema(t *testing.T) {
	llmOnly := ResolveAPISchema(APISchema{
		apischema.ChatCompletions: {Enabled: true},
	}, nil)
	asrOnly := ResolveAPISchema(APISchema{
		apischema.ChatCompletions:     {Enabled: false},
		apischema.AudioTranscriptions: {Enabled: true},
	}, nil)
	ttsOnly := ResolveAPISchema(APISchema{
		apischema.ChatCompletions: {Enabled: false},
		apischema.AudioSpeech:     {Enabled: true},
	}, nil)

	cases := []struct {
		name    string
		schema  APISchema
		inbound string
		want    string
		wantOK  bool
	}{
		{"same kind", llmOnly, apischema.Responses, apischema.Responses, true},
		{"exact match", llmOnly, apischema.ChatCompletions, apischema.ChatCompletions, true},
		{"cross kind llm to asr", llmOnly, apischema.AudioTranscriptions, "", false},
		{"cross kind llm to tts", llmOnly, apischema.AudioSpeech, "", false},
		{"audio to audio", asrOnly, apischema.AudioTranscriptions, apischema.AudioTranscriptions, true},
		{"asr to tts fails", asrOnly, apischema.AudioSpeech, "", false},
		{"tts to asr fails", ttsOnly, apischema.AudioTranscriptions, "", false},
		{"tts to tts", ttsOnly, apischema.AudioSpeech, apischema.AudioSpeech, true},
		{"unknown inbound", llmOnly, "unknown.schema", "", false},
		{"no enabled schema", APISchema{}, apischema.ChatCompletions, "", false},
		{"empty inbound picks first", llmOnly, "", apischema.ChatCompletions, true},
		{"empty inbound without schema", APISchema{}, "", "", false},
	}
	for _, tc := range cases {
		got, ok := ChooseUpstreamAPISchema(tc.schema, tc.inbound)
		if got != tc.want || ok != tc.wantOK {
			t.Errorf("%s: ChooseUpstreamAPISchema = (%q, %v), want (%q, %v)",
				tc.name, got, ok, tc.want, tc.wantOK)
		}
	}
}
