package apischema

import (
	"encoding/json"
	"testing"
)

func TestAllRegistryComplete(t *testing.T) {
	all := All()
	if len(all) != 6 {
		t.Fatalf("len(All()) = %d, want 6", len(all))
	}
	want := []struct {
		id       string
		kind     Kind
		endpoint string
		enabled  bool
		unit     string
	}{
		{ChatCompletions, KindLLM, "/v1/chat/completions", true, "token"},
		{Responses, KindLLM, "/v1/responses", true, "token"},
		{Messages, KindLLM, "/v1/messages", true, "token"},
		{Interactions, KindLLM, "/v1beta/interactions", true, "token"},
		{AudioTranscriptions, KindASR, "/v1/audio/transcriptions", false, "second"},
		{AudioSpeech, KindTTS, "/v1/audio/speech", false, "character"},
	}
	for i, w := range want {
		got := all[i]
		if got.ID != w.id || got.Kind != w.kind || got.DefaultEndpoint != w.endpoint ||
			got.DefaultEnabled != w.enabled || got.BillingUnit != w.unit || got.Label == "" {
			t.Errorf("spec[%d] = %+v, want id=%s kind=%s endpoint=%s enabled=%v unit=%s",
				i, got, w.id, w.kind, w.endpoint, w.enabled, w.unit)
		}
	}

	ids := IDs()
	if len(ids) != len(want) {
		t.Fatalf("len(IDs()) = %d, want %d", len(ids), len(want))
	}
	for i, w := range want {
		if ids[i] != w.id {
			t.Errorf("IDs()[%d] = %q, want %q", i, ids[i], w.id)
		}
	}
}

func TestAllReturnsCopy(t *testing.T) {
	all := All()
	all[0].ID = "mutated"
	all[0].Kind = KindTTS
	if got, _ := Lookup(ChatCompletions); got.ID != ChatCompletions || got.Kind != KindLLM {
		t.Errorf("registry mutated through All(): %+v", got)
	}

	ids := IDs()
	ids[0] = "mutated"
	if got := IDs()[0]; got != ChatCompletions {
		t.Errorf("IDs()[0] = %q after caller mutation, want %q", got, ChatCompletions)
	}
}

func TestLookupAndMustLookup(t *testing.T) {
	spec, ok := Lookup(AudioTranscriptions)
	if !ok {
		t.Fatal("Lookup(audio.transcriptions) not found")
	}
	if spec.Kind != KindASR {
		t.Errorf("Kind = %q, want %q", spec.Kind, KindASR)
	}

	if _, ok := Lookup("audio.translations"); ok {
		t.Error("Lookup(audio.translations) should miss")
	}
	if _, ok := Lookup(""); ok {
		t.Error(`Lookup("") should miss`)
	}

	if got := MustLookup(AudioSpeech); got.ID != AudioSpeech {
		t.Errorf("MustLookup(audio.speech).ID = %q, want %q", got.ID, AudioSpeech)
	}
	defer func() {
		if recover() == nil {
			t.Error("MustLookup on unknown id should panic")
		}
	}()
	MustLookup("nope")
}

func TestSpecJSONTags(t *testing.T) {
	body, err := json.Marshal(MustLookup(AudioTranscriptions))
	if err != nil {
		t.Fatalf("marshal spec: %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("unmarshal spec: %v", err)
	}
	for _, key := range []string{"id", "label", "kind", "default_endpoint", "default_enabled", "billing_unit"} {
		if _, ok := got[key]; !ok {
			t.Errorf("marshalled spec %s is missing key %q", body, key)
		}
	}
	if len(got) != 6 {
		t.Errorf("marshalled spec %s has %d keys, want 6", body, len(got))
	}
}

func TestCanTranslate(t *testing.T) {
	cases := []struct {
		inbound, upstream string
		want              bool
	}{
		{ChatCompletions, ChatCompletions, true},
		{ChatCompletions, Responses, true},
		{Messages, Interactions, true},
		{AudioTranscriptions, AudioTranscriptions, true},
		{AudioSpeech, AudioSpeech, true},
		{ChatCompletions, AudioTranscriptions, false},
		{AudioTranscriptions, AudioSpeech, false},
		{AudioSpeech, ChatCompletions, false},
		{ChatCompletions, "audio.translations", false},
		{"audio.translations", AudioTranscriptions, false},
	}
	for _, c := range cases {
		if got := CanTranslate(c.inbound, c.upstream); got != c.want {
			t.Errorf("CanTranslate(%q, %q) = %v, want %v", c.inbound, c.upstream, got, c.want)
		}
	}
}
