package pipeline

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPlanningBundleValidatesArtifactsAndComputesWaves(t *testing.T) {
	bundle := validBundle()
	if err := ValidatePlanningBundle(&bundle); err != nil {
		t.Fatal(err)
	}
	if bundle.Tickets[0].Key != "EPIC-01" || bundle.Tickets[0].Wave != 0 || bundle.Tickets[1].Wave != 1 {
		t.Fatalf("tickets=%+v", bundle.Tickets)
	}
	plan := bundle.TicketPlanMarkdown()
	for _, expected := range []string{"# Ticket Plan", "### Wave 1", "### Wave 2", "## Tickets"} {
		if !strings.Contains(plan, expected) {
			t.Fatalf("ticket plan missing %q", expected)
		}
	}
}

func TestPlanningBundleRejectsCycleAndParallelOwnershipOverlap(t *testing.T) {
	t.Run("cycle", func(t *testing.T) {
		bundle := validBundle()
		bundle.Tickets[0].DependsOn = []string{"EPIC-02"}
		if err := ValidatePlanningBundle(&bundle); err == nil || !strings.Contains(err.Error(), "cycle") {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("overlap", func(t *testing.T) {
		bundle := validBundle()
		bundle.Tickets[1].DependsOn = nil
		bundle.Tickets[1].OwnedPaths = []string{"internal/api/handler.go"}
		if err := ValidatePlanningBundle(&bundle); err == nil || !strings.Contains(err.Error(), "both own") {
			t.Fatalf("err=%v", err)
		}
	})
}

func TestParsePlanningBundleRejectsTicketCapAndMissingHeading(t *testing.T) {
	bundle := validBundle()
	bundle.Complexity = "s"
	body, _ := json.Marshal(bundle)
	if _, err := ParsePlanningBundle(string(body)); err == nil || !strings.Contains(err.Error(), "at most 1") {
		t.Fatalf("err=%v", err)
	}
	bundle = validBundle()
	bundle.PRDMarkdown = strings.ReplaceAll(bundle.PRDMarkdown, "## Outcome", "## Result")
	if err := ValidatePlanningBundle(&bundle); err == nil || !strings.Contains(err.Error(), "## Outcome") {
		t.Fatalf("err=%v", err)
	}
}

func validBundle() PlanningBundle {
	return PlanningBundle{
		Complexity: "m", ComplexityRationale: "Two ordered implementation boundaries with focused validation.",
		PRDMarkdown:            "# PRD: Test\n\n## Problem\nP\n\n## Outcome\nO\n\n## Goals\nG\n\n## Non-goals\nN\n\n## Requirements\n1. R\n\n## Acceptance criteria\n- A\n\n## Risks and assumptions\n- R",
		ADRMarkdown:            "# ADR: Test\n\n## Context\nC\n\n## Decision\nD\n\n## Consequences\nC\n\n## Alternatives\nA\n\n## Compatibility\nC\n\n## Security\nS\n\n## Data implications\nD",
		ValidationPlanMarkdown: "# Validation Plan: Test\n\n## Acceptance matrix\nA\n\n## Automated checks\nA\n\n## User-flow scenarios\nU\n\n## Error and boundary cases\nE\n\n## Environment\nE\n\n## Exit criteria\nE",
		Tickets: []PlannedTicket{
			{Key: "epic-01", Type: "feature", Title: "API", Body: "Implement API", AcceptanceCriteria: []string{"works"}, OwnedPaths: []string{"internal/api"}, FocusedChecks: []string{"go test ./internal/api"}, SplitJustification: "Owns the independent API contract and focused package checks.", EstimatedComplexity: "s"},
			{Key: "epic-02", Type: "test", Title: "CLI", Body: "Wire CLI", AcceptanceCriteria: []string{"works"}, OwnedPaths: []string{"internal/cli"}, FocusedChecks: []string{"go test ./internal/cli"}, SplitJustification: "Depends on the API but owns the separately testable command surface.", EstimatedComplexity: "s", DependsOn: []string{"EPIC-01"}},
		},
	}
}
