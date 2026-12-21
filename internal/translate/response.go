package translate

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

func ParseResponse(apiSchema string, body []byte) (Response, error) {
	switch apiSchema {
	case APIChat:
		return parseChatResponse(body)
	case APIResponses:
		return parseResponsesResponse(body)
	case APIMessages:
		return parseMessagesResponse(body)
	case APIInteractions:
		return parseInteractionsResponse(body)
	default:
		return Response{}, fmt.Errorf("unsupported api_schema %q", apiSchema)
	}
}

func parseInteractionsResponse(body []byte) (Response, error) {
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		return Response{}, fmt.Errorf("invalid JSON response: %w", err)
	}
	out := Response{
		ID:      stringValue(m["id"]),
		Model:   stringValue(m["model"]),
		Created: parseRFC3339(m["created"]),
	}
	if out.Created == 0 {
		out.Created = time.Now().Unix()
	}
	if usage, ok := m["usage"].(map[string]any); ok {
		out.Usage = Usage{
			PromptTokens:     intValue(usage["total_input_tokens"]),
			CompletionTokens: intValue(usage["total_output_tokens"]),
			TotalTokens:      intValue(usage["total_tokens"]),
			CacheReadTokens:  intValue(usage["total_cached_tokens"]),
		}
	}
	steps, _ := m["steps"].([]any)
	for _, raw := range steps {
		step, _ := raw.(map[string]any)
		switch stringValue(step["type"]) {
		case "model_output":
			out.Content += interactionsContentText(step["content"])
		case "function_call":
			out.ToolCalls = append(out.ToolCalls, ToolCall{
				ID:        stringValue(step["id"]),
				Type:      "function",
				Name:      stringValue(step["name"]),
				Arguments: interactionsArgumentsString(step["arguments"]),
			})
		default:
		}
	}
	if len(out.ToolCalls) > 0 {
		out.FinishReason = "tool_calls"
	} else if stringValue(m["status"]) == "incomplete" {
		out.FinishReason = "length"
	} else {
		out.FinishReason = "stop"
	}
	return out, nil
}

func parseRFC3339(v any) int64 {
	s, ok := v.(string)
	if !ok || s == "" {
		return 0
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05Z"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Unix()
		}
	}
	return 0
}

func parseChatResponse(body []byte) (Response, error) {
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		return Response{}, fmt.Errorf("invalid JSON response: %w", err)
	}
	out := Response{
		ID:      stringValue(m["id"]),
		Model:   stringValue(m["model"]),
		Created: int64(intValue(m["created"])),
	}
	if out.Created == 0 {
		out.Created = time.Now().Unix()
	}
	if usage, ok := m["usage"].(map[string]any); ok {
		out.Usage = Usage{
			PromptTokens:     intValue(usage["prompt_tokens"]),
			CompletionTokens: intValue(usage["completion_tokens"]),
			TotalTokens:      intValue(usage["total_tokens"]),
		}
		if details, ok := usage["prompt_tokens_details"].(map[string]any); ok {
			out.Usage.CacheReadTokens = intValue(details["cached_tokens"])
		}
		if details, ok := usage["completion_tokens_details"].(map[string]any); ok {
			out.Usage.ReasoningTokens = intValue(details["reasoning_tokens"])
		}
	}
	choices, _ := m["choices"].([]any)
	if len(choices) == 0 {
		return out, nil
	}
	choice, _ := choices[0].(map[string]any)
	out.FinishReason = stringValue(choice["finish_reason"])
	msg, _ := choice["message"].(map[string]any)
	out.Content = textContent(msg["content"])
	out.Reasoning = firstString(msg, "reasoning_content", "reasoning")
	if calls, ok := msg["tool_calls"].([]any); ok {
		for _, raw := range calls {
			c, _ := raw.(map[string]any)
			fn, _ := c["function"].(map[string]any)
			out.ToolCalls = append(out.ToolCalls, ToolCall{
				ID:        stringValue(c["id"]),
				Type:      "function",
				Name:      stringValue(fn["name"]),
				Arguments: stringValue(fn["arguments"]),
			})
		}
	}
	return out, nil
}

