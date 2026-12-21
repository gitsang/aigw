package translate

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/gitsang/aigw/pkg/sse"
)

type StreamConverter struct {
	UpstreamAPISchema   string
	DownstreamAPISchema string
	Model               string

	id      string
	created int64
	usage   Usage
	finish  string

	text      strings.Builder
	reasoning strings.Builder
	tools     map[int]*ToolCall
	toolKeys  map[string]int
	nextTool  int

	started          bool
	finalized        bool
	textBlockIdx     int
	textOpen         bool
	thinkingBlockIdx int
	thinkingOpen     bool
	openBlocks       map[int]bool
	nextBlock        int
	blockForTool     map[int]int

	reasoningEmitted bool
	reasoningItemID  string
	hasReasoning     bool

	msgItemID     string
	textPart      bool
	textItemAdded bool

	interactNextStep    int
	interactTextStep    int
	interactTextOpen    bool
	interactTextEmitted bool
	interactStepForTool map[int]int
	interactOpenSteps   map[int]bool
}

func NewStreamConverter(upstreamAPISchema, downstreamAPISchema, model string) *StreamConverter {
	return &StreamConverter{
		UpstreamAPISchema:   upstreamAPISchema,
		DownstreamAPISchema: downstreamAPISchema,
		Model:               model,
		created:             time.Now().Unix(),
		tools:               map[int]*ToolCall{},
		toolKeys:            map[string]int{},
		blockForTool:        map[int]int{},
		openBlocks:          map[int]bool{},
		textBlockIdx:        -1,
		thinkingBlockIdx:    -1,
		reasoningItemID:     "rs_" + randomSuffix(),
		msgItemID:           "msg_" + randomSuffix(),
		interactTextStep:    -1,
		interactStepForTool: map[int]int{},
		interactOpenSteps:   map[int]bool{},
	}
}

func (c *StreamConverter) Feed(ev sse.Event) ([]sse.Event, error) {
	data := strings.TrimSpace(string(ev.Data))
	if data == "" {
		return nil, nil
	}
	if data == "[DONE]" {
		return c.finalize()
	}
	switch c.UpstreamAPISchema {
	case APIChat:
		return c.feedChat(data)
	case APIResponses:
		return c.feedResponses(ev.Event, data)
	case APIMessages:
		return c.feedMessages(ev.Event, data)
	case APIInteractions:
		return c.feedInteractions(ev.Event, data)
	default:
		return nil, fmt.Errorf("unsupported upstream api_schema %q", c.UpstreamAPISchema)
	}
}

func (c *StreamConverter) feedChat(data string) ([]sse.Event, error) {
	var chunk map[string]any
	if err := json.Unmarshal([]byte(data), &chunk); err != nil {
		return nil, fmt.Errorf("decode chat stream chunk: %w", err)
	}
	if id := stringValue(chunk["id"]); id != "" {
		c.id = id
	}
	if created := intValue(chunk["created"]); created > 0 {
		c.created = int64(created)
	}
	if usage, ok := chunk["usage"].(map[string]any); ok {
		c.usage = Usage{
			PromptTokens:     intValue(usage["prompt_tokens"]),
			CompletionTokens: intValue(usage["completion_tokens"]),
			TotalTokens:      intValue(usage["total_tokens"]),
		}
		if details, ok := usage["completion_tokens_details"].(map[string]any); ok {
			c.usage.ReasoningTokens = intValue(details["reasoning_tokens"])
		}
		if details, ok := usage["prompt_tokens_details"].(map[string]any); ok {
			c.usage.CacheReadTokens = intValue(details["cached_tokens"])
		}
	}
	choices, _ := chunk["choices"].([]any)
	if len(choices) == 0 {
		return nil, nil
	}
	choice, _ := choices[0].(map[string]any)
	if fr := stringValue(choice["finish_reason"]); fr != "" {
		c.finish = fr
	}
	delta, _ := choice["delta"].(map[string]any)
	var out []sse.Event
	if reasoning := firstString(delta, "reasoning_content", "reasoning"); reasoning != "" {
		evs, err := c.reasoningDelta(reasoning)
		if err != nil {
			return nil, err
		}
		out = append(out, evs...)
	}
	if content, ok := delta["content"].(string); ok && content != "" {
		evs, err := c.textDelta(content)
		if err != nil {
			return nil, err
		}
		out = append(out, evs...)
	}
	if calls, ok := delta["tool_calls"].([]any); ok {
		for _, raw := range calls {
			call, _ := raw.(map[string]any)
			idx := intValue(call["index"])
			fn, _ := call["function"].(map[string]any)
			id := stringValue(call["id"])
			name := stringValue(fn["name"])
			args := stringValue(fn["arguments"])
			if _, seen := c.tools[idx]; !seen {
				evs, err := c.toolStart(idx, id, name)
				if err != nil {
					return nil, err
				}
				out = append(out, evs...)
			}
			if args != "" {
				evs, err := c.toolArgs(idx, args)
				if err != nil {
					return nil, err
				}
				out = append(out, evs...)
			}
		}
	}
	return out, nil
}

