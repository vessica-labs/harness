package pipeline

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/vessica-labs/harness/internal/state"
)

type PlanningBundle struct {
	Complexity             string          `json:"complexity"`
	ComplexityRationale    string          `json:"complexity_rationale"`
	PRDMarkdown            string          `json:"prd_markdown"`
	ADRMarkdown            string          `json:"adr_markdown"`
	ValidationPlanMarkdown string          `json:"validation_plan_markdown"`
	Tickets                []PlannedTicket `json:"tickets"`
}

type PlannedTicket struct {
	Key                 string   `json:"key"`
	Type                string   `json:"type"`
	Title               string   `json:"title"`
	Body                string   `json:"body"`
	AcceptanceCriteria  []string `json:"acceptance_criteria"`
	OwnedPaths          []string `json:"owned_paths"`
	FocusedChecks       []string `json:"focused_checks"`
	SplitJustification  string   `json:"split_justification"`
	EstimatedComplexity string   `json:"estimated_complexity"`
	DependsOn           []string `json:"depends_on"`
	Wave                int      `json:"-"`
}

func ParsePlanningBundle(raw string) (PlanningBundle, error) {
	raw = extractJSON(raw)
	var bundle PlanningBundle
	decoder := json.NewDecoder(bytes.NewBufferString(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&bundle); err != nil {
		return PlanningBundle{}, fmt.Errorf("parse planning bundle: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return PlanningBundle{}, fmt.Errorf("parse planning bundle: unexpected trailing content")
	}
	if err := ValidatePlanningBundle(&bundle); err != nil {
		return PlanningBundle{}, err
	}
	return bundle, nil
}

func ValidatePlanningBundle(bundle *PlanningBundle) error {
	bundle.Complexity = normalizeComplexity(bundle.Complexity)
	if bundle.Complexity == "" {
		return fmt.Errorf("planning bundle complexity must be xs, s, m, l, or xl")
	}
	if strings.TrimSpace(bundle.ComplexityRationale) == "" {
		return fmt.Errorf("planning bundle requires complexity_rationale")
	}
	artifacts := []struct {
		name     string
		body     string
		headings []string
	}{
		{"prd_markdown", bundle.PRDMarkdown, []string{"# ", "## Problem", "## Outcome", "## Goals", "## Non-goals", "## Requirements", "## Acceptance criteria", "## Risks and assumptions"}},
		{"adr_markdown", bundle.ADRMarkdown, []string{"# ", "## Context", "## Decision", "## Consequences", "## Alternatives", "## Compatibility", "## Security", "## Data implications"}},
		{"validation_plan_markdown", bundle.ValidationPlanMarkdown, []string{"# ", "## Acceptance matrix", "## Automated checks", "## User-flow scenarios", "## Error and boundary cases", "## Environment", "## Exit criteria"}},
	}
	for _, artifact := range artifacts {
		for _, heading := range artifact.headings {
			if !strings.Contains(artifact.body, heading) {
				return fmt.Errorf("%s is missing required heading %q", artifact.name, heading)
			}
		}
	}
	if !regexp.MustCompile(`(?m)^1\.\s+`).MatchString(bundle.PRDMarkdown) {
		return fmt.Errorf("prd_markdown requirements must be numbered")
	}
	if len(bundle.Tickets) == 0 {
		return fmt.Errorf("planning bundle requires at least one ticket")
	}
	if len(bundle.Tickets) > maxTickets(bundle.Complexity) {
		return fmt.Errorf("complexity %s allows at most %d tickets", bundle.Complexity, maxTickets(bundle.Complexity))
	}
	seen := map[string]int{}
	for i := range bundle.Tickets {
		ticket := &bundle.Tickets[i]
		ticket.Key = strings.ToUpper(strings.TrimSpace(ticket.Key))
		ticket.Type = strings.ToLower(strings.TrimSpace(ticket.Type))
		ticket.EstimatedComplexity = normalizeComplexity(ticket.EstimatedComplexity)
		if ticket.Type == "" {
			ticket.Type = "feature"
		}
		if !containsString([]string{"feature", "test", "docs", "refactor"}, ticket.Type) {
			return fmt.Errorf("ticket %s has unsupported type %q", ticket.Key, ticket.Type)
		}
		ticket.Title = strings.TrimSpace(ticket.Title)
		ticket.Body = strings.TrimSpace(ticket.Body)
		if ticket.Key == "" || ticket.Title == "" || ticket.Body == "" || ticket.EstimatedComplexity == "" {
			return fmt.Errorf("ticket %d requires key, title, body, and estimated_complexity", i+1)
		}
		if _, ok := seen[ticket.Key]; ok {
			return fmt.Errorf("duplicate ticket key %s", ticket.Key)
		}
		seen[ticket.Key] = i
		if len(ticket.AcceptanceCriteria) == 0 {
			return fmt.Errorf("ticket %s requires acceptance criteria", ticket.Key)
		}
		if len(ticket.FocusedChecks) == 0 {
			return fmt.Errorf("ticket %s requires focused_checks", ticket.Key)
		}
		if len(bundle.Tickets) > 1 {
			if len(ticket.OwnedPaths) == 0 {
				return fmt.Errorf("split ticket %s requires owned_paths", ticket.Key)
			}
			if len(strings.TrimSpace(ticket.SplitJustification)) < 30 {
				return fmt.Errorf("split ticket %s requires a concrete split_justification", ticket.Key)
			}
		}
		for j, path := range ticket.OwnedPaths {
			path = filepath.ToSlash(strings.TrimSpace(path))
			clean := filepath.ToSlash(filepath.Clean(path))
			if path == "" || filepath.IsAbs(path) || clean == ".." || strings.HasPrefix(clean, "../") {
				return fmt.Errorf("ticket %s owns invalid path %q", ticket.Key, path)
			}
			ticket.OwnedPaths[j] = clean
			if clean == ".harness" || strings.HasPrefix(clean, ".harness/") || clean == "docs/epics" || strings.HasPrefix(clean, "docs/epics/") {
				return fmt.Errorf("ticket %s may not own protected path %q", ticket.Key, clean)
			}
		}
		for j := range ticket.DependsOn {
			ticket.DependsOn[j] = strings.ToUpper(strings.TrimSpace(ticket.DependsOn[j]))
		}
	}
	for _, ticket := range bundle.Tickets {
		for _, dep := range ticket.DependsOn {
			if _, ok := seen[strings.ToUpper(strings.TrimSpace(dep))]; !ok {
				return fmt.Errorf("ticket %s depends on unknown key %s", ticket.Key, dep)
			}
			if strings.EqualFold(dep, ticket.Key) {
				return fmt.Errorf("ticket %s depends on itself", ticket.Key)
			}
		}
	}
	waves, err := computeWaves(bundle.Tickets)
	if err != nil {
		return err
	}
	for i := range bundle.Tickets {
		bundle.Tickets[i].Wave = waves[bundle.Tickets[i].Key]
	}
	for i := range bundle.Tickets {
		for j := i + 1; j < len(bundle.Tickets); j++ {
			if bundle.Tickets[i].Wave != bundle.Tickets[j].Wave {
				continue
			}
			if overlap := overlappingPath(bundle.Tickets[i].OwnedPaths, bundle.Tickets[j].OwnedPaths); overlap != "" {
				return fmt.Errorf("parallel tickets %s and %s both own %s", bundle.Tickets[i].Key, bundle.Tickets[j].Key, overlap)
			}
		}
	}
	sort.Slice(bundle.Tickets, func(i, j int) bool {
		if bundle.Tickets[i].Wave == bundle.Tickets[j].Wave {
			return bundle.Tickets[i].Key < bundle.Tickets[j].Key
		}
		return bundle.Tickets[i].Wave < bundle.Tickets[j].Wave
	})
	return nil
}

func computeWaves(tickets []PlannedTicket) (map[string]int, error) {
	remaining := map[string]map[string]bool{}
	for _, t := range tickets {
		deps := map[string]bool{}
		for _, d := range t.DependsOn {
			deps[strings.ToUpper(strings.TrimSpace(d))] = true
		}
		remaining[t.Key] = deps
	}
	waves := map[string]int{}
	wave := 0
	for len(remaining) > 0 {
		var ready []string
		for key, deps := range remaining {
			ok := true
			for dep := range deps {
				if _, done := waves[dep]; !done {
					ok = false
					break
				}
			}
			if ok {
				ready = append(ready, key)
			}
		}
		if len(ready) == 0 {
			return nil, fmt.Errorf("ticket dependency graph contains a cycle")
		}
		sort.Strings(ready)
		for _, key := range ready {
			waves[key] = wave
			delete(remaining, key)
		}
		wave++
	}
	return waves, nil
}

func maxTickets(complexity string) int {
	switch complexity {
	case "xs", "s":
		return 1
	case "m":
		return 3
	case "l":
		return 6
	case "xl":
		return 12
	}
	return 0
}
func normalizeComplexity(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	switch value {
	case "xs", "s", "m", "l", "xl":
		return value
	}
	return ""
}
func overlappingPath(left, right []string) string {
	for _, a := range left {
		for _, b := range right {
			if a == "." || b == "." || a == b || strings.HasPrefix(a, b+"/") || strings.HasPrefix(b, a+"/") {
				return a
			}
		}
	}
	return ""
}

func containsString(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}
func extractJSON(value string) string {
	value = strings.TrimSpace(value)
	if i := strings.Index(value, "```json"); i >= 0 {
		rest := value[i+7:]
		if j := strings.Index(rest, "```"); j >= 0 {
			return strings.TrimSpace(rest[:j])
		}
	}
	start := strings.Index(value, "{")
	end := strings.LastIndex(value, "}")
	if start >= 0 && end >= start {
		return value[start : end+1]
	}
	return value
}

func (bundle PlanningBundle) StateTickets(runID string) []state.Ticket {
	out := make([]state.Ticket, 0, len(bundle.Tickets))
	for _, t := range bundle.Tickets {
		out = append(out, state.Ticket{ID: state.NewID("ticket"), RunID: runID, Key: t.Key, Type: t.Type, Title: t.Title, Body: t.Body, AcceptanceCriteria: t.AcceptanceCriteria, OwnedPaths: t.OwnedPaths, FocusedChecks: t.FocusedChecks, SplitJustification: t.SplitJustification, EstimatedComplexity: t.EstimatedComplexity, DependsOn: t.DependsOn, Wave: t.Wave, Status: "pending"})
	}
	return out
}

func (bundle PlanningBundle) TicketPlanMarkdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Ticket Plan\n\n## Complexity\n\n`%s` — %s\n\n## Dependency graph and waves\n", bundle.Complexity, bundle.ComplexityRationale)
	current := -1
	for _, t := range bundle.Tickets {
		if t.Wave != current {
			current = t.Wave
			fmt.Fprintf(&b, "\n### Wave %d\n", current+1)
		}
		fmt.Fprintf(&b, "\n- `%s` %s", t.Key, t.Title)
		if len(t.DependsOn) > 0 {
			fmt.Fprintf(&b, " (depends on %s)", strings.Join(t.DependsOn, ", "))
		}
		b.WriteString("\n")
	}
	b.WriteString("\n## Tickets\n")
	for _, t := range bundle.Tickets {
		fmt.Fprintf(&b, "\n### %s — %s\n\n- Type: `%s`\n- Estimated complexity: `%s`\n- Wave: %d\n- Depends on: %s\n- Owned paths: %s\n- Focused checks: %s\n- Split justification: %s\n\n%s\n\nAcceptance criteria:\n", t.Key, t.Title, t.Type, t.EstimatedComplexity, t.Wave+1, orNone(t.DependsOn), orNone(t.OwnedPaths), orNone(t.FocusedChecks), emptyNone(t.SplitJustification), t.Body)
		for _, criterion := range t.AcceptanceCriteria {
			fmt.Fprintf(&b, "- %s\n", criterion)
		}
	}
	return b.String()
}
func orNone(values []string) string {
	if len(values) == 0 {
		return "None"
	}
	return strings.Join(values, ", ")
}
func emptyNone(value string) string {
	if strings.TrimSpace(value) == "" {
		return "None"
	}
	return value
}
