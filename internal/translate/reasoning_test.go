package translate

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/gitsang/aigw/pkg/sse"
)

func jsonMap(t *testing.T, b []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("invalid JSON %s: %v", b, err)
	}
	return m
}

func TestChatRequestPreservesReasoningContent(t *testing.T) {
	body := []byte(`{
		"model": "deepseek-flash",
		"messages": [
			{"role": "user", "content": "hi"},
			{"role": "assistant", "content": "", "reasoning_content": "thinking hard", "tool_calls": [
				{"id": "call_1", "type": "function", "function": {"name": "lookup", "arguments": "{}"}}
			]},
			{"role": "tool", "tool_call_id": "call_1", "content": "result"}
		],
		"tools": [{"type": "function", "function": {"name": "lookup", "parameters": {"type": "object"}}}]
	}`)
	req, err := ParseRequest(APIChat, body)
	if err != nil {
		t.Fatalf("ParseRequest: %v", err)
	}
	if req.Messages[1].Reasoning != "thinking hard" {
		t.Fatalf("Request.Messages[1].Reasoning = %q", req.Messages[1].Reasoning)
	}
	out, err := BuildUpstreamRequest(APIChat, req, "deepseek-flash")
	if err != nil {
		t.Fatalf("BuildUpstreamRequest: %v", err)
	}
	m := jsonMap(t, out)
	msgs := m["messages"].([]any)
	assistant := msgs[1].(map[string]any)
	if assistant["reasoning_content"] != "thinking hard" {
		t.Fatalf("built assistant message missing reasoning_content: %v", assistant)
	}
	// Other schemas carry the reasoning as their native block/item.
	outMsgs, err := BuildUpstreamRequest(APIMessages, req, "deepseek-flash")
	if err != nil {
		t.Fatalf("BuildUpstreamRequest(messages): %v", err)
	}
	blocks := jsonMap(t, outMsgs)["messages"].([]any)[1].(map[string]any)["content"].([]any)
	foundThinking := false
	for _, raw := range blocks {
		b := raw.(map[string]any)
		if b["type"] == "thinking" && b["thinking"] == "thinking hard" {
			foundThinking = true
		}
	}
	if !foundThinking {
		t.Fatalf("messages assistant blocks missing thinking block: %v", blocks)
	}
	outResp, err := BuildUpstreamRequest(APIResponses, req, "deepseek-flash")
	if err != nil {
		t.Fatalf("BuildUpstreamRequest(responses): %v", err)
	}
	items := jsonMap(t, outResp)["input"].([]any)
	foundReasoning := false
	for _, raw := range items {
		item := raw.(map[string]any)
		if item["type"] == "reasoning" {
			parts := item["content"].([]any)
			for _, p := range parts {
				part := p.(map[string]any)
				if part["type"] == "reasoning_text" && part["text"] == "thinking hard" {
					foundReasoning = true
				}
			}
		}
	}
	if !foundReasoning {
		t.Fatalf("responses input missing reasoning item: %v", items)
	}
}

func TestRequestsParseNativeReasoning(t *testing.T) {
	msgBody := []byte(`{
		"model": "deepseek-flash",
		"max_tokens": 128,
		"messages": [
			{"role": "assistant", "content": [
				{"type": "thinking", "thinking": "from anthropic"},
				{"type": "text", "text": "answer"}
			]}
		]
	}`)
	req, err := ParseRequest(APIMessages, msgBody)
	if err != nil {
		t.Fatalf("ParseRequest(messages): %v", err)
	}
	if req.Messages[0].Reasoning != "from anthropic" {
		t.Fatalf("messages reasoning = %q", req.Messages[0].Reasoning)
	}
	chat, err := BuildUpstreamRequest(APIChat, req, "deepseek-flash")
	if err != nil {
		t.Fatalf("BuildUpstreamRequest(chat): %v", err)
	}
	if got := jsonMap(t, chat)["messages"].([]any)[0].(map[string]any)["reasoning_content"]; got != "from anthropic" {
		t.Fatalf("chat reasoning_content = %v", got)
	}

	respBody := []byte(`{
		"model": "deepseek-flash",
		"input": [
			{"type": "reasoning", "content": [{"type": "reasoning_text", "text": "from responses"}]},
			{"type": "message", "role": "assistant", "content": [{"type": "output_text", "text": "answer"}]}
		]
	}`)
	req, err = ParseRequest(APIResponses, respBody)
	if err != nil {
		t.Fatalf("ParseRequest(responses): %v", err)
	}
	if len(req.Messages) != 1 || req.Messages[0].Reasoning != "from responses" {
		t.Fatalf("responses messages = %+v", req.Messages)
	}
	chat, err = BuildUpstreamRequest(APIChat, req, "deepseek-flash")
	if err != nil {
		t.Fatalf("BuildUpstreamRequest(chat): %v", err)
	}
	if got := jsonMap(t, chat)["messages"].([]any)[0].(map[string]any)["reasoning_content"]; got != "from responses" {
		t.Fatalf("chat reasoning_content = %v", got)
	}
}