func parseResponsesResponse(body []byte) (Response, error) {
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		return Response{}, fmt.Errorf("invalid JSON response: %w", err)
	}
	out := Response{
		ID:      stringValue(m["id"]),
		Model:   stringValue(m["model"]),
		Created: int64(intValue(m["created_at"])),
	}
	if out.Created == 0 {
		out.Created = time.Now().Unix()
	}
	if usage, ok := m["usage"].(map[string]any); ok {
		out.Usage = Usage{
			PromptTokens:     intValue(usage["input_tokens"]),
			CompletionTokens: intValue(usage["output_tokens"]),
			TotalTokens:      intValue(usage["total_tokens"]),
		}
		out.Usage.CacheReadTokens = intValue(usage["cache_read_input_tokens"])
		out.Usage.CacheWriteTokens = intValue(usage["cache_creation_input_tokens"])
		if details, ok := usage["output_tokens_details"].(map[string]any); ok {
			out.Usage.ReasoningTokens = intValue(details["reasoning_tokens"])
		}
	}
	if status := stringValue(m["status"]); status == "incomplete" {
		out.FinishReason = "length"
	}
	if output, ok := m["output"].([]any); ok {
		for _, raw := range output {
			item, _ := raw.(map[string]any)
			switch stringValue(item["type"]) {
			case "reasoning":
				out.Reasoning += responsesReasoningText(item)
			case "message":
				content, _ := item["content"].([]any)
				for _, craw := range content {
					c, _ := craw.(map[string]any)
					if stringValue(c["type"]) == "output_text" {
						out.Content += stringValue(c["text"])
					}
				}
			case "function_call":
				out.ToolCalls = append(out.ToolCalls, ToolCall{
					ID:        stringValue(item["call_id"]),
					Type:      "function",
					Name:      stringValue(item["name"]),
					Arguments: stringValue(item["arguments"]),
				})
			}
		}
	}
	if len(out.ToolCalls) > 0 {
		out.FinishReason = "tool_calls"
	} else if out.FinishReason == "" {
		out.FinishReason = "stop"
	}
	return out, nil
}

func parseMessagesResponse(body []byte) (Response, error) {
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		return Response{}, fmt.Errorf("invalid JSON response: %w", err)
	}
	out := Response{
		ID:           stringValue(m["id"]),
		Model:        stringValue(m["model"]),
		Created:      time.Now().Unix(),
		FinishReason: messagesStopReason(stringValue(m["stop_reason"])),
	}
	if usage, ok := m["usage"].(map[string]any); ok {
		out.Usage = Usage{
			PromptTokens:     intValue(usage["input_tokens"]),
			CompletionTokens: intValue(usage["output_tokens"]),
		}
		out.Usage.TotalTokens = out.Usage.PromptTokens + out.Usage.CompletionTokens
		out.Usage.CacheReadTokens = intValue(usage["cache_read_input_tokens"])
		out.Usage.CacheWriteTokens = intValue(usage["cache_creation_input_tokens"])
	}
	if content, ok := m["content"].([]any); ok {
		for _, raw := range content {
			block, _ := raw.(map[string]any)
			switch stringValue(block["type"]) {
			case "text":
				out.Content += stringValue(block["text"])
			case "thinking":
				out.Reasoning += stringValue(block["thinking"])
			case "tool_use":
				out.ToolCalls = append(out.ToolCalls, ToolCall{
					ID:        stringValue(block["id"]),
					Type:      "function",
					Name:      stringValue(block["name"]),
					Arguments: jsonString(block["input"]),
				})
			}
		}
	}
	return out, nil
}

func messagesStopReason(stop string) string {
	switch stop {
	case "max_tokens":
		return "length"
	case "tool_use":
		return "tool_calls"
	case "stop_sequence", "end_turn", "":
		return "stop"
	default:
		return "stop"
	}
}

func upstreamStopReason(finish string) string {
	switch finish {
	case "length":
		return "max_tokens"
	case "tool_calls", "function_call":
		return "tool_use"
	default:
		return "end_turn"
	}
}

func BuildResponse(apiSchema string, r Response, requestedModel string) ([]byte, error) {
	if r.ID == "" {
		r.ID = randomID(apiSchema)
	}
	if r.Created == 0 {
		r.Created = time.Now().Unix()
	}
	model := requestedModel
	if model == "" {
		model = r.Model
	}
	switch apiSchema {
	case APIChat:
		return buildChatResponse(r, model)
	case APIResponses:
		return buildResponsesResponse(r, model)
	case APIMessages:
		return buildMessagesResponse(r, model)
	case APIInteractions:
		return buildInteractionsResponse(r, model)
	default:
		return nil, fmt.Errorf("unsupported api_schema %q", apiSchema)
	}
}

func buildInteractionsResponse(r Response, model string) ([]byte, error) {
	steps := []map[string]any{}
	if r.Content != "" || len(r.ToolCalls) == 0 {
		steps = append(steps, map[string]any{
			"type":    "model_output",
			"content": []map[string]any{{"type": "text", "text": r.Content}},
		})
	}
	for _, c := range r.ToolCalls {
		id := c.ID
		if id == "" {
			id = "call_" + randomSuffix()
		}
		steps = append(steps, map[string]any{
			"type": "function_call", "id": id, "name": c.Name,
			"arguments": interactionsArgumentsObject(c.Arguments),
		})
	}
	status := "completed"
	switch finishReason(r) {
	case "length":
		status = "incomplete"
	case "tool_calls":
		status = "requires_action"
	}
	created := time.Unix(r.Created, 0).UTC().Format(time.RFC3339)
	out := map[string]any{
		"id":      responseID(r.ID, APIInteractions),
		"object":  "interaction",
		"status":  status,
		"model":   model,
		"created": created,
		"updated": created,
		"steps":   steps,
		"usage": map[string]any{
			"total_input_tokens":  r.Usage.PromptTokens,
			"total_output_tokens": r.Usage.CompletionTokens,
			"total_tokens":        totalTokens(r.Usage),
			"total_cached_tokens": r.Usage.CacheReadTokens,
		},
	}
	return json.Marshal(out)
}

