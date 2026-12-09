package tools

import (
	"context"
	"encoding/json"
	"testing"
)

type stubTool struct {
	name string
}

func (s stubTool) Name() string            { return s.name }
func (s stubTool) Description() string     { return "stub tool " + s.name }
func (s stubTool) Schema() json.RawMessage { return json.RawMessage(`{"type":"object"}`) }
func (s stubTool) Run(ctx context.Context, args json.RawMessage) (string, error) {
	return "ran " + s.name, nil
}

func TestRegistry_RegisterAndGet(t *testing.T) {
	r := NewRegistry()

	if err := r.Register(stubTool{name: "alpha"}); err != nil {
		t.Fatalf("Register(alpha): %v", err)
	}
	if err := r.Register(stubTool{name: "beta"}); err != nil {
		t.Fatalf("Register(beta): %v", err)
	}

	got, ok := r.Get("alpha")
	if !ok {
		t.Fatal("Get(alpha): not found")
	}
	if got.Name() != "alpha" {
		t.Errorf("Get(alpha).Name() = %q, want alpha", got.Name())
	}

	if _, ok := r.Get("missing"); ok {
		t.Error("Get(missing): expected not found, got a tool")
	}
}

func TestRegistry_Register_DuplicateNameErrors(t *testing.T) {
	r := NewRegistry()
	if err := r.Register(stubTool{name: "dup"}); err != nil {
		t.Fatalf("first Register: %v", err)
	}
	err := r.Register(stubTool{name: "dup"})
	if err == nil {
		t.Fatal("expected an error registering a duplicate tool name, got nil")
	}
}

func TestRegistry_ToolDefs_PreservesRegistrationOrderAndShape(t *testing.T) {
	r := NewRegistry()
	_ = r.Register(stubTool{name: "first"})
	_ = r.Register(stubTool{name: "second"})

	defs := r.ToolDefs()
	if len(defs) != 2 {
		t.Fatalf("len(defs) = %d, want 2", len(defs))
	}
	if defs[0].Function.Name != "first" || defs[1].Function.Name != "second" {
		t.Errorf("order = [%s, %s], want [first, second]", defs[0].Function.Name, defs[1].Function.Name)
	}
	if defs[0].Type != "function" {
		t.Errorf("defs[0].Type = %q, want function", defs[0].Type)
	}
	if defs[0].Function.Description != "stub tool first" {
		t.Errorf("defs[0].Function.Description = %q", defs[0].Function.Description)
	}
}
