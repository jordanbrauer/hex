package provider_test

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"testing"

	"charm.land/fantasy"

	"github.com/jordanbrauer/hex/ai"
	aiprovider "github.com/jordanbrauer/hex/ai/provider"
	"github.com/jordanbrauer/hex/config"
	configprovider "github.com/jordanbrauer/hex/config/provider"
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/hextest"
)

//go:embed testdata
var testdataFS embed.FS

const fakeModelID = "fake-model"

// fakeModel is a fantasy.LanguageModel that records every call and
// answers with a single text step.
type fakeModel struct {
	calls []fantasy.Call
}

var _ fantasy.LanguageModel = (*fakeModel)(nil)

func (m *fakeModel) Generate(_ context.Context, call fantasy.Call) (*fantasy.Response, error) {
	m.calls = append(m.calls, call)

	return &fantasy.Response{
		Content:      fantasy.ResponseContent{fantasy.TextContent{Text: "ok"}},
		FinishReason: fantasy.FinishReasonStop,
	}, nil
}

func (m *fakeModel) Stream(context.Context, fantasy.Call) (fantasy.StreamResponse, error) {
	return nil, errors.New("fakeModel: Stream not used")
}

func (m *fakeModel) GenerateObject(context.Context, fantasy.ObjectCall) (*fantasy.ObjectResponse, error) {
	return nil, errors.New("fakeModel: GenerateObject not used")
}

func (m *fakeModel) StreamObject(context.Context, fantasy.ObjectCall) (fantasy.ObjectStreamResponse, error) {
	return nil, errors.New("fakeModel: StreamObject not used")
}

func (m *fakeModel) Provider() string { return "fake" }

func (m *fakeModel) Model() string { return fakeModelID }

// fakeProvider is a fantasy.Provider that hands out one fakeModel.
type fakeProvider struct {
	model *fakeModel
}

var _ fantasy.Provider = (*fakeProvider)(nil)

func (p *fakeProvider) Name() string { return "fake" }

func (p *fakeProvider) LanguageModel(_ context.Context, modelID string) (fantasy.LanguageModel, error) {
	if modelID != fakeModelID {
		return nil, errors.New("fakeProvider: unknown model " + modelID)
	}

	return p.model, nil
}

// newAgent boots a hex app with the real config + ai providers, the
// given testdata config scenario, and the fake fantasy.Provider. The
// returned agent is resolved from the container binding the provider
// installed, so assertions exercise the production wiring.
func newAgent(t *testing.T, scenario string, opts ...fantasy.AgentOption) (*fakeModel, ai.Agent) {
	t.Helper()

	source, err := fs.Sub(testdataFS, "testdata/"+scenario)
	if err != nil {
		t.Fatalf("fs.Sub(testdata/%s): %v", scenario, err)
	}

	model := &fakeModel{}

	app := hextest.NewApp(t,
		&configprovider.Provider{
			Sources: []fs.FS{aiprovider.Configs(), source},
		},
		&aiprovider.Provider{
			Factories: map[string]aiprovider.Factory{
				"fake": func(context.Context, *config.Store) (fantasy.Provider, error) {
					return &fakeProvider{model: model}, nil
				},
			},
			AgentOptions: opts,
		},
	)

	agent, err := container.Make[ai.Agent](app, "ai")
	if err != nil {
		t.Fatalf("resolve ai binding: %v", err)
	}

	if ai.Default() != agent {
		t.Fatal("ai.Default() is not the agent the provider bound")
	}

	return model, agent
}

func assertGenerated(t *testing.T, model *fakeModel) fantasy.Call {
	t.Helper()

	if len(model.calls) != 1 {
		t.Fatalf("model calls = %d, want 1", len(model.calls))
	}

	return model.calls[0]
}

func TestProvider_appliesSettingsFromConfig(t *testing.T) {
	model, agent := newAgent(t, "settings")

	if _, err := agent.Generate(context.Background(), ai.Call{Prompt: "hi"}); err != nil {
		t.Fatalf("Generate: %v", err)
	}

	call := assertGenerated(t, model)

	if call.Temperature == nil || *call.Temperature != 0.2 {
		t.Errorf("Temperature = %v, want 0.2", call.Temperature)
	}

	if call.MaxOutputTokens == nil || *call.MaxOutputTokens != 123 {
		t.Errorf("MaxOutputTokens = %v, want 123", call.MaxOutputTokens)
	}

	if call.TopP == nil || *call.TopP != 0.9 {
		t.Errorf("TopP = %v, want 0.9", call.TopP)
	}

	if call.TopK == nil || *call.TopK != 40 {
		t.Errorf("TopK = %v, want 40", call.TopK)
	}
}

