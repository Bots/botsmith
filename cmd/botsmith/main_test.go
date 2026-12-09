package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRun_MissingPromptErrors(t *testing.T) {
	t.Setenv("BOTSMITH_MODEL", "test-model")
	t.Setenv("BOTSMITH_API_KEY", "k")

	var stdout, stderr bytes.Buffer
	err := run([]string{}, strings.NewReader(""), &stdout, &stderr)
	if err == nil {
		t.Fatal("expected an error when no prompt is given, got nil")
	}
}

func TestRun_MissingModelErrors(t *testing.T) {
	t.Setenv("BOTSMITH_MODEL", "")
	t.Setenv("BOTSMITH_API_KEY", "k")

	var stdout, stderr bytes.Buffer
	err := run([]string{"hello"}, strings.NewReader(""), &stdout, &stderr)
	if err == nil {
		t.Fatal("expected an error when no model is configured, got nil")
	}
	if !strings.Contains(err.Error(), "model") {
		t.Errorf("error = %q, want it to mention the missing model", err.Error())
	}
}

func TestRun_MissingAPIKeyErrors(t *testing.T) {
	t.Setenv("BOTSMITH_MODEL", "test-model")
	t.Setenv("BOTSMITH_API_KEY", "")

	var stdout, stderr bytes.Buffer
	err := run([]string{"hello"}, strings.NewReader(""), &stdout, &stderr)
	if err == nil {
		t.Fatal("expected an error when BOTSMITH_API_KEY is unset, got nil")
	}
}

func TestRun_ModelFlagOverridesEnv(t *testing.T) {
	t.Setenv("BOTSMITH_MODEL", "")
	t.Setenv("BOTSMITH_API_KEY", "") // still unset -- this should fail at the API key check,

	var stdout, stderr bytes.Buffer
	err := run([]string{"--model", "flag-model", "hello"}, strings.NewReader(""), &stdout, &stderr)
	// not the "no model specified" check, proving --model was honored.
	if err == nil || strings.Contains(err.Error(), "no model specified") {
		t.Errorf("expected the API-key error (model flag should have satisfied the model check), got: %v", err)
	}
}
