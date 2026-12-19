package tungstrix

import (
	"context"
	"fmt"
	"iter"

	"github.com/sinmetalcraft/tungstrix/tools/spanner"
	"google.golang.org/adk/agent"
	"google.golang.org/adk/agent/llmagent"
	"google.golang.org/adk/model"
	"google.golang.org/adk/model/gemini"
	"google.golang.org/adk/tool"
	"google.golang.org/adk/tool/functiontool"
	"google.golang.org/genai"
)

func NewAgent(ctx context.Context) (agent.Agent, error) {
	baseModel, err := gemini.NewModel(ctx, "gemini-2.5-pro", &genai.ClientConfig{
		HTTPOptions: genai.HTTPOptions{APIVersion: "v1"},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create new model: %w", err)
	}
	llm := &sanitizingLLM{inner: baseModel}

	analyzeQueryTool, err := functiontool.New(functiontool.Config{
		Name:        "analyzeQuery",
		Description: "Retrieve the Spanner QueryPlan.",
	}, spanner.AnalyzeQuery)
	if err != nil {
		return nil, fmt.Errorf("failed to create analyzeQuery tool: %w", err)
	}

	listTotalCPUTop10Tool, err := functiontool.New(functiontool.Config{
		Name:        "listTotalCPUTop10",
		Description: "List the top 10 queries by total CPU usage across the full retention (~30 days) of spanner_sys.query_stats_top_hour, grouped by TEXT_FINGERPRINT to merge identical queries.",
	}, spanner.ListTotalCPUTop10)
	if err != nil {
		return nil, fmt.Errorf("failed to create listTotalCPUTop10 tool: %w", err)
	}

	listAvgLatencyTop25Tool, err := functiontool.New(functiontool.Config{
		Name:        "listAvgLatencyTop25",
		Description: "List the top 25 queries by weighted average latency across the full retention (~30 days) of spanner_sys.query_stats_top_hour, grouped by TEXT_FINGERPRINT to merge identical queries.",
	}, spanner.ListAvgLatencyTop25)
	if err != nil {
		return nil, fmt.Errorf("failed to create listAvgLatencyTop25 tool: %w", err)
	}

	a, err := llmagent.New(llmagent.Config{
		Name:        "tungstrix",
		Model:       llm,
		Description: "Agent that can provide advice about Spanner",
		Instruction: prompt,
		Tools:       []tool.Tool{analyzeQueryTool, listTotalCPUTop10Tool, listAvgLatencyTop25Tool},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create new agent: %w", err)
	}

	return a, nil
}

// sanitizingLLM wraps an ADK model.LLM to strip empty genai.Part values
// (parts with no initialized oneof data field).
//
// ADK Go v0.1.0's streamingResponseAggregator can emit a trailing FinishReason
// chunk containing Content{Role: "model", Parts: [{}]} with Partial=false, which
// gets persisted to the session and causes Vertex AI to reject subsequent turns
// with HTTP 400 ("required oneof field 'data' must have one initialized field").
type sanitizingLLM struct {
	inner model.LLM
}

func (s *sanitizingLLM) Name() string {
	return s.inner.Name()
}

func (s *sanitizingLLM) GenerateContent(ctx context.Context, req *model.LLMRequest, stream bool) iter.Seq2[*model.LLMResponse, error] {
	if req != nil && len(req.Contents) > 0 {
		clean := make([]*genai.Content, 0, len(req.Contents))
		for _, c := range req.Contents {
			if sc := sanitizeContent(c); sc != nil {
				clean = append(clean, sc)
			}
		}
		req.Contents = clean
	}

	return func(yield func(*model.LLMResponse, error) bool) {
		for resp, err := range s.inner.GenerateContent(ctx, req, stream) {
			if err != nil {
				yield(nil, err)
				return
			}
			if resp != nil && resp.Content != nil {
				resp.Content = sanitizeContent(resp.Content)
			}
			if !yield(resp, nil) {
				return
			}
		}
	}
}

func sanitizeContent(c *genai.Content) *genai.Content {
	if c == nil {
		return nil
	}
	parts := make([]*genai.Part, 0, len(c.Parts))
	for _, p := range c.Parts {
		if !isEmptyPart(p) {
			parts = append(parts, p)
		}
	}
	if len(parts) == 0 {
		return nil
	}
	cp := *c
	cp.Parts = parts
	return &cp
}

func isEmptyPart(p *genai.Part) bool {
	if p == nil {
		return true
	}
	return p.Text == "" &&
		p.InlineData == nil &&
		p.FileData == nil &&
		p.FunctionCall == nil &&
		p.FunctionResponse == nil &&
		p.ExecutableCode == nil &&
		p.CodeExecutionResult == nil
}