func (c *StreamConverter) feedResponses(eventName, data string) ([]sse.Event, error) {
	var m map[string]any
	if err := json.Unmarshal([]byte(data), &m); err != nil {
		return nil, fmt.Errorf("decode responses stream event: %w", err)
	}
	typ := eventName
	if typ == "" {
		typ = stringValue(m["type"])
	}
	switch typ {
	case "response.created", "response.in_progress":
		if resp, ok := m["response"].(map[string]any); ok {
			c.absorbResponseObject(resp)
		}
	case "response.output_text.delta":
		if delta := stringValue(m["delta"]); delta != "" {
			return c.textDelta(delta)
		}
	case "response.reasoning_text.delta", "response.reasoning_summary_text.delta":
		if delta := stringValue(m["delta"]); delta != "" {
			return c.reasoningDelta(delta)
		}
	case "response.output_item.added":
		item, _ := m["item"].(map[string]any)
		if stringValue(item["type"]) == "function_call" {
			key := stringValue(item["id"])
			if key == "" {
				key = stringValue(item["call_id"])
			}
			idx, ok := c.toolKeys[key]
			if !ok {
				idx = c.nextTool
				c.nextTool++
				c.toolKeys[key] = idx
			}
			return c.toolStart(idx, stringValue(item["call_id"]), stringValue(item["name"]))
		}
	case "response.function_call_arguments.delta":
		key := stringValue(m["item_id"])
		idx, ok := c.toolKeys[key]
		if !ok {
			idx = c.nextTool
			c.nextTool++
			c.toolKeys[key] = idx
			evs, err := c.toolStart(idx, "", "")
			if err != nil {
				return nil, err
			}
			out, err := c.toolArgs(idx, stringValue(m["delta"]))
			return append(evs, out...), err
		}
		return c.toolArgs(idx, stringValue(m["delta"]))
	case "response.completed", "response.incomplete", "response.done":
		if resp, ok := m["response"].(map[string]any); ok {
			c.absorbResponseObject(resp)
			c.hydrateFromResponseObject(resp)
		}
		return c.finalize()
	case "response.failed", "error":
		msg := stringValue(m["message"])
		if msg == "" {
			if resp, ok := m["response"].(map[string]any); ok {
				if e, ok := resp["error"].(map[string]any); ok {
					msg = stringValue(e["message"])
				}
			}
		}
		return nil, fmt.Errorf("upstream response stream failed: %s", msg)
	}
	return nil, nil
}

func (c *StreamConverter) feedMessages(eventName, data string) ([]sse.Event, error) {
	var m map[string]any
	if err := json.Unmarshal([]byte(data), &m); err != nil {
		return nil, fmt.Errorf("decode messages stream event: %w", err)
	}
	typ := eventName
	if typ == "" {
		typ = stringValue(m["type"])
	}
	switch typ {
	case "message_start":
		if msg, ok := m["message"].(map[string]any); ok {
			if id := stringValue(msg["id"]); id != "" {
				c.id = id
			}
			if usage, ok := msg["usage"].(map[string]any); ok {
				c.usage.PromptTokens = intValue(usage["input_tokens"])
				if v := intValue(usage["output_tokens"]); v > 0 {
					c.usage.CompletionTokens = v
				}
				c.usage.CacheReadTokens = intValue(usage["cache_read_input_tokens"])
				c.usage.CacheWriteTokens = intValue(usage["cache_creation_input_tokens"])
			}
		}
	case "content_block_start":
		block, _ := m["content_block"].(map[string]any)
		if stringValue(block["type"]) == "tool_use" {
			idx := c.nextTool
			c.nextTool++
			upstreamIdx := intValue(m["index"])
			c.toolKeys[fmt.Sprintf("block-%d", upstreamIdx)] = idx
			return c.toolStart(idx, stringValue(block["id"]), stringValue(block["name"]))
		}
	case "content_block_delta":
		delta, _ := m["delta"].(map[string]any)
		switch stringValue(delta["type"]) {
		case "text_delta":
			return c.textDelta(stringValue(delta["text"]))
		case "thinking_delta":
			if thinking := stringValue(delta["thinking"]); thinking != "" {
				return c.reasoningDelta(thinking)
			}
		case "input_json_delta":
			upstreamIdx := intValue(m["index"])
			if idx, ok := c.toolKeys[fmt.Sprintf("block-%d", upstreamIdx)]; ok {
				return c.toolArgs(idx, stringValue(delta["partial_json"]))
			}
		}
	case "message_delta":
		delta, _ := m["delta"].(map[string]any)
		if stop := stringValue(delta["stop_reason"]); stop != "" {
			c.finish = messagesStopReason(stop)
		}
		if usage, ok := m["usage"].(map[string]any); ok {
			if v := intValue(usage["output_tokens"]); v > 0 {
				c.usage.CompletionTokens = v
			}
			if v := intValue(usage["input_tokens"]); v > 0 {
				c.usage.PromptTokens = v
			}
		}
	case "message_stop":
		return c.finalize()
	case "error":
		return nil, fmt.Errorf("upstream messages stream failed: %s", stringValue(m["message"]))
	}
	return nil, nil
}

