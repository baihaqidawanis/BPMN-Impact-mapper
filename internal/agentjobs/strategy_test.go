package agentjobs_test

import (
	"context"
	"errors"
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/agentjobs"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/planning"
)

func TestUltraLightStrategyIsChosenPerRunAndKeptOnResume(t *testing.T) {
	m := &model{}
	s := service(t, m)
	s.DefaultStrategy = planning.StrategyStandard
	ctx := context.Background()
	r := fixtureReport()
	if _, err := s.Start(ctx, r, "repo", -1, "", "ultra-light", "turbo"); !errors.Is(err, agentjobs.ErrBinding) {
		t.Fatal("unknown strategy accepted")
	}
	v, err := s.Start(ctx, r, "repo", -1, "", "ultra-light", planning.StrategyFast)
	if err != nil {
		t.Fatal(err)
	}
	done := finish(t, s, v.SessionID)
	if done.Strategy != planning.StrategyFast || done.FocusedReview == nil || done.FocusedReview.Strategy != planning.StrategyFast {
		t.Fatalf("chosen strategy not kept: view=%q progress=%+v", done.Strategy, done.FocusedReview)
	}
	if _, err := s.Start(ctx, r, "repo", -1, v.SessionID, "ultra-light", planning.StrategyStandard); !errors.Is(err, agentjobs.ErrBinding) {
		t.Fatal("resume switched strategy")
	}
	resumed, err := s.Start(ctx, r, "repo", -1, v.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	if again := finish(t, s, resumed.SessionID); again.Strategy != planning.StrategyFast {
		t.Fatalf("resume without a strategy must keep the stored one, got %q", again.Strategy)
	}
	list, err := s.ListByAnalysis(ctx, r.AnalysisID)
	if err != nil || len(list) == 0 || list[0].Strategy != planning.StrategyFast {
		t.Fatalf("history must show the strategy: %+v %v", list, err)
	}

	def, err := s.Start(ctx, r, "repo", -1, "", "ultra-light")
	if err != nil {
		t.Fatal(err)
	}
	if got := finish(t, s, def.SessionID).Strategy; got != planning.StrategyStandard {
		t.Fatalf("server default strategy not applied, got %q", got)
	}
}