func TestResponsePreservesReasoning(t *testing.T) {
	body := []byte(`{
		"id": "chatcmpl-1",
		"object": "chat.completion",
		"created": 1,
		"model": "deepseek-flash",
		"choices": [{"index": 0, "finish_reason": "stop", "message": {
			"role": "assistant", "content": "answer", "reasoning_content": "the chain"
		}}],
		"usage": {"prompt_tokens": 3, "completion_tokens": 5, "total_tokens": 8,
			"completion_tokens_details": {"reasoning_tokens": 2}}
	}`)
	resp, err := ParseResponse(APIChat, body)
	if err != nil {
		t.Fatalf("ParseResponse: %v", err)
	}
	if resp.Reasoning != "the chain" {
		t.Fatalf("Response.Reasoning = %q", resp.Reasoning)
	}
	if resp.Usage.ReasoningTokens != 2 {
		t.Fatalf("Response.Usage.ReasoningTokens = %d", resp.Usage.ReasoningTokens)
	}

	chat, err := BuildResponse(APIChat, resp, "deepseek-flash")
	if err != nil {
		t.Fatalf("BuildResponse(chat): %v", err)
	}
	m := jsonMap(t, chat)
	msg := m["choices"].([]any)[0].(map[string]any)["message"].(map[string]any)
	if msg["reasoning_content"] != "the chain" {
		t.Fatalf("chat message reasoning_content = %v", msg)
	}
	details := m["usage"].(map[string]any)["completion_tokens_details"].(map[string]any)
	if details["reasoning_tokens"].(float64) != 2 {
		t.Fatalf("chat usage details = %v", details)
	}

	msgs, err := BuildResponse(APIMessages, resp, "deepseek-flash")
	if err != nil {
		t.Fatalf("BuildResponse(messages): %v", err)
	}
	blocks := jsonMap(t, msgs)["content"].([]any)
	if blocks[0].(map[string]any)["type"] != "thinking" || blocks[0].(map[string]any)["thinking"] != "the chain" {
		t.Fatalf("messages content = %v", blocks)
	}

	responses, err := BuildResponse(APIResponses, resp, "deepseek-flash")
	if err != nil {
		t.Fatalf("BuildResponse(responses): %v", err)
	}
	output := jsonMap(t, responses)["output"].([]any)
	if output[0].(map[string]any)["type"] != "reasoning" {
		t.Fatalf("responses output = %v", output)
	}

	parsedResp, err := ParseResponse(APIResponses, responses)
	if err != nil {
		t.Fatalf("ParseResponse(responses): %v", err)
	}
	if parsedResp.Reasoning != "the chain" || parsedResp.Content != "answer" {
		t.Fatalf("parsed responses = %+v", parsedResp)
	}
}

func collectEvents(t *testing.T, c *StreamConverter, events ...sse.Event) []sse.Event {
	t.Helper()
	var out []sse.Event
	for _, ev := range events {
		got, err := c.Feed(ev)
		if err != nil {
			t.Fatalf("Feed: %v", err)
		}
		out = append(out, got...)
	}
	return out
}

