package translate

import (
	"bytes"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"strings"
	"testing"

	"github.com/gitsang/aigw/internal/apischema"
)

func buildMultipartBody(t *testing.T, fields map[string]string, filename string, audio []byte) ([]byte, string) {
	t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	for name, value := range fields {
		if err := writer.WriteField(name, value); err != nil {
			t.Fatalf("WriteField(%q): %v", name, err)
		}
	}
	if audio != nil {
		part, err := writer.CreateFormFile("file", filename)
		if err != nil {
			t.Fatalf("CreateFormFile: %v", err)
		}
		if _, err := part.Write(audio); err != nil {
			t.Fatalf("write file part: %v", err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	return buf.Bytes(), writer.FormDataContentType()
}

// multipartFields reads every part of a multipart body, split into text fields
// and the raw bytes of the file part.
func multipartFields(t *testing.T, body []byte, contentType string) (map[string]string, string, []byte) {
	t.Helper()
	_, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		t.Fatalf("ParseMediaType(%q): %v", contentType, err)
	}
	reader := multipart.NewReader(bytes.NewReader(body), params["boundary"])
	fields := map[string]string{}
	var filename string
	var audio []byte
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("NextPart: %v", err)
		}
		data, err := io.ReadAll(part)
		if err != nil {
			t.Fatalf("read part %q: %v", part.FormName(), err)
		}
		part.Close()
		if part.FormName() == "file" {
			filename = part.FileName()
			audio = data
			continue
		}
		fields[part.FormName()] = string(data)
	}
	return fields, filename, audio
}

func TestASRRequestRoundTrip(t *testing.T) {
	audio := []byte("\x00\x01\x02RIFF-not-reencoded\xff")
	body, contentType := buildMultipartBody(t, map[string]string{
		"model":           "whisper-large-v3",
		"language":        "en",
		"prompt":          "hello",
		"response_format": "verbose_json",
		"temperature":     "0.2",
	}, "clip.mp3", audio)

	req, err := ParseASRRequest(apischema.AudioTranscriptions, body, contentType)
	if err != nil {
		t.Fatalf("ParseASRRequest: %v", err)
	}
	if req.Model != "whisper-large-v3" || req.Filename != "clip.mp3" || req.Language != "en" ||
		req.Prompt != "hello" || req.ResponseFormat != "verbose_json" {
		t.Errorf("parsed request = %+v", req)
	}
	if !bytes.Equal(req.Audio, audio) {
		t.Errorf("Audio = %q, want %q", req.Audio, audio)
	}
	if req.Temperature == nil || *req.Temperature != 0.2 {
		t.Errorf("Temperature = %v, want 0.2", req.Temperature)
	}

	built, builtCT, err := BuildASRRequest(apischema.AudioTranscriptions, req, "upstream-whisper")
	if err != nil {
		t.Fatalf("BuildASRRequest: %v", err)
	}
	fields, filename, builtAudio := multipartFields(t, built, builtCT)
	if fields["model"] != "upstream-whisper" {
		t.Errorf("built model = %q, want %q", fields["model"], "upstream-whisper")
	}
	if !bytes.Equal(builtAudio, audio) {
		t.Errorf("built audio = %q, want verbatim %q", builtAudio, audio)
	}
	if filename != "clip.mp3" {
		t.Errorf("built filename = %q, want clip.mp3", filename)
	}
	// Round trip the built body back through the parser.
	roundTrip, err := ParseASRRequest(apischema.AudioTranscriptions, built, builtCT)
	if err != nil {
		t.Fatalf("ParseASRRequest(built): %v", err)
	}
	if roundTrip.Model != "upstream-whisper" || roundTrip.Language != "en" || roundTrip.Prompt != "hello" ||
		roundTrip.ResponseFormat != "verbose_json" || roundTrip.Filename != "clip.mp3" {
		t.Errorf("round trip request = %+v", roundTrip)
	}
	if !bytes.Equal(roundTrip.Audio, audio) {
		t.Errorf("round trip audio changed")
	}
	if roundTrip.Temperature == nil || *roundTrip.Temperature != 0.2 {
		t.Errorf("round trip Temperature = %v, want 0.2", roundTrip.Temperature)
	}
}