func (c *StreamConverter) feedInteractions(eventName, data string) ([]sse.Event, error) {
	var m map[string]any
	if err := json.Unmarshal([]byte(data), &m); err != nil {
		return nil, fmt.Errorf("decode interactions stream event: %w", err)
	}
	typ := eventName
	if typ == "" {
		typ = stringValue(m["event_type"])
	}
	switch typ {
	case "interaction.created":
		if obj, ok := m["interaction"].(map[string]any); ok {
			c.absorbInteractionObject(obj)
			return c.hydrateFromInteractionObject(obj)
		}
	case "interaction.status_update":
	case "step.start":
		step, _ := m["step"].(map[string]any)
		if stringValue(step["type"]) == "function_call" {
			stepIdx := intValue(m["index"])
			key := fmt.Sprintf("step-%d", stepIdx)
			idx, ok := c.toolKeys[key]
			if !ok {
				idx = c.nextTool
				c.nextTool++
				c.toolKeys[key] = idx
			}
			id := stringValue(step["id"])
			if id == "" {
				id = "call_" + randomSuffix()
			}
			evs, err := c.toolStart(idx, id, stringValue(step["name"]))
			if err != nil {
				return nil, err
			}
			out := evs
			if args := interactionsArgumentsString(step["arguments"]); args != "" && args != "{}" {
				more, err := c.toolArgs(idx, args)
				if err != nil {
					return nil, err
				}
				out = append(out, more...)
			}
			return out, nil
		}
	case "step.delta":
		delta, _ := m["delta"].(map[string]any)
		stepIdx := intValue(m["index"])
		switch stringValue(delta["type"]) {
		case "text":
			if txt, ok := delta["text"].(string); ok && txt != "" {
				return c.textDelta(txt)
			}
		case "arguments_delta":
			key := fmt.Sprintf("step-%d", stepIdx)
			idx, ok := c.toolKeys[key]
			if !ok {
				idx = c.nextTool
				c.nextTool++
				c.toolKeys[key] = idx
				evs, err := c.toolStart(idx, "", "")
				if err != nil {
					return nil, err
				}
				more, err := c.toolArgs(idx, stringValue(delta["arguments"]))
				return append(evs, more...), err
			}
			return c.toolArgs(idx, stringValue(delta["arguments"]))
		}
	case "step.stop":
		if usage, ok := m["usage"].(map[string]any); ok {
			c.absorbInteractionUsage(usage)
		}
	case "interaction.completed":
		var out []sse.Event
		if obj, ok := m["interaction"].(map[string]any); ok {
			c.absorbInteractionObject(obj)
			evs, err := c.hydrateFromInteractionObject(obj)
			if err != nil {
				return nil, err
			}
			out = append(out, evs...)
		}
		evs, err := c.finalize()
		if err != nil {
			return nil, err
		}
		return append(out, evs...), nil
	case "done":
		return c.finalize()
	case "error":
		msg := stringValue(m["message"])
		if e, ok := m["error"].(map[string]any); ok {
			msg = stringValue(e["message"])
			if msg == "" {
				msg = stringValue(e["code"])
			}
		}
		if msg == "" {
			msg = "unknown upstream error"
		}
		return nil, fmt.Errorf("upstream interactions stream failed: %s", msg)
	}
	return nil, nil
}

func (c *StreamConverter) absorbInteractionObject(obj map[string]any) {
	if id := stringValue(obj["id"]); id != "" {
		c.id = id
	}
	if created := parseRFC3339(obj["created"]); created > 0 {
		c.created = created
	}
	if usage, ok := obj["usage"].(map[string]any); ok {
		c.absorbInteractionUsage(usage)
	}
	switch stringValue(obj["status"]) {
	case "incomplete", "cancelled":
		c.finish = "length"
	}
}

func (c *StreamConverter) absorbInteractionUsage(usage map[string]any) {
	c.usage = Usage{
		PromptTokens:     intValue(usage["total_input_tokens"]),
		CompletionTokens: intValue(usage["total_output_tokens"]),
		TotalTokens:      intValue(usage["total_tokens"]),
		CacheReadTokens:  intValue(usage["total_cached_tokens"]),
	}
}

func (c *StreamConverter) hydrateFromInteractionObject(obj map[string]any) ([]sse.Event, error) {
	steps, _ := obj["steps"].([]any)
	var out []sse.Event
	for _, raw := range steps {
		step, _ := raw.(map[string]any)
		switch stringValue(step["type"]) {
		case "model_output":
			if c.text.Len() == 0 {
				if txt := interactionsContentText(step["content"]); txt != "" {
					evs, err := c.textDelta(txt)
					if err != nil {
						return nil, err
					}
					out = append(out, evs...)
				}
			}
		case "function_call":
			key := stringValue(step["id"])
			if key == "" {
				continue
			}
			if _, ok := c.toolKeys[key]; ok {
				continue
			}
			idx := c.nextTool
			c.nextTool++
			c.toolKeys[key] = idx
			id := key
			if id == "" {
				id = "call_" + randomSuffix()
			}
			evs, err := c.toolStart(idx, id, stringValue(step["name"]))
			if err != nil {
				return nil, err
			}
			out = append(out, evs...)
			if args := interactionsArgumentsString(step["arguments"]); args != "" && args != "{}" {
				more, err := c.toolArgs(idx, args)
				if err != nil {
					return nil, err
				}
				out = append(out, more...)
			}
		}
	}
	return out, nil
}

