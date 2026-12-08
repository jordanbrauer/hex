package ai

import (
	"context"

	"charm.land/fantasy"
)

// Tool call and response types re-exported from fantasy.
type (
	// ToolCall is a model's request to invoke one tool.
	ToolCall = fantasy.ToolCall
	// ToolResponse is the result of a tool invocation.
	ToolResponse = fantasy.ToolResponse
	// ToolInfo describes a tool offered to the model.
	ToolInfo = fantasy.ToolInfo
)

// NewTool constructs a typed agent tool. The input struct produces a
// JSON schema via reflection; the handler runs when the model calls
// the tool.
//
// A handler error is critical: the agent stops the turn immediately and
// the model never sees the failure. To hand the model a recoverable tool
// error, return ToolResponse{Type: "text", Content: message, IsError:
// true} instead — that value is fed back as the tool's result and the
// loop continues.
//
// Example:
//
//	type WeatherInput struct {
//	    Location string `json:"location" description:"City name"`
//	    Units    string `json:"units" enum:"celsius,fahrenheit"`
//	}
//
//	weather := ai.NewTool(
//	    "get_weather",
//	    "Look up the current weather for a location.",
//	    func(ctx context.Context, in WeatherInput, _ ai.ToolCall) (ai.ToolResponse, error) {
//	        temp := lookupTemp(in.Location, in.Units)
//	        return ai.ToolResponse{Type: "text", Content: temp}, nil
//	    },
//	)
func NewTool[Input any](
	name, description string,
	fn func(ctx context.Context, input Input, call ToolCall) (ToolResponse, error),
) Tool {
	return fantasy.NewAgentTool(name, description, fn)
}

// NewParallelTool is like NewTool but marks the tool as safe to
// execute concurrently with other parallel tools in the same
// generation step. Non-parallel tools always run sequentially.
func NewParallelTool[Input any](
	name, description string,
	fn func(ctx context.Context, input Input, call ToolCall) (ToolResponse, error),
) Tool {
	return fantasy.NewParallelAgentTool(name, description, fn)
}