func TestBuildASRRequestOmitsEmptyOptionalFields(t *testing.T) {
	built, builtCT, err := BuildASRRequest(apischema.AudioTranscriptions, ASRRequest{
		Model: "whisper-1",
		Audio: []byte("abc"),
	}, "up-model")
	if err != nil {
		t.Fatalf("BuildASRRequest: %v", err)
	}
	fields, _, audio := multipartFields(t, built, builtCT)
	if fields["model"] != "up-model" {
		t.Errorf("model = %q, want up-model", fields["model"])
	}
	for _, name := range []string{"language", "prompt", "response_format", "temperature"} {
		if _, ok := fields[name]; ok {
			t.Errorf("field %q should be omitted, got %q", name, fields[name])
		}
	}
	if string(audio) != "abc" {
		t.Errorf("audio = %q, want abc", audio)
	}
}

func TestParseASRRequestErrors(t *testing.T) {
	audio := []byte("abc")
	cases := []struct {
		name        string
		fields      map[string]string
		audio       []byte
		contentType string
		body        []byte
	}{
		{name: "missing model", fields: map[string]string{"language": "en"}, audio: audio},
		{name: "missing file", fields: map[string]string{"model": "whisper-1"}},
		{name: "invalid temperature", fields: map[string]string{"model": "whisper-1", "temperature": "hot"}, audio: audio},
		{name: "non multipart", contentType: "application/json", body: []byte(`{"model":"whisper-1"}`)},
		{name: "missing boundary", contentType: "multipart/form-data"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			body, contentType := c.body, c.contentType
			if body == nil && c.contentType == "" {
				body, contentType = buildMultipartBody(t, c.fields, "a.mp3", c.audio)
			}
			if _, err := ParseASRRequest(apischema.AudioTranscriptions, body, contentType); err == nil {
				t.Fatal("ParseASRRequest succeeded, want error")
			}
		})
	}
}

func TestParseASRResponseJSON(t *testing.T) {
	body := []byte(`{
		"task": "transcribe",
		"language": "english",
		"duration": 5.5,
		"text": "hello world",
		"segments": [
			{"id": 0, "start": 0.0, "end": 1.5, "text": "hello"},
			{"id": 1, "start": 1.5, "end": 3.25, "text": "world"}
		]
	}`)
	resp, err := ParseASRResponse(apischema.AudioTranscriptions, body, "application/json")
	if err != nil {
		t.Fatalf("ParseASRResponse: %v", err)
	}
	if resp.Text != "hello world" || resp.Language != "english" || resp.Duration != 5.5 {
		t.Errorf("resp = %+v", resp)
	}
	if resp.ContentType != "application/json" {
		t.Errorf("ContentType = %q, want application/json", resp.ContentType)
	}
	if resp.Usage.AudioSeconds != 5.5 {
		t.Errorf("Usage.AudioSeconds = %v, want 5.5", resp.Usage.AudioSeconds)
	}
	if len(resp.Segments) != 2 {
		t.Fatalf("len(Segments) = %d, want 2", len(resp.Segments))
	}
	if resp.Segments[1].Start != 1.5 || resp.Segments[1].End != 3.25 || resp.Segments[1].Text != "world" {
		t.Errorf("Segments[1] = %+v", resp.Segments[1])
	}
	if len(resp.Raw) != 0 {
		t.Errorf("Raw = %q, want empty for JSON responses", resp.Raw)
	}

	jsonBody, ct, err := BuildASRResponse(apischema.AudioTranscriptions, resp, "json")
	if err != nil {
		t.Fatalf("BuildASRResponse(json): %v", err)
	}
	if ct != "application/json" {
		t.Errorf("json ContentType = %q, want application/json", ct)
	}
	var simple map[string]any
	if err := json.Unmarshal(jsonBody, &simple); err != nil {
		t.Fatalf("unmarshal json body: %v", err)
	}
	if simple["text"] != "hello world" || len(simple) != 1 {
		t.Errorf("json body = %s", jsonBody)
	}

	verboseBody, ct, err := BuildASRResponse(apischema.AudioTranscriptions, resp, "verbose_json")
	if err != nil {
		t.Fatalf("BuildASRResponse(verbose_json): %v", err)
	}
	if ct != "application/json" {
		t.Errorf("verbose_json ContentType = %q, want application/json", ct)
	}
	var verbose struct {
		Task     string  `json:"task"`
		Text     string  `json:"text"`
		Language string  `json:"language"`
		Duration float64 `json:"duration"`
		Segments []struct {
			ID    int     `json:"id"`
			Start float64 `json:"start"`
			End   float64 `json:"end"`
			Text  string  `json:"text"`
		} `json:"segments"`
	}
	if err := json.Unmarshal(verboseBody, &verbose); err != nil {
		t.Fatalf("unmarshal verbose_json body: %v", err)
	}
	if verbose.Text != "hello world" || verbose.Language != "english" || verbose.Duration != 5.5 || verbose.Task != "transcribe" {
		t.Errorf("verbose_json = %+v", verbose)
	}
	if len(verbose.Segments) != 2 || verbose.Segments[1].ID != 1 || verbose.Segments[1].End != 3.25 || verbose.Segments[1].Text != "world" {
		t.Errorf("verbose_json segments = %+v", verbose.Segments)
	}
}