func (c *StreamConverter) absorbResponseObject(resp map[string]any) {
	if id := stringValue(resp["id"]); id != "" {
		c.id = id
	}
	if created := intValue(resp["created_at"]); created > 0 {
		c.created = int64(created)
	}
	if usage, ok := resp["usage"].(map[string]any); ok {
		c.usage = Usage{
			PromptTokens:     intValue(usage["input_tokens"]),
			CompletionTokens: intValue(usage["output_tokens"]),
			TotalTokens:      intValue(usage["total_tokens"]),
		}
		if details, ok := usage["output_tokens_details"].(map[string]any); ok {
			c.usage.ReasoningTokens = intValue(details["reasoning_tokens"])
		}
		if details, ok := usage["input_tokens_details"].(map[string]any); ok {
			c.usage.CacheReadTokens = intValue(details["cached_tokens"])
		}
	}
	if status := stringValue(resp["status"]); status == "incomplete" {
		c.finish = "length"
	}
}

func (c *StreamConverter) hydrateFromResponseObject(resp map[string]any) {
	output, _ := resp["output"].([]any)
	for _, raw := range output {
		item, _ := raw.(map[string]any)
		switch stringValue(item["type"]) {
		case "reasoning":
			if c.reasoning.Len() == 0 {
				if txt := responsesReasoningText(item); txt != "" {
					c.reasoning.WriteString(txt)
				}
			}
		case "message":
			content, _ := item["content"].([]any)
			for _, craw := range content {
				part, _ := craw.(map[string]any)
				if stringValue(part["type"]) == "output_text" && c.text.Len() == 0 {
					c.text.WriteString(stringValue(part["text"]))
				}
			}
		case "function_call":
			key := stringValue(item["id"])
			if key == "" {
				key = stringValue(item["call_id"])
			}
			if _, ok := c.toolKeys[key]; !ok {
				idx := c.nextTool
				c.nextTool++
				c.toolKeys[key] = idx
				c.tools[idx] = &ToolCall{
					ID: stringValue(item["call_id"]), Type: "function",
					Name: stringValue(item["name"]), Arguments: stringValue(item["arguments"]),
				}
			}
		}
	}
}

func (c *StreamConverter) textDelta(s string) ([]sse.Event, error) {
	c.text.WriteString(s)
	switch c.DownstreamAPISchema {
	case APIChat:
		return c.chatChunk(map[string]any{"role": "assistant", "content": s}, nil)
	case APIMessages:
		out, err := c.ensureMessagesStart()
		if err != nil {
			return nil, err
		}
		if !c.textOpen {
			if c.thinkingOpen {
				out = append(out, c.closeBlock(c.thinkingBlockIdx))
				c.thinkingOpen = false
			}
			c.textOpen = true
			c.textBlockIdx = c.nextBlock
			c.nextBlock++
			c.openBlocks[c.textBlockIdx] = true
			out = append(out, eventJSON("content_block_start", map[string]any{
				"type": "content_block_start", "index": c.textBlockIdx,
				"content_block": map[string]any{"type": "text", "text": ""},
			}))
		}
		out = append(out, eventJSON("content_block_delta", map[string]any{
			"type": "content_block_delta", "index": c.textBlockIdx,
			"delta": map[string]any{"type": "text_delta", "text": s},
		}))
		return out, nil
	case APIResponses:
		out, err := c.ensureResponsesStart()
		if err != nil {
			return nil, err
		}
		out = append(out, c.ensureResponseTextItem()...)
		if !c.textPart {
			c.textPart = true
			out = append(out, eventJSON("response.content_part.added", map[string]any{
				"type": "response.content_part.added", "item_id": c.msgItemID,
				"output_index": c.responsesMessageOutputIndex(), "content_index": 0,
				"part": map[string]any{"type": "output_text", "text": "", "annotations": []any{}},
			}))
		}
		out = append(out, eventJSON("response.output_text.delta", map[string]any{
			"type": "response.output_text.delta", "item_id": c.msgItemID,
			"output_index": c.responsesMessageOutputIndex(), "content_index": 0, "delta": s,
		}))
		return out, nil
	case APIInteractions:
		out, err := c.ensureInteractionsStart()
		if err != nil {
			return nil, err
		}
		if !c.interactTextOpen {
			c.interactTextStep = c.interactNextStep
			c.interactNextStep++
			c.interactTextOpen = true
			out = append(out, interactionsEvent("step.start", map[string]any{
				"index": c.interactTextStep,
				"step":  map[string]any{"type": "model_output"},
			}))
		}
		out = append(out, interactionsEvent("step.delta", map[string]any{
			"index": c.interactTextStep,
			"delta": map[string]any{"type": "text", "text": s},
		}))
		c.interactTextEmitted = true
		return out, nil
	}
	return nil, nil
}

