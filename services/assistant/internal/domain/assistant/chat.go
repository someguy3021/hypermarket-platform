// Package assistant is the assistant domain: chat turns, tiers and the
// tool-call message protocol. Framework-free by design — the same shapes
// back both implementations (Go and the phase-2 Python variant); LLM
// framework details live in adapters. The domain imports only stdlib.
package assistant

import (
	"fmt"
	"strings"
)

// Tier selects the reasoning budget of one chat turn.
type Tier int8

const (
	TierAuto Tier = iota
	TierFast      // T0: rules + catalog search, no LLM
	TierStandard  // T1: small model, one grounded tool pass
	TierSmart     // T2: agentic loop (served as Standard in phase 1)
)

// ParseTier maps a wire-level tier string ("auto", "fast", "standard",
// "smart") onto the domain value. Empty and unknown values resolve to Auto.
func ParseTier(s string) Tier {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "fast", "t0":
		return TierFast
	case "standard", "t1":
		return TierStandard
	case "smart", "t2":
		return TierSmart
	default:
		return TierAuto
	}
}

func (t Tier) String() string {
	switch t {
	case TierFast:
		return "fast"
	case TierStandard:
		return "standard"
	case TierSmart:
		return "smart"
	default:
		return "auto"
	}
}

// Role is one side of the conversation.
type Role string

const (
	RoleSystem    Role = "system"
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
	RoleTool      Role = "tool"
)

// ToolCall is one model-issued tool invocation.
type ToolCall struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Arguments string `json:"arguments"` // JSON object as produced by the model
}

// Message is one conversation message in the LLM protocol shape.
type Message struct {
	Role       Role       `json:"role"`
	Content    string     `json:"content"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"` // Role == RoleTool
	ToolName   string     `json:"tool_name,omitempty"`    // Role == RoleTool
}

// ToolSpec describes one tool the model may call (JSON-schema parameters).
type ToolSpec struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"` // JSON schema object
}

// ChatRequest is one LLM call: the message list plus the available tools.
type ChatRequest struct {
	Model string     `json:"model"` // inference-gateway alias (hm.t1)
	Messages []Message  `json:"messages"`
	Tools []ToolSpec `json:"tools,omitempty"`
}

// Usage mirrors the token accounting the gateway reports.
type Usage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
	TotalTokens  int `json:"total_tokens"`
}

// ChatResponse is a full (non-streaming) LLM answer; tool calls ride on it.
type ChatResponse struct {
	Content      string     `json:"content"`
	ToolCalls    []ToolCall `json:"tool_calls,omitempty"`
	FinishReason string     `json:"finish_reason"`
	Usage        Usage      `json:"usage"`
}

// StreamDelta is one increment of a streaming answer; the terminal chunk
// may carry the usage object (when the upstream reports it).
type StreamDelta struct {
	Content      string `json:"content"`
	FinishReason string `json:"finish_reason"`
	Usage        *Usage `json:"usage,omitempty"`
	Err          error  `json:"-"`
}

// Add accumulates usage counters.
func (u Usage) Add(o Usage) Usage {
	u.InputTokens += o.InputTokens
	u.OutputTokens += o.OutputTokens
	u.TotalTokens += o.TotalTokens
	return u
}

// Append builds the history copy with one more message.
func Append(history []Message, m Message) []Message {
	out := make([]Message, 0, len(history)+1)
	out = append(out, history...)
	return append(out, m)
}

// Truncate keeps the last keep messages (history window management).
func Truncate(history []Message, keep int) []Message {
	if len(history) <= keep {
		return history
	}
	return history[len(history)-keep:]
}

func (t ToolCall) String() string {
	return fmt.Sprintf("%s(%s)", t.Name, t.Arguments)
}