func TestParseASRResponseUsageSecondsWins(t *testing.T) {
	body := []byte(`{"text":"hi","duration":2.5,"usage":{"type":"duration","seconds":7.25}}`)
	resp, err := ParseASRResponse(apischema.AudioTranscriptions, body, "application/json; charset=utf-8")
	if err != nil {
		t.Fatalf("ParseASRResponse: %v", err)
	}
	if resp.Duration != 7.25 {
		t.Errorf("Duration = %v, want usage.seconds 7.25", resp.Duration)
	}
	if resp.Usage.AudioSeconds != 7.25 {
		t.Errorf("Usage.AudioSeconds = %v, want 7.25", resp.Usage.AudioSeconds)
	}

	jsonBody, _, err := BuildASRResponse(apischema.AudioTranscriptions, resp, "verbose_json")
	if err != nil {
		t.Fatalf("BuildASRResponse: %v", err)
	}
	var verbose struct {
		Duration float64 `json:"duration"`
	}
	if err := json.Unmarshal(jsonBody, &verbose); err != nil {
		t.Fatalf("unmarshal verbose_json: %v", err)
	}
	if verbose.Duration != 7.25 {
		t.Errorf("built duration = %v, want 7.25", verbose.Duration)
	}
}

func TestASRResponseRawTextAndSubtitles(t *testing.T) {
	cases := []struct {
		name        string
		format      string
		contentType string
		body        string
		wantCT      string
		wantText    string
	}{
		{name: "text", format: "text", contentType: "text/plain; charset=utf-8", body: "hello world", wantCT: "text/plain; charset=utf-8", wantText: "hello world"},
		{name: "srt", format: "srt", contentType: "application/x-subrip", body: "1\n00:00:00,000 --> 00:00:01,000\nhello\n", wantCT: "application/x-subrip"},
		{name: "vtt", format: "vtt", contentType: "text/vtt", body: "WEBVTT\n\n00:00.000 --> 00:01.000\nhello\n", wantCT: "text/vtt"},
		{name: "text without upstream content type", format: "text", contentType: "", body: "plain", wantCT: "text/plain; charset=utf-8", wantText: "plain"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resp, err := ParseASRResponse(apischema.AudioTranscriptions, []byte(c.body), c.contentType)
			if err != nil {
				t.Fatalf("ParseASRResponse: %v", err)
			}
			if string(resp.Raw) != c.body {
				t.Errorf("Raw = %q, want %q", resp.Raw, c.body)
			}
			if resp.ContentType != c.contentType {
				t.Errorf("ContentType = %q, want %q", resp.ContentType, c.contentType)
			}
			if resp.Text != c.wantText {
				t.Errorf("Text = %q, want %q", resp.Text, c.wantText)
			}

			body, ct, err := BuildASRResponse(apischema.AudioTranscriptions, resp, c.format)
			if err != nil {
				t.Fatalf("BuildASRResponse(%s): %v", c.format, err)
			}
			if string(body) != c.body {
				t.Errorf("built body = %q, want verbatim %q", body, c.body)
			}
			if ct != c.wantCT {
				t.Errorf("built ContentType = %q, want %q", ct, c.wantCT)
			}
		})
	}
}

func TestASRResponseUnsupportedFormat(t *testing.T) {
	if _, _, err := BuildASRResponse(apischema.AudioTranscriptions, ASRResponse{Text: "x"}, "docx"); err == nil {
		t.Fatal("BuildASRResponse(docx) succeeded, want error")
	}
}