func (c *StreamConverter) toolStart(idx int, id, name string) ([]sse.Event, error) {
	if id == "" {
		id = "call_" + randomSuffix()
	}
	if existing, ok := c.tools[idx]; ok {
		if name != "" {
			existing.Name = name
		}
		if existing.ID == "" {
			existing.ID = id
		}
		return nil, nil
	}
	c.tools[idx] = &ToolCall{ID: id, Type: "function", Name: name}
	switch c.DownstreamAPISchema {
	case APIChat:
		return c.chatChunk(map[string]any{
			"role": "assistant",
			"tool_calls": []map[string]any{{
				"index": idx, "id": id, "type": "function",
				"function": map[string]any{"name": name, "arguments": ""},
			}},
		}, nil)
	case APIMessages:
		out, err := c.ensureMessagesStart()
		if err != nil {
			return nil, err
		}
		if c.thinkingOpen {
			out = append(out, c.closeBlock(c.thinkingBlockIdx))
			c.thinkingOpen = false
		}
		if c.textOpen {
			out = append(out, c.closeBlock(c.textBlockIdx))
			c.textOpen = false
		}
		blockIdx := c.nextBlock
		c.nextBlock++
		c.blockForTool[idx] = blockIdx
		c.openBlocks[blockIdx] = true
		out = append(out, eventJSON("content_block_start", map[string]any{
			"type": "content_block_start", "index": blockIdx,
			"content_block": map[string]any{
				"type": "tool_use", "id": id, "name": name, "input": map[string]any{},
			},
		}))
		return out, nil
	case APIResponses:
		out, err := c.ensureResponsesStart()
		if err != nil {
			return nil, err
		}
		out = append(out, c.closeResponseTextForTool()...)
		outputIdx := c.responsesToolOutputIndex(idx)
		itemID := "fc_" + suffix(id)
		out = append(out, eventJSON("response.output_item.added", map[string]any{
			"type": "response.output_item.added", "output_index": outputIdx,
			"item": map[string]any{
				"id": itemID, "type": "function_call", "status": "in_progress",
				"call_id": id, "name": name, "arguments": "",
			},
		}))
		return out, nil
	case APIInteractions:
		out, err := c.ensureInteractionsStart()
		if err != nil {
			return nil, err
		}
		out = append(out, c.closeInteractionsTextStep()...)
		stepIdx := c.interactNextStep
		c.interactNextStep++
		c.interactStepForTool[idx] = stepIdx
		c.interactOpenSteps[stepIdx] = true
		out = append(out, interactionsEvent("step.start", map[string]any{
			"index": stepIdx,
			"step": map[string]any{
				"type": "function_call", "id": id, "name": name,
				"arguments": map[string]any{},
			},
		}))
		return out, nil
	}
	return nil, nil
}

func (c *StreamConverter) toolArgs(idx int, args string) ([]sse.Event, error) {
	t := c.tools[idx]
	if t == nil {
		t = &ToolCall{ID: "call_" + randomSuffix(), Type: "function"}
		c.tools[idx] = t
	}
	t.Arguments += args
	switch c.DownstreamAPISchema {
	case APIChat:
		return c.chatChunk(map[string]any{
			"tool_calls": []map[string]any{{
				"index": idx, "function": map[string]any{"arguments": args},
			}},
		}, nil)
	case APIMessages:
		blockIdx, ok := c.blockForTool[idx]
		if !ok {
			return nil, nil
		}
		return []sse.Event{eventJSON("content_block_delta", map[string]any{
			"type": "content_block_delta", "index": blockIdx,
			"delta": map[string]any{"type": "input_json_delta", "partial_json": args},
		})}, nil
	case APIResponses:
		return []sse.Event{eventJSON("response.function_call_arguments.delta", map[string]any{
			"type": "response.function_call_arguments.delta", "item_id": "fc_" + suffix(t.ID),
			"output_index": c.responsesToolOutputIndex(idx), "delta": args,
		})}, nil
	case APIInteractions:
		stepIdx, ok := c.interactStepForTool[idx]
		if !ok {
			return nil, nil
		}
		return []sse.Event{interactionsEvent("step.delta", map[string]any{
			"index": stepIdx,
			"delta": map[string]any{"type": "arguments_delta", "arguments": args},
		})}, nil
	}
	return nil, nil
}

func (c *StreamConverter) chatChunk(delta map[string]any, finish any) ([]sse.Event, error) {
	c.started = true
	payload := map[string]any{
		"id": responseID(c.id, APIChat), "object": "chat.completion.chunk",
		"created": c.created, "model": c.Model,
		"choices": []map[string]any{{
			"index": 0, "delta": delta, "finish_reason": finish, "logprobs": nil,
		}},
	}
	return []sse.Event{eventJSON("", payload)}, nil
}

func (c *StreamConverter) ensureMessagesStart() ([]sse.Event, error) {
	if c.started {
		return nil, nil
	}
	c.started = true
	return []sse.Event{eventJSON("message_start", map[string]any{
		"type": "message_start",
		"message": map[string]any{
			"id": responseID(c.id, APIMessages), "type": "message", "role": "assistant",
			"model": c.Model, "content": []any{}, "stop_reason": nil, "stop_sequence": nil,
			"usage": map[string]any{"input_tokens": c.usage.PromptTokens, "output_tokens": 0},
		},
	})}, nil
}

func (c *StreamConverter) ensureResponsesStart() ([]sse.Event, error) {
	if c.started {
		return nil, nil
	}
	c.started = true
	return []sse.Event{eventJSON("response.created", map[string]any{
		"type": "response.created",
		"response": map[string]any{
			"id": responseID(c.id, APIResponses), "object": "response", "created_at": c.created,
			"status": "in_progress", "model": c.Model, "output": []any{}, "usage": nil,
		},
	})}, nil
}

