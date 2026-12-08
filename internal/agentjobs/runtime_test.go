package agentjobs_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/agentjobs"
)

type memory struct {
	mu       sync.Mutex
	loaded   []string
	unloaded [][]string
}

func (m *memory) Loaded(context.Context) ([]agentjobs.LoadedModel, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []agentjobs.LoadedModel
	for _, name := range m.loaded {
		out = append(out, agentjobs.LoadedModel{Name: name, VRAMBytes: 1 << 30})
	}
	return out, nil
}

func (m *memory) UnloadMany(_ context.Context, names []string) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.unloaded = append(m.unloaded, append([]string(nil), names...))
	return names, nil
}

func (m *memory) calls() [][]string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([][]string(nil), m.unloaded...)
}

func TestModelMemoryMarksOnlyThisServersModels(t *testing.T) {
	s := service(t, &model{})
	runtime := &memory{loaded: []string{"bridge-model", "someone-else"}}
	s.Runtime = runtime
	s.ExtraModels = []string{"bridge-model"}
	view, err := s.ModelMemory(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Models) != 2 || !view.Models[0].Ours || view.Models[1].Ours {
		t.Fatalf("ownership not marked: %+v", view.Models)
	}
	freed, err := s.FreeModelMemory(context.Background())
	if err != nil || len(freed) != 1 || freed[0] != "bridge-model" {
		t.Fatalf("freed %v, %v; want only this server's model", freed, err)
	}
}

func TestFreeModelMemoryRefusesWhileReviewRuns(t *testing.T) {
	m := &model{gate: make(chan struct{})}
	s := service(t, m)
	s.Runtime = &memory{}
	s.ExtraModels = []string{"bridge-model"}
	v, err := s.Start(context.Background(), fixtureReport(), "repo", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.FreeModelMemory(context.Background()); !errors.Is(err, agentjobs.ErrBusy) {
		t.Fatalf("model freed during a review: %v", err)
	}
	close(m.gate)
	finish(t, s, v.SessionID)
}

func TestIdleUnloadAfterLastReviewOnly(t *testing.T) {
	m := &model{}
	s := service(t, m)
	runtime := &memory{}
	s.Runtime = runtime
	s.ExtraModels = []string{"bridge-model"}
	s.IdleUnload = 150 * time.Millisecond
	first, err := s.Start(context.Background(), fixtureReport(), "repo", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	finish(t, s, first.SessionID)
	// A second review inside the idle window cancels the first unload.
	second, err := s.Start(context.Background(), fixtureReport(), "repo", 1, "")
	if err != nil {
		t.Fatal(err)
	}
	finish(t, s, second.SessionID)
	deadline := time.Now().Add(3 * time.Second)
	for len(runtime.calls()) == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	time.Sleep(300 * time.Millisecond)
	if calls := runtime.calls(); len(calls) != 1 || len(calls[0]) != 1 || calls[0][0] != "bridge-model" {
		t.Fatalf("idle unload calls %v; want one unload after the last review", calls)
	}
}