func TestTTSRequestRoundTrip(t *testing.T) {
	body := []byte(`{
		"model": "tts-1",
		"input": "hello world",
		"voice": "alloy",
		"instructions": "speak slowly",
		"response_format": "opus",
		"speed": 1.25,
		"stream": true
	}`)
	req, err := ParseTTSRequest(apischema.AudioSpeech, body)
	if err != nil {
		t.Fatalf("ParseTTSRequest: %v", err)
	}
	if req.Model != "tts-1" || req.Input != "hello world" || req.Voice != "alloy" ||
		req.Instructions != "speak slowly" || req.ResponseFormat != "opus" || !req.Stream {
		t.Errorf("parsed request = %+v", req)
	}
	if req.Speed == nil || *req.Speed != 1.25 {
		t.Errorf("Speed = %v, want 1.25", req.Speed)
	}

	built, ct, err := BuildTTSRequest(apischema.AudioSpeech, req, "upstream-tts")
	if err != nil {
		t.Fatalf("BuildTTSRequest: %v", err)
	}
	if ct != "application/json" {
		t.Errorf("ContentType = %q, want application/json", ct)
	}
	var payload map[string]any
	if err := json.Unmarshal(built, &payload); err != nil {
		t.Fatalf("unmarshal built body: %v", err)
	}
	if payload["model"] != "upstream-tts" {
		t.Errorf("built model = %v, want upstream-tts", payload["model"])
	}
	for key, want := range map[string]any{
		"input":           "hello world",
		"voice":           "alloy",
		"instructions":    "speak slowly",
		"response_format": "opus",
		"speed":           1.25,
		"stream":          true,
	} {
		if payload[key] != want {
			t.Errorf("built %s = %v, want %v", key, payload[key], want)
		}
	}

	roundTrip, err := ParseTTSRequest(apischema.AudioSpeech, built)
	if err != nil {
		t.Fatalf("ParseTTSRequest(built): %v", err)
	}
	if roundTrip.Model != "upstream-tts" || roundTrip.Input != "hello world" || roundTrip.Voice != "alloy" ||
		roundTrip.Instructions != "speak slowly" || roundTrip.ResponseFormat != "opus" || !roundTrip.Stream {
		t.Errorf("round trip request = %+v", roundTrip)
	}
	if roundTrip.Speed == nil || *roundTrip.Speed != 1.25 {
		t.Errorf("round trip Speed = %v, want 1.25", roundTrip.Speed)
	}
}

func TestBuildTTSRequestOmitsUnsetFields(t *testing.T) {
	built, _, err := BuildTTSRequest(apischema.AudioSpeech, TTSRequest{
		Model: "tts-1",
		Input: "hi",
	}, "upstream")
	if err != nil {
		t.Fatalf("BuildTTSRequest: %v", err)
	}
	var payload map[string]any
	if err := json.Unmarshal(built, &payload); err != nil {
		t.Fatalf("unmarshal built body: %v", err)
	}
	if len(payload) != 2 || payload["model"] != "upstream" || payload["input"] != "hi" {
		t.Errorf("built payload = %v, want only model and input", payload)
	}
}

func TestParseTTSRequestErrors(t *testing.T) {
	for _, body := range []string{
		`{"input":"hi"}`,
		`{"model":"tts-1"}`,
		`not json`,
		`[]`,
	} {
		if _, err := ParseTTSRequest(apischema.AudioSpeech, []byte(body)); err == nil {
			t.Errorf("ParseTTSRequest(%s) succeeded, want error", body)
		}
	}
}

func TestTTSRequestUsageCountsRunes(t *testing.T) {
	req := TTSRequest{Input: "你好, world"}
	usage := req.Usage()
	if usage.Characters != 9 {
		t.Errorf("Usage().Characters = %d, want 9 runes", usage.Characters)
	}
	if got := (TTSRequest{}).Usage().Characters; got != 0 {
		t.Errorf("empty input Characters = %d, want 0", got)
	}
}