func (c *StreamConverter) ensureResponseTextItem() []sse.Event {
	if c.textItemAdded {
		return nil
	}
	c.textItemAdded = true
	return []sse.Event{eventJSON("response.output_item.added", map[string]any{
		"type": "response.output_item.added", "output_index": c.responsesMessageOutputIndex(),
		"item": map[string]any{
			"id": c.msgItemID, "type": "message", "status": "in_progress",
			"role": "assistant", "content": []any{},
		},
	})}
}

func (c *StreamConverter) closeResponseTextForTool() []sse.Event {
	if !c.textPart {
		return nil
	}
	c.textPart = false
	return []sse.Event{eventJSON("response.output_text.done", map[string]any{
		"type": "response.output_text.done", "item_id": c.msgItemID,
		"output_index": c.responsesMessageOutputIndex(), "content_index": 0, "text": c.text.String(),
	})}
}

func (c *StreamConverter) closeBlock(idx int) sse.Event {
	delete(c.openBlocks, idx)
	return eventJSON("content_block_stop", map[string]any{"type": "content_block_stop", "index": idx})
}

func (c *StreamConverter) responsesMessageOutputIndex() int {
	if c.hasReasoning {
		return 1
	}
	return 0
}

func (c *StreamConverter) responsesToolOutputIndex(idx int) int {
	return c.responsesMessageOutputIndex() + 1 + idx
}

func (c *StreamConverter) openReasoningItem() []sse.Event {
	return []sse.Event{
		eventJSON("response.output_item.added", map[string]any{
			"type": "response.output_item.added", "output_index": 0,
			"item": map[string]any{
				"id": c.reasoningItemID, "type": "reasoning", "status": "in_progress",
				"content": []any{},
			},
		}),
		eventJSON("response.content_part.added", map[string]any{
			"type": "response.content_part.added", "item_id": c.reasoningItemID,
			"output_index": 0, "content_index": 0,
			"part": map[string]any{"type": "reasoning_text", "text": ""},
		}),
	}
}

func (c *StreamConverter) reasoningDelta(s string) ([]sse.Event, error) {
	c.reasoning.WriteString(s)
	c.reasoningEmitted = true
	switch c.DownstreamAPISchema {
	case APIChat:
		return c.chatChunk(map[string]any{"role": "assistant", "reasoning_content": s}, nil)
	case APIMessages:
		out, err := c.ensureMessagesStart()
		if err != nil {
			return nil, err
		}
		if c.textOpen {
			out = append(out, c.closeBlock(c.textBlockIdx))
			c.textOpen = false
		}
		if !c.thinkingOpen {
			c.thinkingOpen = true
			c.thinkingBlockIdx = c.nextBlock
			c.nextBlock++
			c.openBlocks[c.thinkingBlockIdx] = true
			out = append(out, eventJSON("content_block_start", map[string]any{
				"type": "content_block_start", "index": c.thinkingBlockIdx,
				"content_block": map[string]any{"type": "thinking", "thinking": ""},
			}))
		}
		out = append(out, eventJSON("content_block_delta", map[string]any{
			"type": "content_block_delta", "index": c.thinkingBlockIdx,
			"delta": map[string]any{"type": "thinking_delta", "thinking": s},
		}))
		return out, nil
	case APIResponses:
		out, err := c.ensureResponsesStart()
		if err != nil {
			return nil, err
		}
		if !c.hasReasoning {
			c.hasReasoning = true
			out = append(out, c.openReasoningItem()...)
		}
		out = append(out, eventJSON("response.reasoning_text.delta", map[string]any{
			"type": "response.reasoning_text.delta", "item_id": c.reasoningItemID,
			"output_index": 0, "content_index": 0, "delta": s,
		}))
		return out, nil
	}
	return nil, nil
}

