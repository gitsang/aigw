// Package apischema is the single source of truth for the API schemas
// (inbound/upstream wire shapes) supported by the gateway.
package apischema

// Kind groups API schemas that share the same translation path.
type Kind string

const (
	KindLLM Kind = "llm"
	KindASR Kind = "asr"
	KindTTS Kind = "tts"
)

// API schema ids.
const (
	ChatCompletions     = "chat.completions"
	Responses           = "responses"
	Messages            = "messages"
	Interactions        = "interactions"
	AudioTranscriptions = "audio.transcriptions"
	AudioSpeech         = "audio.speech"
)

// Spec describes one API schema.
type Spec struct {
	ID              string `json:"id"`
	Label           string `json:"label"`
	Kind            Kind   `json:"kind"`
	DefaultEndpoint string `json:"default_endpoint"`
	DefaultEnabled  bool   `json:"default_enabled"`
	BillingUnit     string `json:"billing_unit"` // token | second | character
}

var specs = []Spec{
	{ChatCompletions, "Chat Completions", KindLLM, "/v1/chat/completions", true, "token"},
	{Responses, "Responses", KindLLM, "/v1/responses", true, "token"},
	{Messages, "Messages", KindLLM, "/v1/messages", true, "token"},
	{Interactions, "Interactions", KindLLM, "/v1beta/interactions", true, "token"},
	{AudioTranscriptions, "Audio Transcriptions", KindASR, "/v1/audio/transcriptions", false, "second"},
	{AudioSpeech, "Audio Speech", KindTTS, "/v1/audio/speech", false, "character"},
}

// All returns a copy of the registry so callers cannot mutate it.
func All() []Spec {
	out := make([]Spec, len(specs))
	copy(out, specs)
	return out
}

// IDs returns every registered api_schema id in registry order.
func IDs() []string {
	out := make([]string, len(specs))
	for i, s := range specs {
		out[i] = s.ID
	}
	return out
}

// Lookup returns the spec for id, reporting whether it is registered.
func Lookup(id string) (Spec, bool) {
	for _, s := range specs {
		if s.ID == id {
			return s, true
		}
	}
	return Spec{}, false
}

// MustLookup returns the spec for id and panics when id is not registered.
func MustLookup(id string) Spec {
	s, ok := Lookup(id)
	if !ok {
		panic("apischema: unknown api_schema " + id)
	}
	return s
}

// CanTranslate reports whether inbound can be translated to upstream,
// which requires both to be registered and to share the same Kind.
func CanTranslate(inbound, upstream string) bool {
	in, ok := Lookup(inbound)
	if !ok {
		return false
	}
	up, ok := Lookup(upstream)
	if !ok {
		return false
	}
	return in.Kind == up.Kind
}
