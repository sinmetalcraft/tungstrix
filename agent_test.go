package tungstrix

import (
	"context"
	"iter"
	"testing"

	"google.golang.org/adk/model"
	"google.golang.org/genai"
)

type fakeLLM struct {
	gotReq *model.LLMRequest
	resps  []*model.LLMResponse
}

func (f *fakeLLM) Name() string { return "fake" }

func (f *fakeLLM) GenerateContent(_ context.Context, req *model.LLMRequest, _ bool) iter.Seq2[*model.LLMResponse, error] {
	f.gotReq = req
	return func(yield func(*model.LLMResponse, error) bool) {
		for _, r := range f.resps {
			if !yield(r, nil) {
				return
			}
		}
	}
}

func TestSanitizingLLM(t *testing.T) {
	inner := &fakeLLM{
		resps: []*model.LLMResponse{
			{
				Content: &genai.Content{
					Role:  "model",
					Parts: []*genai.Part{{Text: "hello"}, {}},
				},
			},
			{
				// Trailing FinishReason chunk with only an empty part (ADK v0.1.0 streaming bug).
				Content: &genai.Content{
					Role:  "model",
					Parts: []*genai.Part{{}},
				},
				TurnComplete: true,
			},
		},
	}

	llm := &sanitizingLLM{inner: inner}
	req := &model.LLMRequest{
		Contents: []*genai.Content{
			{Role: "user", Parts: []*genai.Part{{Text: "hi"}}},
			{Role: "model", Parts: []*genai.Part{{}}},
			{Role: "model", Parts: []*genai.Part{{Text: "answer"}, {}}},
			{Role: "user", Parts: []*genai.Part{{Text: "follow-up"}}},
		},
	}

	var gotResps []*model.LLMResponse
	for resp, err := range llm.GenerateContent(context.Background(), req, true) {
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		gotResps = append(gotResps, resp)
	}

	if len(inner.gotReq.Contents) != 3 {
		t.Fatalf("request contents len = %d, want 3", len(inner.gotReq.Contents))
	}
	if len(inner.gotReq.Contents[1].Parts) != 1 || inner.gotReq.Contents[1].Parts[0].Text != "answer" {
		t.Errorf("unexpected sanitized model content: %+v", inner.gotReq.Contents[1].Parts)
	}

	if len(gotResps) != 2 {
		t.Fatalf("responses len = %d, want 2", len(gotResps))
	}
	if len(gotResps[0].Content.Parts) != 1 || gotResps[0].Content.Parts[0].Text != "hello" {
		t.Errorf("resp[0].Content.Parts = %+v, want [hello]", gotResps[0].Content.Parts)
	}
	if gotResps[1].Content != nil {
		t.Errorf("resp[1].Content = %+v, want nil for empty-part chunk", gotResps[1].Content)
	}
}