func TestChatStreamReasoningToChat(t *testing.T) {
	c := NewStreamConverter(APIChat, APIChat, "deepseek-flash")
	out := collectEvents(t, c,
		sse.Event{Data: []byte(`{"id":"chatcmpl-1","created":1,"choices":[{"index":0,"delta":{"role":"assistant","reasoning_content":"step 1"}}]}`)},
		sse.Event{Data: []byte(`{"id":"chatcmpl-1","created":1,"choices":[{"index":0,"delta":{"reasoning_content":" step 2"}}]}`)},
		sse.Event{Data: []byte(`{"id":"chatcmpl-1","created":1,"choices":[{"index":0,"delta":{"content":"answer"}}]}`)},
		sse.Event{Data: []byte(`{"id":"chatcmpl-1","created":1,"choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":2,"total_tokens":3,"completion_tokens_details":{"reasoning_tokens":2}}}`)},
		sse.Event{Data: []byte(`[DONE]`)},
	)
	var reasoning, content strings.Builder
	for _, ev := range out {
		if string(ev.Data) == "[DONE]" {
			continue
		}
		var chunk map[string]any
		if err := json.Unmarshal(ev.Data, &chunk); err != nil {
			t.Fatalf("invalid chunk %s: %v", ev.Data, err)
		}
		choices, _ := chunk["choices"].([]any)
		if len(choices) == 0 {
			continue
		}
		delta := choices[0].(map[string]any)["delta"].(map[string]any)
		if s, ok := delta["reasoning_content"].(string); ok {
			reasoning.WriteString(s)
		}
		if s, ok := delta["content"].(string); ok {
			content.WriteString(s)
		}
	}
	if reasoning.String() != "step 1 step 2" {
		t.Fatalf("stream reasoning = %q", reasoning.String())
	}
	if content.String() != "answer" {
		t.Fatalf("stream content = %q", content.String())
	}
	if c.Usage().ReasoningTokens != 2 {
		t.Fatalf("stream usage reasoning tokens = %d", c.Usage().ReasoningTokens)
	}
}

func TestChatStreamReasoningToMessages(t *testing.T) {
	c := NewStreamConverter(APIChat, APIMessages, "deepseek-flash")
	out := collectEvents(t, c,
		sse.Event{Data: []byte(`{"id":"chatcmpl-1","created":1,"choices":[{"index":0,"delta":{"reasoning_content":"step"}}]}`)},
		sse.Event{Data: []byte(`{"id":"chatcmpl-1","created":1,"choices":[{"index":0,"delta":{"content":"answer"},"finish_reason":"stop"}]}`)},
		sse.Event{Data: []byte(`[DONE]`)},
	)
	var seen []string
	var thinking strings.Builder
	for _, ev := range out {
		if ev.Event != "" {
			seen = append(seen, ev.Event)
		}
		if ev.Event == "content_block_delta" {
			m := jsonMap(t, ev.Data)
			delta := m["delta"].(map[string]any)
			if delta["type"] == "thinking_delta" {
				thinking.WriteString(delta["thinking"].(string))
			}
		}
	}
	if thinking.String() != "step" {
		t.Fatalf("thinking_delta = %q", thinking.String())
	}
	joined := strings.Join(seen, ",")
	if !strings.Contains(joined, "content_block_start,content_block_delta,content_block_stop") {
		t.Fatalf("unexpected message events: %s", joined)
	}
	if strings.Count(joined, "content_block_stop") != 2 {
		t.Fatalf("expected thinking and text blocks to be stopped once each: %s", joined)
	}
}

func TestChatStreamReasoningToResponses(t *testing.T) {
	c := NewStreamConverter(APIChat, APIResponses, "deepseek-flash")
	out := collectEvents(t, c,
		sse.Event{Data: []byte(`{"id":"chatcmpl-1","created":1,"choices":[{"index":0,"delta":{"reasoning_content":"step"}}]}`)},
		sse.Event{Data: []byte(`{"id":"chatcmpl-1","created":1,"choices":[{"index":0,"delta":{"content":"answer"},"finish_reason":"stop"}]}`)},
		sse.Event{Data: []byte(`[DONE]`)},
	)
	var types []string
	for _, ev := range out {
		types = append(types, ev.Event)
	}
	joined := strings.Join(types, ",")
	for _, want := range []string{"response.reasoning_text.delta", "response.reasoning_text.done", "response.output_text.delta", "response.completed"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %s in %s", want, joined)
		}
	}
	last := out[len(out)-1]
	completed := jsonMap(t, last.Data)["response"].(map[string]any)
	output := completed["output"].([]any)
	if output[0].(map[string]any)["type"] != "reasoning" || output[1].(map[string]any)["type"] != "message" {
		t.Fatalf("output order = %v", output)
	}
}

