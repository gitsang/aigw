package translate

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"strconv"
	"strings"
)

// parseAudioTranscriptionsRequest decodes an OpenAI style multipart
// transcription request. Unknown fields are ignored so new upstream options do
// not break parsing.
func parseAudioTranscriptionsRequest(body []byte, contentType string) (ASRRequest, error) {
	mediaType, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		return ASRRequest{}, fmt.Errorf("invalid Content-Type %q: %w", contentType, err)
	}
	if mediaType != "multipart/form-data" {
		return ASRRequest{}, fmt.Errorf("audio.transcriptions requires multipart/form-data, got %q", mediaType)
	}
	boundary := params["boundary"]
	if boundary == "" {
		return ASRRequest{}, errors.New("multipart/form-data boundary is required")
	}

	reader := multipart.NewReader(bytes.NewReader(body), boundary)
	var req ASRRequest
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return ASRRequest{}, fmt.Errorf("invalid multipart body: %w", err)
		}
		data, err := io.ReadAll(part)
		name := part.FormName()
		part.Close()
		if err != nil {
			return ASRRequest{}, fmt.Errorf("read multipart field %q: %w", name, err)
		}
		switch name {
		case "model":
			req.Model = strings.TrimSpace(string(data))
		case "file":
			req.Audio = data
			req.Filename = part.FileName()
		case "language":
			req.Language = string(data)
		case "prompt":
			req.Prompt = string(data)
		case "response_format":
			req.ResponseFormat = strings.TrimSpace(string(data))
		case "temperature":
			raw := strings.TrimSpace(string(data))
			temperature, err := strconv.ParseFloat(raw, 64)
			if err != nil {
				return ASRRequest{}, fmt.Errorf("invalid temperature %q", raw)
			}
			req.Temperature = &temperature
		default:
		}
	}
	if req.Model == "" {
		return ASRRequest{}, ErrEmptyModel
	}
	if len(req.Audio) == 0 {
		return ASRRequest{}, errors.New("file is required")
	}
	return req, nil
}

// buildAudioTranscriptionsRequest re-encodes the request as multipart with the
// upstream model name. The audio bytes are written verbatim.
func buildAudioTranscriptionsRequest(req ASRRequest, upstreamModel string) ([]byte, string, error) {
	model := upstreamModel
	if model == "" {
		model = req.Model
	}
	filename := req.Filename
	if filename == "" {
		filename = "audio"
	}

	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	if err := writer.WriteField("model", model); err != nil {
		return nil, "", err
	}
	file, err := writer.CreateFormFile("file", filename)
	if err != nil {
		return nil, "", err
	}
	if _, err := file.Write(req.Audio); err != nil {
		return nil, "", err
	}
	for _, field := range []struct{ name, value string }{
		{"language", req.Language},
		{"prompt", req.Prompt},
		{"response_format", req.ResponseFormat},
	} {
		if field.value == "" {
			continue
		}
		if err := writer.WriteField(field.name, field.value); err != nil {
			return nil, "", err
		}
	}
	if req.Temperature != nil {
		if err := writer.WriteField("temperature", strconv.FormatFloat(*req.Temperature, 'f', -1, 64)); err != nil {
			return nil, "", err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), writer.FormDataContentType(), nil
}

// parseAudioTranscriptionsResponse decodes an upstream transcription response.
// JSON and verbose_json carry text, segments and duration; text, srt and vtt
// are kept verbatim in Raw.
func parseAudioTranscriptionsResponse(body []byte, contentType string) (ASRResponse, error) {
	mediaType, _, _ := mime.ParseMediaType(contentType)
	resp := ASRResponse{ContentType: contentType}
	if mediaType == "application/json" || mediaType == "text/json" {
		if err := parseTranscriptionJSON(body, &resp); err != nil {
			return ASRResponse{}, err
		}
		return resp, nil
	}
	// Some providers omit Content-Type, so try JSON before treating the payload
	// as plain text or subtitles.
	if mediaType == "" && json.Valid(bytes.TrimSpace(body)) {
		if err := parseTranscriptionJSON(body, &resp); err != nil {
			return ASRResponse{}, err
		}
		return resp, nil
	}
	resp.Raw = body
	if subtitleFormat(body) == "" {
		resp.Text = string(body)
	}
	return resp, nil
}

func parseTranscriptionJSON(body []byte, resp *ASRResponse) error {
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		return fmt.Errorf("invalid JSON response: %w", err)
	}
	resp.Text = stringValue(m["text"])
	resp.Language = stringValue(m["language"])
	// usage.seconds wins over verbose_json duration when both are present.
	duration := 0.0
	if usage, ok := m["usage"].(map[string]any); ok {
		duration = floatValue(usage["seconds"])
	}
	if duration == 0 {
		duration = floatValue(m["duration"])
	}
	resp.Duration = duration
	resp.Usage.AudioSeconds = duration
	segments, _ := m["segments"].([]any)
	for _, raw := range segments {
		segment, _ := raw.(map[string]any)
		resp.Segments = append(resp.Segments, ASRSegment{
			Start: floatValue(segment["start"]),
			End:   floatValue(segment["end"]),
			Text:  stringValue(segment["text"]),
		})
	}
	return nil
}

// subtitleFormat reports whether body looks like SRT or VTT subtitles.
func subtitleFormat(body []byte) string {
	trimmed := bytes.TrimSpace(body)
	if bytes.HasPrefix(trimmed, []byte("WEBVTT")) {
		return "vtt"
	}
	if bytes.Contains(trimmed, []byte("-->")) {
		return "srt"
	}
	return ""
}

// buildAudioTranscriptionsResponse encodes the response in the requested
// response_format.
func buildAudioTranscriptionsResponse(resp ASRResponse, responseFormat string) ([]byte, string, error) {
	switch strings.ToLower(strings.TrimSpace(responseFormat)) {
	case "text", "srt", "vtt":
		if len(resp.Raw) > 0 {
			return resp.Raw, transcriptionRawContentType(resp.ContentType), nil
		}
		return []byte(resp.Text), "text/plain; charset=utf-8", nil
	case "", "json":
		body, err := json.Marshal(map[string]any{"text": resp.Text})
		if err != nil {
			return nil, "", err
		}
		return body, "application/json", nil
	case "verbose_json":
		segments := make([]map[string]any, 0, len(resp.Segments))
		for i, segment := range resp.Segments {
			segments = append(segments, map[string]any{
				"id": i, "start": segment.Start, "end": segment.End, "text": segment.Text,
			})
		}
		body, err := json.Marshal(map[string]any{
			"task":     "transcribe",
			"text":     resp.Text,
			"language": resp.Language,
			"duration": resp.Duration,
			"segments": segments,
		})
		if err != nil {
			return nil, "", err
		}
		return body, "application/json", nil
	default:
		return nil, "", fmt.Errorf("unsupported transcription response_format %q", responseFormat)
	}
}

// transcriptionRawContentType keeps the upstream content type of a raw
// response unless it claims JSON, where plain text is the right answer.
func transcriptionRawContentType(contentType string) string {
	if strings.TrimSpace(contentType) == "" {
		return "text/plain; charset=utf-8"
	}
	if mediaType, _, err := mime.ParseMediaType(contentType); err == nil && strings.HasSuffix(mediaType, "json") {
		return "text/plain; charset=utf-8"
	}
	return contentType
}
