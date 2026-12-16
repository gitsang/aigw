package translate

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// parseAudioSpeechRequest decodes an OpenAI style JSON speech request.
func parseAudioSpeechRequest(body []byte) (TTSRequest, error) {
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		return TTSRequest{}, fmt.Errorf("invalid JSON: %w", err)
	}
	req := TTSRequest{
		Model:          stringValue(m["model"]),
		Input:          stringValue(m["input"]),
		Voice:          stringValue(m["voice"]),
		Instructions:   stringValue(m["instructions"]),
		ResponseFormat: stringValue(m["response_format"]),
		Speed:          floatPtr(m["speed"]),
		Stream:         boolValue(m["stream"]),
	}
	if strings.TrimSpace(req.Model) == "" {
		return TTSRequest{}, ErrEmptyModel
	}
	if req.Input == "" {
		return TTSRequest{}, errors.New("input is required")
	}
	return req, nil
}

// buildAudioSpeechRequest encodes the speech request with the upstream model
// name. Unset optional fields are omitted.
func buildAudioSpeechRequest(req TTSRequest, upstreamModel string) ([]byte, string, error) {
	model := upstreamModel
	if model == "" {
		model = req.Model
	}
	payload := map[string]any{"model": model, "input": req.Input}
	if req.Voice != "" {
		payload["voice"] = req.Voice
	}
	if req.Instructions != "" {
		payload["instructions"] = req.Instructions
	}
	if req.ResponseFormat != "" {
		payload["response_format"] = req.ResponseFormat
	}
	if req.Speed != nil {
		payload["speed"] = *req.Speed
	}
	if req.Stream {
		payload["stream"] = true
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, "", err
	}
	return body, "application/json", nil
}

// parseAudioSpeechResponse wraps the upstream binary audio payload. The
// upstream Content-Type wins; when it is missing, the request's response_format
// names the container.
func parseAudioSpeechResponse(body []byte, contentType, responseFormat string) (TTSResponse, error) {
	ct := strings.TrimSpace(contentType)
	if ct == "" {
		ct = ttsContentType(responseFormat)
	}
	if ct == "" {
		ct = "audio/mpeg" // OpenAI defaults to mp3
	}
	return TTSResponse{Audio: body, ContentType: ct}, nil
}

// buildAudioSpeechResponse returns the binary audio payload with its content
// type, defaulting to audio/mpeg when the upstream did not name one.
func buildAudioSpeechResponse(resp TTSResponse) ([]byte, string, error) {
	ct := strings.TrimSpace(resp.ContentType)
	if ct == "" {
		ct = "audio/mpeg"
	}
	return resp.Audio, ct, nil
}
