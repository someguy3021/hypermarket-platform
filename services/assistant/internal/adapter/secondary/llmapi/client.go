// Package llmapi is the assistant's LLM secondary adapter: it implements the
// use case LLMClient port on top of the eino ChatModel (eino-ext OpenAI
// adapter) pointed at the inference gateway. This is the ONLY place in the
// service where the eino framework appears — the use case stays
// framework-free, so the phase-2 Python implementation can swap in behind
// the same port.
package llmapi

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/cloudwego/eino-ext/components/model/openai"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	"github.com/someguy3021/hypermarket-platform/services/assistant/internal/domain/assistant"
	usecase "github.com/someguy3021/hypermarket-platform/services/assistant/internal/usecase/assistant"
)

// Client implements usecase.LLMClient.
type Client struct {
	chatModel model.BaseChatModel
	alias     string
}

// New dials the inference gateway. alias is the model alias sent with every
// call (hm.t1); the gateway routes it server-side, so swapping engines is a
// gateway config change, never a code change.
func New(ctx context.Context, baseURL, alias string, timeout time.Duration) (*Client, error) {
	cm, err := openai.NewChatModel(ctx, &openai.ChatModelConfig{
		BaseURL: baseURL,
		// Cluster-internal traffic; the gateway does not authenticate but
		// the OpenAI wire format wants a bearer token.
		APIKey:  "hm-internal",
		Model:   alias,
		Timeout: timeout,
	})
	if err != nil {
		return nil, fmt.Errorf("llmapi: chat model: %w", err)
	}
	return &Client{chatModel: cm, alias: alias}, nil
}

// Complete implements usecase.LLMClient.
func (c *Client) Complete(ctx context.Context, req assistant.ChatRequest) (assistant.ChatResponse, error) {
	msgs, err := toEino(req.Messages)
	if err != nil {
		return assistant.ChatResponse{}, fmt.Errorf("llmapi: messages: %w", err)
	}
	opts := []model.Option{}
	if tools, err := toEinoTools(req.Tools); err != nil {
		return assistant.ChatResponse{}, fmt.Errorf("llmapi: tools: %w", err)
	} else if len(tools) > 0 {
		opts = append(opts, model.WithTools(tools))
	}

	resp, err := c.chatModel.Generate(ctx, msgs, opts...)
	if err != nil {
		return assistant.ChatResponse{}, mapUpstreamError(err)
	}

	out := assistant.ChatResponse{
		Content:      resp.Content,
		FinishReason: finishReason(resp),
	}
	for _, tc := range resp.ToolCalls {
		out.ToolCalls = append(out.ToolCalls, assistant.ToolCall{
			ID:        tc.ID,
			Name:      tc.Function.Name,
			Arguments: tc.Function.Arguments,
		})
	}
	if resp.ResponseMeta != nil && resp.ResponseMeta.Usage != nil {
		out.Usage = toUsage(*resp.ResponseMeta.Usage)
	}
	return out, nil
}

// Stream implements usecase.LLMClient: one delta channel, terminal chunk
// carries the finish reason and usage.
func (c *Client) Stream(ctx context.Context, req assistant.ChatRequest) (<-chan assistant.StreamDelta, error) {
	msgs, err := toEino(req.Messages)
	if err != nil {
		return nil, fmt.Errorf("llmapi: messages: %w", err)
	}

	sr, err := c.chatModel.Stream(ctx, msgs)
	if err != nil {
		return nil, mapUpstreamError(err)
	}

	out := make(chan assistant.StreamDelta, 16)
	go func() {
		defer sr.Close()
		defer close(out)
		for {
			msg, recvErr := sr.Recv()
			if errors.Is(recvErr, io.EOF) {
				return
			}
			if recvErr != nil {
				out <- assistant.StreamDelta{Err: mapUpstreamError(recvErr)}
				return
			}
			delta := assistant.StreamDelta{Content: msg.Content, FinishReason: finishReason(msg)}
			if msg.ResponseMeta != nil && msg.ResponseMeta.Usage != nil {
				u := toUsage(*msg.ResponseMeta.Usage)
				delta.Usage = &u
			}
			out <- delta
		}
	}()
	return out, nil
}

