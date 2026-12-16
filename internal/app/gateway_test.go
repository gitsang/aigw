package app

import (
	"math"
	"testing"

	"github.com/gitsang/aigw/internal/apischema"
	"github.com/gitsang/aigw/internal/config"
	"github.com/gitsang/aigw/internal/store"
	"github.com/gitsang/aigw/internal/translate"
)

func TestCalculateCostChargesTokensAndAudio(t *testing.T) {
	target := store.RuntimeTarget{Cost: store.ModelCost{
		Currency:              "USD",
		Input:                 1.0,
		Output:                2.0,
		InputCostPerSecond:    0.5,
		InputCostPerCharacter: 0.001,
	}}
	usage := translate.Usage{
		PromptTokens:     1_000_000,
		CompletionTokens: 500_000,
		AudioSeconds:     3.5,
		Characters:       2_000,
	}
	// Tokens are divided by 1e6: 1.0 + 1.0. Audio is charged flat: 3.5*0.5 = 1.75
	// and 2000*0.001 = 2.0.
	want := 5.75
	got := calculateCost(target, usage)
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("calculateCost = %v, want %v", got, want)
	}
}

func TestCalculateCostAudioOnly(t *testing.T) {
	asr := store.RuntimeTarget{Cost: store.ModelCost{Currency: "USD", Input: 99, Output: 99, InputCostPerSecond: 0.02}}
	if got := calculateCost(asr, translate.Usage{AudioSeconds: 12.5}); math.Abs(got-0.25) > 1e-9 {
		t.Errorf("ASR cost = %v, want 0.25", got)
	}
	tts := store.RuntimeTarget{Cost: store.ModelCost{Currency: "USD", Input: 99, Output: 99, InputCostPerCharacter: 0.000015}}
	if got := calculateCost(tts, translate.Usage{Characters: 1000}); math.Abs(got-0.015) > 1e-9 {
		t.Errorf("TTS cost = %v, want 0.015", got)
	}
	if got := calculateCost(store.RuntimeTarget{}, translate.Usage{AudioSeconds: 5, Characters: 100}); got != 0 {
		t.Errorf("cost without currency = %v, want 0", got)
	}
}

func TestInboundKindDispatch(t *testing.T) {
	cases := []struct {
		apiSchema string
		want      apischema.Kind
	}{
		{apischema.ChatCompletions, apischema.KindLLM},
		{apischema.Responses, apischema.KindLLM},
		{apischema.Messages, apischema.KindLLM},
		{apischema.Interactions, apischema.KindLLM},
		{apischema.AudioTranscriptions, apischema.KindASR},
		{apischema.AudioSpeech, apischema.KindTTS},
	}
	for _, c := range cases {
		if got := inboundKind(c.apiSchema); got != c.want {
			t.Errorf("inboundKind(%q) = %q, want %q", c.apiSchema, got, c.want)
		}
	}
	defer func() {
		if recover() == nil {
			t.Error("inboundKind on unknown api_schema should panic")
		}
	}()
	inboundKind("audio.translations")
}

func TestRequestBodyLimit(t *testing.T) {
	cfg := config.GatewayConfig{MaxBodyBytes: 10, AudioMaxBodyBytes: 100}
	if got := requestBodyLimit(cfg, apischema.KindLLM); got != 10 {
		t.Errorf("llm body limit = %d, want 10", got)
	}
	for _, kind := range []apischema.Kind{apischema.KindASR, apischema.KindTTS} {
		if got := requestBodyLimit(cfg, kind); got != 100 {
			t.Errorf("%s body limit = %d, want 100", kind, got)
		}
	}
}

func TestAudioResponseContentType(t *testing.T) {
	cases := []struct {
		upstream, format string
		want             string
	}{
		{"audio/wav", "mp3", "audio/wav"},
		{"", "mp3", "audio/mpeg"},
		{"", "opus", "audio/ogg"},
		{"", "aac", "audio/aac"},
		{"", "flac", "audio/flac"},
		{"", "wav", "audio/wav"},
		{"", "pcm", "audio/pcm"},
		{"", "", "audio/mpeg"},
		{"audio/custom", "", "audio/custom"},
	}
	for _, c := range cases {
		got := audioResponseContentType(apischema.AudioSpeech, c.upstream, c.format)
		if got != c.want {
			t.Errorf("audioResponseContentType(%q, %q) = %q, want %q", c.upstream, c.format, got, c.want)
		}
	}
}

func TestIsStreamingTTSResponse(t *testing.T) {
	cases := []struct {
		stream         bool
		transferEncode []string
		want           bool
	}{
		{true, nil, true},
		{false, []string{"chunked"}, true},
		{false, []string{"Chunked"}, true},
		{false, []string{"identity"}, false},
		{false, nil, false},
	}
	for _, c := range cases {
		if got := isStreamingTTSResponse(c.stream, c.transferEncode); got != c.want {
			t.Errorf("isStreamingTTSResponse(%v, %v) = %v, want %v", c.stream, c.transferEncode, got, c.want)
		}
	}
}