func TestProvider_doesNotApplyUnsetSettings(t *testing.T) {
	model, agent := newAgent(t, "defaults")

	if _, err := agent.Generate(context.Background(), ai.Call{Prompt: "hi"}); err != nil {
		t.Fatalf("Generate: %v", err)
	}

	call := assertGenerated(t, model)

	// The framework ai.toml seeds these two.
	if call.Temperature == nil || *call.Temperature != 0.7 {
		t.Errorf("Temperature = %v, want framework default 0.7", call.Temperature)
	}

	if call.MaxOutputTokens == nil || *call.MaxOutputTokens != 4096 {
		t.Errorf("MaxOutputTokens = %v, want framework default 4096", call.MaxOutputTokens)
	}

	// top_p/top_k are absent from the merged config and must stay nil
	// rather than being forced to fantasy's zero values.
	if call.TopP != nil {
		t.Errorf("TopP = %v, want nil (unset)", *call.TopP)
	}

	if call.TopK != nil {
		t.Errorf("TopK = %v, want nil (unset)", *call.TopK)
	}
}

func TestProvider_appliesExplicitZeroSettings(t *testing.T) {
	model, agent := newAgent(t, "zero")

	if _, err := agent.Generate(context.Background(), ai.Call{Prompt: "hi"}); err != nil {
		t.Fatalf("Generate: %v", err)
	}

	call := assertGenerated(t, model)

	// Presence, not truthiness: a configured 0 must be applied.
	if call.Temperature == nil || *call.Temperature != 0 {
		t.Errorf("Temperature = %v, want explicit 0", call.Temperature)
	}

	if call.TopK == nil || *call.TopK != 0 {
		t.Errorf("TopK = %v, want explicit 0", call.TopK)
	}
}

func TestProvider_partialSettingsInheritFrameworkDefaults(t *testing.T) {
	model, agent := newAgent(t, "partial")

	if _, err := agent.Generate(context.Background(), ai.Call{Prompt: "hi"}); err != nil {
		t.Fatalf("Generate: %v", err)
	}

	call := assertGenerated(t, model)

	if call.Temperature == nil || *call.Temperature != 0.3 {
		t.Errorf("Temperature = %v, want consumer override 0.3", call.Temperature)
	}

	if call.MaxOutputTokens == nil || *call.MaxOutputTokens != 4096 {
		t.Errorf("MaxOutputTokens = %v, want framework default 4096", call.MaxOutputTokens)
	}

	if call.TopP != nil {
		t.Errorf("TopP = %v, want nil (unset)", *call.TopP)
	}

	if call.TopK != nil {
		t.Errorf("TopK = %v, want nil (unset)", *call.TopK)
	}
}

func TestProvider_consumerAgentOptionsOverrideSettings(t *testing.T) {
	model, agent := newAgent(t, "settings",
		fantasy.WithTemperature(0.55),
		fantasy.WithTopP(0.5),
	)

	if _, err := agent.Generate(context.Background(), ai.Call{Prompt: "hi"}); err != nil {
		t.Fatalf("Generate: %v", err)
	}

	call := assertGenerated(t, model)

	if call.Temperature == nil || *call.Temperature != 0.55 {
		t.Errorf("Temperature = %v, want consumer option 0.55", call.Temperature)
	}

	if call.TopP == nil || *call.TopP != 0.5 {
		t.Errorf("TopP = %v, want consumer option 0.5", call.TopP)
	}

	// Settings the consumer did not override still come from config.
	if call.MaxOutputTokens == nil || *call.MaxOutputTokens != 123 {
		t.Errorf("MaxOutputTokens = %v, want config 123", call.MaxOutputTokens)
	}

	if call.TopK == nil || *call.TopK != 40 {
		t.Errorf("TopK = %v, want config 40", call.TopK)
	}
}

func TestProvider_callFieldsOverrideSettings(t *testing.T) {
	model, agent := newAgent(t, "settings")

	temperature := 0.05

	if _, err := agent.Generate(context.Background(), ai.Call{
		Prompt:      "hi",
		Temperature: &temperature,
	}); err != nil {
		t.Fatalf("Generate: %v", err)
	}

	call := assertGenerated(t, model)

	if call.Temperature == nil || *call.Temperature != temperature {
		t.Errorf("Temperature = %v, want per-call %v", call.Temperature, temperature)
	}
}