func finishReason(m *schema.Message) string {
	if m == nil || m.ResponseMeta == nil {
		return ""
	}
	return m.ResponseMeta.FinishReason
}

func toUsage(u schema.TokenUsage) assistant.Usage {
	return assistant.Usage{
		InputTokens:  u.PromptTokens,
		OutputTokens: u.CompletionTokens,
		TotalTokens:  u.TotalTokens,
	}
}

// mapUpstreamError funnels LLM trouble into the orchestrator's degradation
// signal. Context cancellation is preserved as-is (the caller is going away,
// not the model being down).
func mapUpstreamError(err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return fmt.Errorf("%w: %v", usecase.ErrLLMUnavailable, err)
}

func toEino(msgs []assistant.Message) ([]*schema.Message, error) {
	out := make([]*schema.Message, 0, len(msgs))
	for _, m := range msgs {
		var role schema.RoleType
		switch m.Role {
		case assistant.RoleSystem:
			role = schema.System
		case assistant.RoleUser:
			role = schema.User
		case assistant.RoleAssistant:
			role = schema.Assistant
		case assistant.RoleTool:
			role = schema.Tool
		default:
			return nil, fmt.Errorf("unknown role %q", m.Role)
		}
		sm := &schema.Message{Role: role, Content: m.Content}
		if m.Role == assistant.RoleTool {
			sm.ToolCallID = m.ToolCallID
			sm.Name = m.ToolName
		}
		for _, tc := range m.ToolCalls {
			sm.ToolCalls = append(sm.ToolCalls, schema.ToolCall{
				ID: tc.ID,
				Function: schema.FunctionCall{
					Name:      tc.Name,
					Arguments: tc.Arguments,
				},
			})
		}
		out = append(out, sm)
	}
	return out, nil
}

// toEinoTools converts the use case JSON-schema specs into eino ToolInfo.
// Only the schema subset the assistant's own tools use is supported
// (flat objects of string/number/boolean fields).
func toEinoTools(specs []assistant.ToolSpec) ([]*schema.ToolInfo, error) {
	if len(specs) == 0 {
		return nil, nil
	}
	out := make([]*schema.ToolInfo, 0, len(specs))
	for _, spec := range specs {
		params, err := paramsFromSchema(spec.Parameters)
		if err != nil {
			return nil, fmt.Errorf("tool %s: %w", spec.Name, err)
		}
		out = append(out, &schema.ToolInfo{
			Name: spec.Name,
			Desc: spec.Description,
			ParamsOneOf: schema.NewParamsOneOfByParams(params),
		})
	}
	return out, nil
}

func paramsFromSchema(schemaMap map[string]any) (map[string]*schema.ParameterInfo, error) {
	props, _ := schemaMap["properties"].(map[string]any)
	required := map[string]bool{}
	if reqList, ok := schemaMap["required"].([]any); ok {
		for _, r := range reqList {
			if s, ok := r.(string); ok {
				required[s] = true
			}
		}
	}
	out := make(map[string]*schema.ParameterInfo, len(props))
	for name, raw := range props {
		def, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		pi := &schema.ParameterInfo{Required: required[name]}
		if desc, ok := def["description"].(string); ok {
			pi.Desc = desc
		}
		switch def["type"] {
		case "string":
			pi.Type = schema.String
		case "number", "integer":
			pi.Type = schema.Number
		case "boolean":
			pi.Type = schema.Boolean
		default:
			pi.Type = schema.String
		}
		out[name] = pi
	}
	return out, nil
}

var _ usecase.LLMClient = (*Client)(nil)