func (c *StreamConverter) finalize() ([]sse.Event, error) {
	if c.finalized {
		return nil, nil
	}
	c.finalized = true
	out := []sse.Event{}
	switch c.DownstreamAPISchema {
	case APIChat:
		if !c.started {
			evs, err := c.chatChunk(map[string]any{"role": "assistant", "content": ""}, nil)
			if err != nil {
				return nil, err
			}
			out = append(out, evs...)
		}
		if !c.reasoningEmitted && c.reasoning.Len() > 0 {
			evs, err := c.chatChunk(map[string]any{"role": "assistant", "reasoning_content": c.reasoning.String()}, nil)
			if err != nil {
				return nil, err
			}
			out = append(out, evs...)
		}
		finish := c.finish
		if finish == "" {
			if len(c.tools) > 0 {
				finish = "tool_calls"
			} else {
				finish = "stop"
			}
		}
		evs, err := c.chatChunk(map[string]any{}, finish)
		if err != nil {
			return nil, err
		}
		out = append(out, evs...)
		if c.usage.PromptTokens > 0 || c.usage.CompletionTokens > 0 {
			out = append(out, eventJSON("", map[string]any{
				"id": responseID(c.id, APIChat), "object": "chat.completion.chunk",
				"created": c.created, "model": c.Model, "choices": []any{},
				"usage": map[string]any{
					"prompt_tokens": c.usage.PromptTokens, "completion_tokens": c.usage.CompletionTokens,
					"total_tokens": totalTokens(c.usage),
					"completion_tokens_details": map[string]any{
						"reasoning_tokens": c.usage.ReasoningTokens,
					},
				},
			}))
		}
		out = append(out, sse.Event{Data: []byte("[DONE]")})
	case APIMessages:
		if !c.started {
			evs, err := c.ensureMessagesStart()
			if err != nil {
				return nil, err
			}
			out = append(out, evs...)
			out = append(out, eventJSON("content_block_start", map[string]any{
				"type": "content_block_start", "index": c.nextBlock,
				"content_block": map[string]any{"type": "text", "text": ""},
			}))
			c.openBlocks[c.nextBlock] = true
			c.nextBlock++
		}
		if !c.reasoningEmitted && c.reasoning.Len() > 0 {
			if c.textOpen {
				out = append(out, c.closeBlock(c.textBlockIdx))
				c.textOpen = false
			}
			c.thinkingOpen = true
			c.thinkingBlockIdx = c.nextBlock
			c.nextBlock++
			c.openBlocks[c.thinkingBlockIdx] = true
			out = append(out, eventJSON("content_block_start", map[string]any{
				"type": "content_block_start", "index": c.thinkingBlockIdx,
				"content_block": map[string]any{"type": "thinking", "thinking": ""},
			}))
			out = append(out, eventJSON("content_block_delta", map[string]any{
				"type": "content_block_delta", "index": c.thinkingBlockIdx,
				"delta": map[string]any{"type": "thinking_delta", "thinking": c.reasoning.String()},
			}))
		}
		idxs := make([]int, 0, len(c.openBlocks))
		for idx := range c.openBlocks {
			idxs = append(idxs, idx)
		}
		sort.Ints(idxs)
		for _, idx := range idxs {
			out = append(out, c.closeBlock(idx))
		}
		c.textOpen = false
		c.thinkingOpen = false
		stop := upstreamStopReason(finishReason(Response{FinishReason: c.finish, ToolCalls: c.toolCallsSlice()}))
		out = append(out, eventJSON("message_delta", map[string]any{
			"type":  "message_delta",
			"delta": map[string]any{"stop_reason": stop, "stop_sequence": nil},
			"usage": map[string]any{"output_tokens": c.usage.CompletionTokens},
		}))
		out = append(out, eventJSON("message_stop", map[string]any{"type": "message_stop"}))
	case APIResponses:
		if !c.started {
			evs, err := c.ensureResponsesStart()
			if err != nil {
				return nil, err
			}
			out = append(out, evs...)
		}
		output := []map[string]any{}
		if r := c.reasoning.String(); r != "" {
			if !c.hasReasoning {
				c.hasReasoning = true
				out = append(out, c.openReasoningItem()...)
				out = append(out, eventJSON("response.reasoning_text.delta", map[string]any{
					"type": "response.reasoning_text.delta", "item_id": c.reasoningItemID,
					"output_index": 0, "content_index": 0, "delta": r,
				}))
			}
			out = append(out, eventJSON("response.reasoning_text.done", map[string]any{
				"type": "response.reasoning_text.done", "item_id": c.reasoningItemID,
				"output_index": 0, "content_index": 0, "text": r,
			}))
			out = append(out, eventJSON("response.content_part.done", map[string]any{
				"type": "response.content_part.done", "item_id": c.reasoningItemID,
				"output_index": 0, "content_index": 0,
				"part": map[string]any{"type": "reasoning_text", "text": r},
			}))
			out = append(out, eventJSON("response.output_item.done", map[string]any{
				"type": "response.output_item.done", "output_index": 0,
				"item": map[string]any{
					"id": c.reasoningItemID, "type": "reasoning", "status": "completed",
					"content": []map[string]any{{"type": "reasoning_text", "text": r}},
				},
			}))
			output = append(output, map[string]any{
				"id": c.reasoningItemID, "type": "reasoning", "status": "completed",
				"content": []map[string]any{{"type": "reasoning_text", "text": r}},
			})
		}
		if c.text.Len() > 0 {
			if !c.textPart {
				out = append(out, eventJSON("response.content_part.added", map[string]any{
					"type": "response.content_part.added", "item_id": c.msgItemID,
					"output_index": c.responsesMessageOutputIndex(), "content_index": 0,
					"part": map[string]any{"type": "output_text", "text": "", "annotations": []any{}},
				}))
			}
			out = append(out, eventJSON("response.output_text.done", map[string]any{
				"type": "response.output_text.done", "item_id": c.msgItemID,
				"output_index": c.responsesMessageOutputIndex(), "content_index": 0, "text": c.text.String(),
			}))
			out = append(out, eventJSON("response.content_part.done", map[string]any{
				"type": "response.content_part.done", "item_id": c.msgItemID,
				"output_index": c.responsesMessageOutputIndex(), "content_index": 0,
				"part": map[string]any{"type": "output_text", "text": c.text.String(), "annotations": []any{}},
			}))
			out = append(out, eventJSON("response.output_item.done", map[string]any{
				"type": "response.output_item.done", "output_index": c.responsesMessageOutputIndex(),
				"item": map[string]any{
					"id": c.msgItemID, "type": "message", "status": "completed", "role": "assistant",
					"content": []map[string]any{{"type": "output_text", "text": c.text.String(), "annotations": []any{}}},
				},
			}))
			output = append(output, map[string]any{
				"id": c.msgItemID, "type": "message", "status": "completed", "role": "assistant",
				"content": []map[string]any{{
					"type": "output_text", "text": c.text.String(), "annotations": []any{},
				}},
			})
		}
		for i, t := range c.toolCallsSlice() {
			itemID := "fc_" + suffix(t.ID)
			out = append(out, eventJSON("response.output_item.done", map[string]any{
				"type": "response.output_item.done", "output_index": c.responsesToolOutputIndex(i),
				"item": map[string]any{
					"id": itemID, "type": "function_call", "status": "completed",
					"call_id": t.ID, "name": t.Name, "arguments": t.Arguments,
				},
			}))
			output = append(output, map[string]any{
				"id": itemID, "type": "function_call", "status": "completed",
				"call_id": t.ID, "name": t.Name, "arguments": t.Arguments,
			})
		}
		out = append(out, eventJSON("response.completed", map[string]any{
			"type": "response.completed",
			"response": map[string]any{
				"id": responseID(c.id, APIResponses), "object": "response", "created_at": c.created,
				"status": "completed", "model": c.Model, "output": output,
				"usage": map[string]any{
					"input_tokens": c.usage.PromptTokens, "output_tokens": c.usage.CompletionTokens,
					"total_tokens": totalTokens(c.usage),
					"output_tokens_details": map[string]any{
						"reasoning_tokens": c.usage.ReasoningTokens,
					},
				},
			},
		}))
	case APIInteractions:
		if !c.started {
			evs, err := c.ensureInteractionsStart()
			if err != nil {
				return nil, err
			}
			out = append(out, evs...)
		}
		if !c.interactTextEmitted && c.text.Len() > 0 {
			c.interactTextStep = c.interactNextStep
			c.interactNextStep++
			c.interactTextOpen = true
			out = append(out, interactionsEvent("step.start", map[string]any{
				"index": c.interactTextStep,
				"step":  map[string]any{"type": "model_output"},
			}))
			out = append(out, interactionsEvent("step.delta", map[string]any{
				"index": c.interactTextStep,
				"delta": map[string]any{"type": "text", "text": c.text.String()},
			}))
			c.interactTextEmitted = true
		}
		out = append(out, c.closeInteractionsTextStep()...)
		out = append(out, c.closeInteractionsToolSteps()...)
		stamp := time.Unix(c.created, 0).UTC().Format(time.RFC3339)
		out = append(out, interactionsEvent("interaction.completed", map[string]any{
			"interaction": map[string]any{
				"id": responseID(c.id, APIInteractions), "object": "interaction",
				"status": c.interactionsStatus(), "model": c.Model,
				"created": stamp, "updated": stamp,
				"usage": map[string]any{
					"total_input_tokens":  c.usage.PromptTokens,
					"total_output_tokens": c.usage.CompletionTokens,
					"total_tokens":        totalTokens(c.usage),
					"total_cached_tokens": c.usage.CacheReadTokens,
				},
			},
		}))
		out = append(out, sse.Event{Event: "done", Data: []byte("[DONE]")})
	}
	return out, nil
}