func finishReason(r Response) string {
	if len(r.ToolCalls) > 0 && r.FinishReason == "" {
		return "tool_calls"
	}
	if r.FinishReason == "" {
		return "stop"
	}
	return r.FinishReason
}

func buildChatResponse(r Response, model string) ([]byte, error) {
	message := map[string]any{"role": "assistant", "content": r.Content}
	if r.Reasoning != "" {
		message["reasoning_content"] = r.Reasoning
	}
	if len(r.ToolCalls) > 0 {
		if r.Content == "" {
			message["content"] = nil
		}
		calls := make([]map[string]any, 0, len(r.ToolCalls))
		for _, c := range r.ToolCalls {
			calls = append(calls, map[string]any{
				"id": c.ID, "type": "function",
				"function": map[string]any{"name": c.Name, "arguments": c.Arguments},
			})
		}
		message["tool_calls"] = calls
	}
	out := map[string]any{
		"id":      responseID(r.ID, APIChat),
		"object":  "chat.completion",
		"created": r.Created,
		"model":   model,
		"choices": []map[string]any{{
			"index": 0, "message": message, "finish_reason": finishReason(r), "logprobs": nil,
		}},
		"usage": map[string]any{
			"prompt_tokens":     r.Usage.PromptTokens,
			"completion_tokens": r.Usage.CompletionTokens,
			"total_tokens":      totalTokens(r.Usage),
			"completion_tokens_details": map[string]any{
				"reasoning_tokens": r.Usage.ReasoningTokens,
			},
		},
	}
	return json.Marshal(out)
}

func buildResponsesResponse(r Response, model string) ([]byte, error) {
	output := []map[string]any{}
	if r.Reasoning != "" {
		output = append(output, map[string]any{
			"id":     "rs_" + suffix(r.ID),
			"type":   "reasoning",
			"status": "completed",
			"content": []map[string]any{{
				"type": "reasoning_text", "text": r.Reasoning,
			}},
		})
	}
	if r.Content != "" {
		output = append(output, map[string]any{
			"id":     "msg_" + suffix(r.ID),
			"type":   "message",
			"status": "completed",
			"role":   "assistant",
			"content": []map[string]any{{
				"type": "output_text", "text": r.Content, "annotations": []any{},
			}},
		})
	}
	for _, c := range r.ToolCalls {
		output = append(output, map[string]any{
			"id": "fc_" + suffix(c.ID), "type": "function_call", "status": "completed",
			"call_id": c.ID, "name": c.Name, "arguments": c.Arguments,
		})
	}
	out := map[string]any{
		"id":         responseID(r.ID, APIResponses),
		"object":     "response",
		"created_at": r.Created,
		"status":     "completed",
		"model":      model,
		"output":     output,
		"usage": map[string]any{
			"input_tokens":  r.Usage.PromptTokens,
			"output_tokens": r.Usage.CompletionTokens,
			"total_tokens":  totalTokens(r.Usage),
			"output_tokens_details": map[string]any{
				"reasoning_tokens": r.Usage.ReasoningTokens,
			},
		},
	}
	return json.Marshal(out)
}

func buildMessagesResponse(r Response, model string) ([]byte, error) {
	content := []map[string]any{}
	if r.Reasoning != "" {
		content = append(content, map[string]any{"type": "thinking", "thinking": r.Reasoning})
	}
	if r.Content != "" || len(r.ToolCalls) == 0 {
		content = append(content, map[string]any{"type": "text", "text": r.Content})
	}
	for _, c := range r.ToolCalls {
		var input any = map[string]any{}
		if c.Arguments != "" {
			_ = json.Unmarshal([]byte(c.Arguments), &input)
		}
		content = append(content, map[string]any{
			"type": "tool_use", "id": c.ID, "name": c.Name, "input": input,
		})
	}
	out := map[string]any{
		"id":            responseID(r.ID, APIMessages),
		"type":          "message",
		"role":          "assistant",
		"model":         model,
		"content":       content,
		"stop_reason":   upstreamStopReason(finishReason(r)),
		"stop_sequence": nil,
		"usage": map[string]any{
			"input_tokens":  r.Usage.PromptTokens,
			"output_tokens": r.Usage.CompletionTokens,
		},
	}
	return json.Marshal(out)
}

func totalTokens(u Usage) int {
	if u.TotalTokens > 0 {
		return u.TotalTokens
	}
	return u.PromptTokens + u.CompletionTokens
}

func responseID(id, apiSchema string) string {
	prefix := "chatcmpl-"
	switch apiSchema {
	case APIResponses:
		prefix = "resp_"
	case APIMessages:
		prefix = "msg_"
	case APIInteractions:
		prefix = "v1_"
	}
	if strings.HasPrefix(id, prefix) {
		return id
	}
	return prefix + suffix(id)
}

func suffix(id string) string {
	if id == "" {
		return randomSuffix()
	}
	replacer := strings.NewReplacer("-", "", "_", "")
	if s := replacer.Replace(id); len(s) > 40 {
		return s[len(s)-40:]
	}
	return replacer.Replace(id)
}
