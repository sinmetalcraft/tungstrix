package tungstrix

import (
	"context"
	"iter"
	"testing"

	"google.golang.org/adk/v2/model"
)

type stubLLM struct{}

func (stubLLM) Name() string { return "stub" }

func (stubLLM) Capabilities() model.Capabilities { return model.Capabilities{} }

func (stubLLM) GenerateContent(_ context.Context, _ *model.LLMRequest, _ bool) iter.Seq2[*model.LLMResponse, error] {
	return func(yield func(*model.LLMResponse, error) bool) {}
}

func TestNewAgentWithModel(t *testing.T) {
	a, err := newAgentWithModel(stubLLM{})
	if err != nil {
		t.Fatalf("newAgentWithModel: %v", err)
	}
	if a.Name() != "tungstrix" {
		t.Errorf("Name() = %q, want %q", a.Name(), "tungstrix")
	}
}
