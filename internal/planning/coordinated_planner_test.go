package planning

import (
	"context"
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

func TestFocusedPlannerSeesEarlierSameFileProposalWithoutSourcePromotion(t *testing.T) {
	b := agentBundle()
	next := b.Changes[0]
	next.ElementID = "next-change"
	b.Changes = append(b.Changes, next)
	b.ContextID, _ = ComputeContextID(b)
	planners := 0
	model := scriptedAgent{func(turn AgentTurn) (AgentReply, error) {
		if turn.Role == Analyst && len(turn.RelatedProposals) != 0 {
			t.Fatal("planning claims leaked into source classification")
		}
		if turn.Role == Planner {
			planners++
			if planners == 1 && len(turn.RelatedProposals) != 0 {
				t.Fatal("unexpected prior plan")
			}
			if planners == 2 {
				if len(turn.RelatedProposals) != 1 || turn.RelatedProposals[0].ElementID != "task" || turn.RelatedProposals[0].File != "store.go" {
					t.Fatal("missing coordinated prior proposal", turn.RelatedProposals)
				}
			}
		}
		return goodReply(turn)
	}}
	e := FocusedEngine{Model: model, Tools: fixtureTools{"coordination"}, Store: memorySessions{}}
	s, err := e.Run(context.Background(), "coordinated", b)
	if err != nil || s.Status != "COMPLETE" || planners != 2 {
		t.Fatal(s.Status, planners, err)
	}
	_, err = e.Run(context.Background(), "coordinated", b)
	if err != nil || planners != 2 {
		t.Fatal("replayed completed work", err)
	}
}

func TestCompanionPlanChangeInvalidatesChildBinding(t *testing.T) {
	b := agentBundle()
	e := AgentEngine{Model: scriptedAgent{goodReply}, Tools: fixtureTools{"coordination"}, Store: memorySessions{}, DeferReview: true, RelatedProposals: []ProposalContract{{File: "other.go", TargetBehavior: "first"}}}
	if _, err := e.Run(context.Background(), "companion", b); err != nil {
		t.Fatal(err)
	}
	e.RelatedProposals[0].TargetBehavior = "different"
	if _, err := e.Run(context.Background(), "companion", b); err == nil {
		t.Fatal("changed companion reused old child")
	}
}

func TestFocusedPlannerSeesEarlierDifferentLayerOwner(t *testing.T) {
	b := agentBundle()
	b.Changes[0].Candidates[0].File = "backend/internal/orders/adapter/http/handler.go"
	b.Changes[0].Candidates[0].SuggestedAction = domain.ActionModify
	second := agentBundle().Changes[0]
	second.ElementID = "second-change"
	second.Candidates[0].File = "backend/internal/orders/adapter/postgres/store.go"
	second.Candidates[0].SuggestedAction = domain.ActionModify
	b.Changes = append(b.Changes, second)
	b.ContextID, _ = ComputeContextID(b)
	planners := 0
	sawHandlerOwner := false
	model := scriptedAgent{func(turn AgentTurn) (AgentReply, error) {
		if turn.Role == Planner {
			planners++
			if planners == 2 {
				for _, rp := range turn.RelatedProposals {
					if rp.File == "backend/internal/orders/adapter/http/handler.go" {
						sawHandlerOwner = true
					}
				}
			}
			r, err := goodReply(turn)
			for i := range r.Plan.Plans {
				r.Plan.Plans[i].Action = domain.ActionModify
			}
			return r, err
		}
		return goodReply(turn)
	}}
	e := FocusedEngine{Model: model, Tools: fixtureTools{"cross-layer"}, Store: memorySessions{}}
	s, err := e.Run(context.Background(), "cross-layer-coord", b)
	if err != nil || s.Status != "COMPLETE" {
		t.Fatalf("status=%s err=%v", s.Status, err)
	}
	if !sawHandlerOwner {
		t.Fatal("expected second change's Planner to receive earlier handler.go implementation owner in RelatedProposals")
	}
}