func TestParseTTSResponseContentType(t *testing.T) {
	audio := []byte{0xff, 0xfb, 0x90, 0x00}
	cases := []struct {
		name        string
		contentType string
		formats     []string
		wantCT      string
	}{
		{name: "upstream content type wins", contentType: "audio/wav", formats: []string{"mp3"}, wantCT: "audio/wav"},
		{name: "infer mp3", formats: []string{"mp3"}, wantCT: "audio/mpeg"},
		{name: "infer opus", formats: []string{"opus"}, wantCT: "audio/ogg"},
		{name: "infer aac", formats: []string{"aac"}, wantCT: "audio/aac"},
		{name: "infer flac", formats: []string{"flac"}, wantCT: "audio/flac"},
		{name: "infer wav", formats: []string{"wav"}, wantCT: "audio/wav"},
		{name: "infer pcm", formats: []string{"pcm"}, wantCT: "audio/pcm"},
		{name: "unknown format falls back", formats: []string{"xyz"}, wantCT: "audio/mpeg"},
		{name: "no content type and no format", wantCT: "audio/mpeg"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resp, err := ParseTTSResponse(apischema.AudioSpeech, audio, c.contentType, c.formats...)
			if err != nil {
				t.Fatalf("ParseTTSResponse: %v", err)
			}
			if resp.ContentType != c.wantCT {
				t.Errorf("ContentType = %q, want %q", resp.ContentType, c.wantCT)
			}
			if !bytes.Equal(resp.Audio, audio) {
				t.Errorf("Audio = %v, want verbatim %v", resp.Audio, audio)
			}
		})
	}

	built, ct, err := BuildTTSResponse(apischema.AudioSpeech, TTSResponse{Audio: audio})
	if err != nil {
		t.Fatalf("BuildTTSResponse: %v", err)
	}
	if ct != "audio/mpeg" {
		t.Errorf("default built ContentType = %q, want audio/mpeg", ct)
	}
	if !bytes.Equal(built, audio) {
		t.Errorf("built audio = %v, want verbatim %v", built, audio)
	}

	built, ct, err = BuildTTSResponse(apischema.AudioSpeech, TTSResponse{Audio: audio, ContentType: "audio/ogg"})
	if err != nil {
		t.Fatalf("BuildTTSResponse(audio/ogg): %v", err)
	}
	if ct != "audio/ogg" || !bytes.Equal(built, audio) {
		t.Errorf("built = %q, %v, want audio/ogg and verbatim audio", ct, built)
	}
}

func TestAudioCodecRejectsUnknownAndCrossKindAPISchema(t *testing.T) {
	schemas := []string{"audio.translations", "", apischema.ChatCompletions, apischema.AudioSpeech}
	body, contentType := buildMultipartBody(t, map[string]string{"model": "whisper-1"}, "a.mp3", []byte("abc"))

	for _, schema := range schemas {
		if _, err := ParseASRRequest(schema, body, contentType); err == nil {
			t.Errorf("ParseASRRequest(%q) succeeded, want error", schema)
		}
		if _, _, err := BuildASRRequest(schema, ASRRequest{Model: "m", Audio: []byte("abc")}, "up"); err == nil {
			t.Errorf("BuildASRRequest(%q) succeeded, want error", schema)
		}
		if _, err := ParseASRResponse(schema, []byte(`{"text":"hi"}`), "application/json"); err == nil {
			t.Errorf("ParseASRResponse(%q) succeeded, want error", schema)
		}
		if _, _, err := BuildASRResponse(schema, ASRResponse{Text: "hi"}, "json"); err == nil {
			t.Errorf("BuildASRResponse(%q) succeeded, want error", schema)
		}
	}

	speechSchemas := []string{"audio.translations", "", apischema.ChatCompletions, apischema.AudioTranscriptions}
	for _, schema := range speechSchemas {
		if _, err := ParseTTSRequest(schema, []byte(`{"model":"tts-1","input":"hi"}`)); err == nil {
			t.Errorf("ParseTTSRequest(%q) succeeded, want error", schema)
		}
		if _, _, err := BuildTTSRequest(schema, TTSRequest{Model: "m", Input: "hi"}, "up"); err == nil {
			t.Errorf("BuildTTSRequest(%q) succeeded, want error", schema)
		}
		if _, err := ParseTTSResponse(schema, []byte("abc"), "audio/mpeg"); err == nil {
			t.Errorf("ParseTTSResponse(%q) succeeded, want error", schema)
		}
		if _, _, err := BuildTTSResponse(schema, TTSResponse{Audio: []byte("abc")}); err == nil {
			t.Errorf("BuildTTSResponse(%q) succeeded, want error", schema)
		}
	}

	// Error messages distinguish unknown ids from cross-kind ids.
	if _, err := ParseASRRequest("audio.translations", body, contentType); err == nil || !strings.Contains(err.Error(), "unsupported api_schema") {
		t.Errorf("unknown api_schema error = %v, want unsupported api_schema", err)
	}
	if _, err := ParseASRRequest(apischema.AudioSpeech, body, contentType); err == nil || !strings.Contains(err.Error(), "kind") {
		t.Errorf("cross-kind api_schema error = %v, want kind mismatch", err)
	}
}