func (c *StreamConverter) ensureInteractionsStart() ([]sse.Event, error) {
	if c.started {
		return nil, nil
	}
	c.started = true
	return []sse.Event{interactionsEvent("interaction.created", map[string]any{
		"interaction": map[string]any{
			"id": responseID(c.id, APIInteractions), "object": "interaction",
			"status": "in_progress", "model": c.Model,
		},
	})}, nil
}

func (c *StreamConverter) closeInteractionsTextStep() []sse.Event {
	if !c.interactTextOpen {
		return nil
	}
	c.interactTextOpen = false
	return []sse.Event{interactionsEvent("step.stop", map[string]any{"index": c.interactTextStep})}
}

func (c *StreamConverter) closeInteractionsToolSteps() []sse.Event {
	if len(c.interactOpenSteps) == 0 {
		return nil
	}
	var idxs []int
	for idx := range c.interactOpenSteps {
		idxs = append(idxs, idx)
	}
	sort.Ints(idxs)
	out := make([]sse.Event, 0, len(idxs))
	for _, idx := range idxs {
		delete(c.interactOpenSteps, idx)
		out = append(out, interactionsEvent("step.stop", map[string]any{"index": idx}))
	}
	return out
}

func (c *StreamConverter) interactionsStatus() string {
	if len(c.tools) > 0 {
		return "requires_action"
	}
	if c.finish == "length" {
		return "incomplete"
	}
	return "completed"
}

func (c *StreamConverter) toolCallsSlice() []ToolCall {
	idxs := make([]int, 0, len(c.tools))
	for i := range c.tools {
		idxs = append(idxs, i)
	}
	sort.Ints(idxs)
	out := make([]ToolCall, 0, len(idxs))
	for _, i := range idxs {
		if t, ok := c.tools[i]; ok {
			out = append(out, *t)
		}
	}
	return out
}

func (c *StreamConverter) Usage() Usage { return c.usage }

func eventJSON(name string, payload any) sse.Event {
	b, _ := json.Marshal(payload)
	return sse.Event{Event: name, Data: b}
}

func interactionsEvent(name string, payload map[string]any) sse.Event {
	payload["event_type"] = name
	return eventJSON(name, payload)
}
