// Package tools implements botsmith's tool registry and the individual
// tools the agent loop can dispatch to. Each tool renders its own JSON
// Schema for the model and is responsible for validating its own
// arguments -- the registry only does name-based dispatch.
package tools

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/Bots/botsmith/internal/llm"
)

// Tool is one callable the agent loop can expose to the model.
type Tool interface {
	// Name is the stable identifier sent to the model and used for
	// dispatch. Must be unique within a Registry.
	Name() string
	// Description is shown to the model so it knows when to call this
	// tool.
	Description() string
	// Schema is the JSON Schema object describing this tool's
	// arguments (the "parameters" field of an OpenAI function
	// definition).
	Schema() json.RawMessage
	// Run executes the tool against the given raw JSON arguments
	// (as sent by the model) and returns the text result to feed back
	// as a "tool" role message, or an error.
	Run(ctx context.Context, args json.RawMessage) (string, error)
}

// Registry maps tool names to implementations and renders the schema
// list the model needs to see.
type Registry struct {
	tools map[string]Tool
	order []string // registration order, kept for deterministic ToolDefs()
}

// NewRegistry returns an empty Registry.
func NewRegistry() *Registry {
	return &Registry{tools: make(map[string]Tool)}
}

// Register adds a tool. It returns an error if a tool with the same
// Name() is already registered -- silently overwriting a tool would let
// a typo mask an earlier registration instead of failing loudly.
func (r *Registry) Register(t Tool) error {
	name := t.Name()
	if _, exists := r.tools[name]; exists {
		return fmt.Errorf("tool %q is already registered", name)
	}
	r.tools[name] = t
	r.order = append(r.order, name)
	return nil
}

// Get looks up a tool by name.
func (r *Registry) Get(name string) (Tool, bool) {
	t, ok := r.tools[name]
	return t, ok
}

// ToolDefs renders every registered tool as an llm.ToolDef, in
// registration order, for use as ChatRequest.Tools.
func (r *Registry) ToolDefs() []llm.ToolDef {
	defs := make([]llm.ToolDef, 0, len(r.order))
	for _, name := range r.order {
		t := r.tools[name]
		defs = append(defs, llm.ToolDef{
			Type: "function",
			Function: llm.FunctionDef{
				Name:        t.Name(),
				Description: t.Description(),
				Parameters:  t.Schema(),
			},
		})
	}
	return defs
}
