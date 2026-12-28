package harness

import "context"

// MockHarness is a deterministic in-process harness for offline unit tests.
type MockHarness struct {
	ModelName string
	RunFunc   func(ctx context.Context, req RunRequest) (RunResult, error)
}

func (m *MockHarness) Name() string { return "mock" }

func (m *MockHarness) Run(ctx context.Context, req RunRequest) (RunResult, error) {
	if m.RunFunc != nil {
		return m.RunFunc(ctx, req)
	}
	return RunResult{
		Harness: "mock",
		Model:   m.ModelName,
	}, nil
}