func TestMessagesStreamReasoningToChat(t *testing.T) {
	c := NewStreamConverter(APIMessages, APIChat, "deepseek-flash")
	out := collectEvents(t, c,
		sse.Event{Event: "message_start", Data: []byte(`{"type":"message_start","message":{"id":"msg_1","usage":{"input_tokens":1}}}`)},
		sse.Event{Event: "content_block_start", Data: []byte(`{"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":""}}`)},
		sse.Event{Event: "content_block_delta", Data: []byte(`{"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"step"}}`)},
		sse.Event{Event: "content_block_stop", Data: []byte(`{"type":"content_block_stop","index":0}`)},
		sse.Event{Event: "content_block_start", Data: []byte(`{"type":"content_block_start","index":1,"content_block":{"type":"text","text":""}}`)},
		sse.Event{Event: "content_block_delta", Data: []byte(`{"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"answer"}}`)},
		sse.Event{Event: "message_delta", Data: []byte(`{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":2}}`)},
		sse.Event{Event: "message_stop", Data: []byte(`{"type":"message_stop"}`)},
	)
	var reasoning, content strings.Builder
	for _, ev := range out {
		if string(ev.Data) == "[DONE]" {
			continue
		}
		var chunk map[string]any
		if err := json.Unmarshal(ev.Data, &chunk); err != nil {
			t.Fatalf("invalid chunk %s: %v", ev.Data, err)
		}
		choices, _ := chunk["choices"].([]any)
		if len(choices) == 0 {
			continue
		}
		delta := choices[0].(map[string]any)["delta"].(map[string]any)
		if s, ok := delta["reasoning_content"].(string); ok {
			reasoning.WriteString(s)
		}
		if s, ok := delta["content"].(string); ok {
			content.WriteString(s)
		}
	}
	if reasoning.String() != "step" {
		t.Fatalf("reasoning_content = %q", reasoning.String())
	}
	if content.String() != "answer" {
		t.Fatalf("content = %q", content.String())
	}
}

func TestResponsesStreamReasoningToChat(t *testing.T) {
	c := NewStreamConverter(APIResponses, APIChat, "deepseek-flash")
	out := collectEvents(t, c,
		sse.Event{Event: "response.reasoning_text.delta", Data: []byte(`{"type":"response.reasoning_text.delta","delta":"step"}`)},
		sse.Event{Event: "response.output_text.delta", Data: []byte(`{"type":"response.output_text.delta","delta":"answer"}`)},
		sse.Event{Event: "response.completed", Data: []byte(`{"type":"response.completed","response":{"id":"resp_1","status":"completed","output":[],"usage":{"input_tokens":1,"output_tokens":2,"total_tokens":3,"output_tokens_details":{"reasoning_tokens":1}}}}`)},
	)
	var reasoning, content strings.Builder
	for _, ev := range out {
		if string(ev.Data) == "[DONE]" {
			continue
		}
		var chunk map[string]any
		if err := json.Unmarshal(ev.Data, &chunk); err != nil {
			t.Fatalf("invalid chunk %s: %v", ev.Data, err)
		}
		choices, _ := chunk["choices"].([]any)
		if len(choices) == 0 {
			continue
		}
		delta := choices[0].(map[string]any)["delta"].(map[string]any)
		if s, ok := delta["reasoning_content"].(string); ok {
			reasoning.WriteString(s)
		}
		if s, ok := delta["content"].(string); ok {
			content.WriteString(s)
		}
	}
	if reasoning.String() != "step" {
		t.Fatalf("reasoning_content = %q", reasoning.String())
	}
	if content.String() != "answer" {
		t.Fatalf("content = %q", content.String())
	}
}
