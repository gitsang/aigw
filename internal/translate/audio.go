package translate

import (
	"fmt"
	"strings"

	"github.com/gitsang/aigw/internal/apischema"
)

// ASRRequest is the inbound/upstream-independent transcription request.
type ASRRequest struct {
	Model          string
	Audio          []byte // replayable: every attempt re-encodes it
	Filename       string
	Language       string
	Prompt         string
	ResponseFormat string // json | text | srt | vtt | verbose_json
	Temperature    *float64
}

type ASRSegment struct {
	Start float64
	End   float64
	Text  string
}

type ASRResponse struct {
	Text        string
	Segments    []ASRSegment
	Language    string
	Duration    float64 // seconds
	Usage       Usage
	Raw         []byte // upstream bytes verbatim (text/srt/vtt responses)
	ContentType string
}

// TTSRequest is the inbound/upstream-independent speech request.
type TTSRequest struct {
	Model          string
	Input          string
	Voice          string
	Instructions   string
	ResponseFormat string // mp3 | opus | aac | flac | wav | pcm
	Speed          *float64
	Stream         bool
}

// Usage reports the usage of the request for billing. Characters counts runes
// rather than bytes, so multi-byte text is charged per character.
func (r TTSRequest) Usage() Usage {
	return Usage{Characters: int64(len([]rune(r.Input)))}
}

type TTSResponse struct {
	Audio       []byte
	ContentType string
	Usage       Usage
}

// asrCodec is the transcription wire format of one api_schema.
type asrCodec struct {
	parseRequest  func(body []byte, contentType string) (ASRRequest, error)
	buildRequest  func(req ASRRequest, upstreamModel string) ([]byte, string, error)
	parseResponse func(body []byte, contentType string) (ASRResponse, error)
	buildResponse func(resp ASRResponse, responseFormat string) ([]byte, string, error)
}

// ttsCodec is the speech wire format of one api_schema.
type ttsCodec struct {
	parseRequest  func(body []byte) (TTSRequest, error)
	buildRequest  func(req TTSRequest, upstreamModel string) ([]byte, string, error)
	parseResponse func(body []byte, contentType, responseFormat string) (TTSResponse, error)
	buildResponse func(resp TTSResponse) ([]byte, string, error)
}

var asrCodecs = map[string]asrCodec{
	apischema.AudioTranscriptions: {
		parseRequest:  parseAudioTranscriptionsRequest,
		buildRequest:  buildAudioTranscriptionsRequest,
		parseResponse: parseAudioTranscriptionsResponse,
		buildResponse: buildAudioTranscriptionsResponse,
	},
}

var ttsCodecs = map[string]ttsCodec{
	apischema.AudioSpeech: {
		parseRequest:  parseAudioSpeechRequest,
		buildRequest:  buildAudioSpeechRequest,
		parseResponse: parseAudioSpeechResponse,
		buildResponse: buildAudioSpeechResponse,
	},
}

func asrCodecFor(apiSchema string) (asrCodec, error) {
	if codec, ok := asrCodecs[apiSchema]; ok {
		return codec, nil
	}
	return asrCodec{}, audioCodecError(apiSchema, apischema.KindASR)
}

func ttsCodecFor(apiSchema string) (ttsCodec, error) {
	if codec, ok := ttsCodecs[apiSchema]; ok {
		return codec, nil
	}
	return ttsCodec{}, audioCodecError(apiSchema, apischema.KindTTS)
}

// audioCodecError explains why apiSchema has no audio codec: either the id is
// unknown or it belongs to another kind.
func audioCodecError(apiSchema string, want apischema.Kind) error {
	spec, ok := apischema.Lookup(apiSchema)
	if !ok {
		return fmt.Errorf("unsupported api_schema %q", apiSchema)
	}
	return fmt.Errorf("api_schema %q has kind %q, want %q", apiSchema, spec.Kind, want)
}

// ParseASRRequest decodes an inbound transcription request.
func ParseASRRequest(apiSchema string, body []byte, contentType string) (ASRRequest, error) {
	codec, err := asrCodecFor(apiSchema)
	if err != nil {
		return ASRRequest{}, err
	}
	return codec.parseRequest(body, contentType)
}

// BuildASRRequest encodes a transcription request for the upstream, rewriting
// the model to upstreamModel.
func BuildASRRequest(apiSchema string, req ASRRequest, upstreamModel string) (body []byte, contentType string, err error) {
	codec, err := asrCodecFor(apiSchema)
	if err != nil {
		return nil, "", err
	}
	return codec.buildRequest(req, upstreamModel)
}

// ParseASRResponse decodes an upstream transcription response.
func ParseASRResponse(apiSchema string, body []byte, contentType string) (ASRResponse, error) {
	codec, err := asrCodecFor(apiSchema)
	if err != nil {
		return ASRResponse{}, err
	}
	return codec.parseResponse(body, contentType)
}

// BuildASRResponse encodes a transcription response in the requested
// response_format.
func BuildASRResponse(apiSchema string, resp ASRResponse, responseFormat string) (body []byte, contentType string, err error) {
	codec, err := asrCodecFor(apiSchema)
	if err != nil {
		return nil, "", err
	}
	return codec.buildResponse(resp, responseFormat)
}

// ParseTTSRequest decodes an inbound speech request.
func ParseTTSRequest(apiSchema string, body []byte) (TTSRequest, error) {
	codec, err := ttsCodecFor(apiSchema)
	if err != nil {
		return TTSRequest{}, err
	}
	return codec.parseRequest(body)
}

// BuildTTSRequest encodes a speech request for the upstream, rewriting the
// model to upstreamModel.
func BuildTTSRequest(apiSchema string, req TTSRequest, upstreamModel string) (body []byte, contentType string, err error) {
	codec, err := ttsCodecFor(apiSchema)
	if err != nil {
		return nil, "", err
	}
	return codec.buildRequest(req, upstreamModel)
}

// ParseTTSResponse wraps an upstream binary audio payload. The optional
// responseFormat exists so callers that only have what the spec signature
// carries (apiSchema, body, contentType) keep compiling and still work, while
// the gateway can pass the request's response_format to infer ContentType when
// the upstream omits it. With neither, ContentType falls back to audio/mpeg.
func ParseTTSResponse(apiSchema string, body []byte, contentType string, responseFormat ...string) (TTSResponse, error) {
	codec, err := ttsCodecFor(apiSchema)
	if err != nil {
		return TTSResponse{}, err
	}
	format := ""
	if len(responseFormat) > 0 {
		format = responseFormat[0]
	}
	return codec.parseResponse(body, contentType, format)
}

// BuildTTSResponse returns the binary audio payload and its content type.
func BuildTTSResponse(apiSchema string, resp TTSResponse) (body []byte, contentType string, err error) {
	codec, err := ttsCodecFor(apiSchema)
	if err != nil {
		return nil, "", err
	}
	return codec.buildResponse(resp)
}

// ttsContentType maps a TTS response_format to its audio MIME type.
func ttsContentType(responseFormat string) string {
	switch strings.ToLower(strings.TrimSpace(responseFormat)) {
	case "mp3":
		return "audio/mpeg"
	case "opus":
		return "audio/ogg"
	case "aac":
		return "audio/aac"
	case "flac":
		return "audio/flac"
	case "wav":
		return "audio/wav"
	case "pcm":
		return "audio/pcm"
	}
	return ""
}

func floatValue(v any) float64 {
	if f, ok := v.(float64); ok {
		return f
	}
	return 0
}
