package pipeline

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/vessica-labs/harness/internal/config"
	"github.com/vessica-labs/harness/internal/repo"
	"github.com/vessica-labs/harness/internal/runner"
	"github.com/vessica-labs/harness/internal/state"
)

type Engine struct {
	Root   string
	Config config.Config
	Store  *state.Store
	Runner runner.Runner
	Output io.Writer
}

type StartResult struct {
	Run state.Run `json:"run"`
}

func (e Engine) PrepareRun(ctx context.Context, epicID string) (*state.Run, bool, error) {
	epic, err := e.Store.GetEpic(ctx, epicID)
	if err != nil {
		return nil, false, err
	}
	existing, err := e.Store.GetRunForEpic(ctx, epicID)
	if err != nil {
		return nil, false, err
	}
	if existing != nil {
		return existing, false, nil
	}
	runID := state.NewID("run")
	branch := "harness/" + safeRef(epic.ID) + "/" + runID
	root := e.Config.Execution.WorktreeRoot
	if !filepath.IsAbs(root) {
		root = filepath.Join(e.Root, filepath.FromSlash(root))
	}
	worktree := filepath.Join(root, runID, "integration")
	if err := os.MkdirAll(filepath.Dir(worktree), 0o700); err != nil {
		return nil, false, fmt.Errorf("create run worktree parent: %w", err)
	}
	if _, err := repo.Git(ctx, e.Root, "worktree", "add", "-b", branch, worktree, epic.BaseSHA); err != nil {
		return nil, false, fmt.Errorf("create integration worktree: %w", err)
	}
	run, err := e.Store.CreateRun(ctx, epic, runID, branch, worktree)
	if err != nil {
		_, _ = repo.Git(context.Background(), e.Root, "worktree", "remove", "--force", worktree)
		return nil, false, err
	}
	_, _ = e.Store.AppendEvent(ctx, run.ID, "run.created", map[string]any{"epic_id": epic.ID, "base_sha": epic.BaseSHA, "branch": branch})
	return run, true, nil
}

func (e Engine) ExecutePlan(ctx context.Context, runID, feedback string) error {
	run, err := e.Store.GetRun(ctx, runID)
	if err != nil {
		return err
	}
	epic, err := e.Store.GetEpic(ctx, run.EpicID)
	if err != nil {
		return err
	}
	if e.Runner == nil {
		return fmt.Errorf("runner is not configured")
	}
	run.Status, run.CurrentPhase, run.Error = "planning", "plan", ""
	_ = e.Store.UpdateRun(ctx, run)
	_ = e.Store.SetPhase(ctx, run.ID, "plan", "running", "")
	_, _ = e.Store.AppendEvent(ctx, run.ID, "phase.started", map[string]any{"phase": "plan"})
	agent, err := readAgent(run.Worktree, e.Config.Agents["plan"])
	if err != nil {
		return e.fail(ctx, run, "plan", err)
	}
	prompt := planPrompt(agent, *epic, feedback)
	result, err := e.runAgent(ctx, run, "plan", prompt, "workspace-write")
	if err != nil {
		return e.fail(ctx, run, "plan", err)
	}
	bundle, err := ParsePlanningBundle(stripJSONFence(result.Output))
	if err != nil {
		return e.fail(ctx, run, "plan", fmt.Errorf("validate planning output: %w", err))
	}
	artifacts, err := e.writePlanningArtifacts(run, bundle)
	if err != nil {
		return e.fail(ctx, run, "plan", err)
	}
	paths := make([]string, 0, len(artifacts))
	for _, artifact := range artifacts {
		paths = append(paths, artifact.Path)
	}
	args := append([]string{"add", "--"}, paths...)
	if _, err := repo.Git(ctx, run.Worktree, args...); err != nil {
		return e.fail(ctx, run, "plan", fmt.Errorf("stage planning artifacts: %w", err))
	}
	message := "harness: plan " + epic.ID
	if strings.TrimSpace(feedback) != "" {
		message = "harness: replan " + epic.ID
	}
	commitArgs := append([]string{"commit", "-m", message, "--"}, paths...)
	if _, err := repo.Git(ctx, run.Worktree, commitArgs...); err != nil {
		return e.fail(ctx, run, "plan", fmt.Errorf("commit planning artifacts: %w", err))
	}
	tickets := bundle.StateTickets(run.ID)
	if err := e.Store.ReplacePlan(ctx, run.ID, bundle.Complexity, bundle.ComplexityRationale, artifacts, tickets); err != nil {
		return e.fail(ctx, run, "plan", err)
	}
	_, _ = e.Store.AppendEvent(ctx, run.ID, "planning.completed", map[string]any{"complexity": bundle.Complexity, "ticket_count": len(tickets), "wave_count": waveCount(tickets)})
	return nil
}

func (e Engine) ApproveCoding(ctx context.Context, runID string) (bool, error) {
	run, err := e.Store.GetRun(ctx, runID)
	if err != nil {
		return false, err
	}
	if run.Status != "awaiting_coding" {
		if run.Status == "running" || run.Status == "completed" {
			return false, nil
		}
		return false, fmt.Errorf("run %s is %s, not awaiting coding approval", runID, run.Status)
	}
	if err := e.validateRemote(ctx, run); err != nil {
		return false, err
	}
	run.Status, run.CurrentPhase, run.Error = "running", "code", ""
	if err := e.Store.UpdateRun(ctx, run); err != nil {
		return false, err
	}
	_, _ = e.Store.AppendEvent(ctx, run.ID, "coding.approved", nil)
	return true, nil
}

func (e Engine) Execute(ctx context.Context, runID, from string) error {
	pid := os.Getpid()
	heartbeat, _ := time.ParseDuration(e.Config.Execution.HeartbeatInterval)
	if heartbeat <= 0 {
		heartbeat = time.Minute
	}
	claimed, err := e.Store.ClaimWorker(ctx, runID, pid, heartbeat*2)
	if err != nil {
		return err
	}
	if !claimed {
		return fmt.Errorf("run %s already has an active worker", runID)
	}
	workerCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer e.Store.ReleaseWorker(context.Background(), runID, pid)
	go e.workerHeartbeat(workerCtx, runID, pid, heartbeat)
	if from == "plan" {
		return e.ExecutePlan(ctx, runID, "")
	}
	return e.executeCoding(ctx, runID, from)
}

func (e Engine) Replan(ctx context.Context, runID, feedback string) error {
	if strings.TrimSpace(feedback) == "" {
		return fmt.Errorf("replan feedback is required")
	}
	run, err := e.Store.GetRun(ctx, runID)
	if err != nil {
		return err
	}
	if run.Status != "awaiting_coding" && run.Status != "failed" {
		return fmt.Errorf("run %s cannot be replanned while %s", runID, run.Status)
	}
	return e.ExecutePlan(ctx, runID, feedback)
}

func (e Engine) executeCoding(ctx context.Context, runID, from string) error {
	run, err := e.Store.GetRun(ctx, runID)
	if err != nil {
		return err
	}
	if from == "" || from == "code" {
		if err := e.executeTickets(ctx, run); err != nil {
			return e.fail(ctx, run, "code", err)
		}
		from = "lint"
	}
	if from != "pr" {
		gateOrder := []string{"lint", "build", "validate"}
		start := indexOf(gateOrder, from)
		if start < 0 {
			start = 0
		}
		for _, phase := range gateOrder[start:] {
			if err := e.executeGate(ctx, run, phase); err != nil {
				return e.fail(ctx, run, phase, err)
			}
		}
	}
	if err := e.executePR(ctx, run); err != nil {
		return e.fail(ctx, run, "pr", err)
	}
	run.Status, run.CurrentPhase, run.Error = "completed", "", ""
	if err := e.Store.UpdateRun(ctx, run); err != nil {
		return err
	}
	_, _ = e.Store.AppendEvent(ctx, run.ID, "run.completed", map[string]any{"pr_url": run.PRURL})
	return nil
}

func (e Engine) executeTickets(ctx context.Context, run *state.Run) error {
	run.CurrentPhase, run.Status = "code", "running"
	_ = e.Store.UpdateRun(ctx, run)
	_ = e.Store.SetPhase(ctx, run.ID, "code", "running", "")
	_, _ = e.Store.AppendEvent(ctx, run.ID, "phase.started", map[string]any{"phase": "code"})
	tickets, err := e.Store.ListTickets(ctx, run.ID)
	if err != nil {
		return err
	}
	waves := groupWaves(tickets)
	for _, wave := range waves {
		pending := make([]state.Ticket, 0, len(wave))
		for _, ticket := range wave {
			if ticket.Status != "completed" {
				pending = append(pending, ticket)
			}
		}
		if len(pending) == 0 {
			continue
		}
		baseline, err := repo.Git(ctx, run.Worktree, "rev-parse", "HEAD")
		if err != nil {
			return err
		}
		results, err := e.codeWave(ctx, run, pending, strings.TrimSpace(baseline))
		if err != nil {
			return err
		}
		sort.Slice(results, func(i, j int) bool { return results[i].ticket.Key < results[j].ticket.Key })
		for _, result := range results {
			if err := e.integrateTicket(ctx, run, result); err != nil {
				return err
			}
			if err := e.Store.CompleteTicket(ctx, run.ID, result.ticket.Key, result.agent, result.branch, result.head); err != nil {
				return err
			}
			_, _ = e.Store.AppendEvent(ctx, run.ID, "ticket.completed", map[string]any{"ticket": result.ticket.Key, "commit": result.head, "wave": result.ticket.Wave})
			_, _ = repo.Git(ctx, e.Root, "worktree", "remove", "--force", result.worktree)
			_, _ = repo.Git(ctx, e.Root, "branch", "-D", result.branch)
		}
		_, _ = e.Store.AppendEvent(ctx, run.ID, "wave.completed", map[string]any{"wave": wave[0].Wave, "tickets": len(wave)})
	}
	_ = e.Store.SetPhase(ctx, run.ID, "code", "completed", "")
	return nil
}

type codedTicket struct {
	ticket   state.Ticket
	agent    string
	branch   string
	worktree string
	baseline string
	head     string
}

func (e Engine) codeWave(ctx context.Context, run *state.Run, tickets []state.Ticket, baseline string) ([]codedTicket, error) {
	lease, _ := time.ParseDuration(e.Config.Execution.ClaimLease)
	if lease <= 0 {
		lease = 10 * time.Minute
	}
	results := make([]codedTicket, 0, len(tickets))
	for index := range tickets {
		ticket := tickets[index]
		agentID := run.ID + ":" + ticket.Key
		claimed, err := e.Store.ClaimTicket(ctx, run.ID, ticket.Key, agentID, lease)
		if err != nil {
			return nil, err
		}
		if !claimed {
			return nil, fmt.Errorf("ticket %s is already claimed", ticket.Key)
		}
		branch := "harness/" + run.ID + "/" + safeRef(ticket.Key)
		worktree := filepath.Join(filepath.Dir(run.Worktree), "tickets", safeRef(ticket.Key))
		// Explicit resume replaces a stale/failed ticket attempt while preserving its logs and database evidence.
		_, _ = repo.Git(ctx, e.Root, "worktree", "remove", "--force", worktree)
		_, _ = repo.Git(ctx, e.Root, "branch", "-D", branch)
		_ = os.MkdirAll(filepath.Dir(worktree), 0o700)
		if _, err := repo.Git(ctx, e.Root, "worktree", "add", "-b", branch, worktree, baseline); err != nil {
			_ = e.Store.FailTicket(ctx, run.ID, ticket.Key, agentID, err.Error())
			return nil, fmt.Errorf("create worktree for %s: %w", ticket.Key, err)
		}
		results = append(results, codedTicket{ticket: ticket, agent: agentID, branch: branch, worktree: worktree, baseline: baseline})
		_, _ = e.Store.AppendEvent(ctx, run.ID, "ticket.claimed", map[string]any{"ticket": ticket.Key, "wave": ticket.Wave, "worker": agentID})
	}

	limit := e.Config.Execution.Concurrency
	if limit < 1 {
		limit = 1
	}
	sem := make(chan struct{}, limit)
	var wg sync.WaitGroup
	var firstErr error
	var mu sync.Mutex
	for index := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			result := &results[i]
			err := e.runCoder(ctx, run, result, lease)
			if err != nil {
				_ = e.Store.FailTicket(context.Background(), run.ID, result.ticket.Key, result.agent, err.Error())
				mu.Lock()
				if firstErr == nil {
					firstErr = err
				}
				mu.Unlock()
			}
		}(index)
	}
	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}
	return results, nil
}

func (e Engine) runCoder(ctx context.Context, run *state.Run, result *codedTicket, lease time.Duration) error {
	agent, err := readAgent(result.worktree, e.Config.Agents["code"])
	if err != nil {
		return err
	}
	artifacts, _ := e.Store.ListArtifacts(ctx, run.ID)
	prompt := codePrompt(agent, result.ticket, artifacts, result.worktree)
	hbCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	go e.ticketHeartbeat(hbCtx, run.ID, result.ticket.Key, result.agent, lease)
	if _, err := e.runAgentAt(ctx, run, "code-"+safeRef(result.ticket.Key), result.worktree, prompt, "workspace-write"); err != nil {
		return fmt.Errorf("coder %s: %w", result.ticket.Key, err)
	}
	for index, check := range result.ticket.FocusedChecks {
		logPath := filepath.Join(e.Root, ".harness", "runs", run.ID, fmt.Sprintf("code-%s-check-%d.log", safeRef(result.ticket.Key), index+1))
		if err := runConfiguredCommand(ctx, result.worktree, check, logPath, e.Output); err != nil {
			return fmt.Errorf("coder %s focused check failed: %w", result.ticket.Key, err)
		}
	}
	status, err := repo.Git(ctx, result.worktree, "status", "--porcelain")
	if err != nil {
		return err
	}
	if strings.TrimSpace(status) != "" {
		return fmt.Errorf("coder %s left a dirty worktree: %s", result.ticket.Key, strings.TrimSpace(status))
	}
	head, err := repo.Git(ctx, result.worktree, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	result.head = strings.TrimSpace(head)
	countText, err := repo.Git(ctx, result.worktree, "rev-list", "--count", result.baseline+".."+result.head)
	if err != nil {
		return err
	}
	count, _ := strconv.Atoi(strings.TrimSpace(countText))
	if count < 1 {
		return fmt.Errorf("coder %s did not create a commit", result.ticket.Key)
	}
	changed, err := repo.Git(ctx, result.worktree, "diff", "--name-only", result.baseline+".."+result.head)
	if err != nil {
		return err
	}
	for _, path := range nonemptyLines(changed) {
		if !ticketOwns(result.ticket, path) {
			return fmt.Errorf("coder %s changed %s outside its owned paths", result.ticket.Key, path)
		}
	}
	return nil
}

func (e Engine) integrateTicket(ctx context.Context, run *state.Run, result codedTicket) error {
	commits, err := repo.Git(ctx, result.worktree, "rev-list", "--reverse", result.baseline+".."+result.head)
	if err != nil {
		return err
	}
	for _, commit := range nonemptyLines(commits) {
		if _, err := repo.Git(ctx, run.Worktree, "cherry-pick", commit); err != nil {
			if resolveErr := e.resolveConflict(ctx, run, result.ticket, err); resolveErr != nil {
				_, _ = repo.Git(context.Background(), run.Worktree, "cherry-pick", "--abort")
				return resolveErr
			}
		}
	}
	return nil
}

func (e Engine) resolveConflict(ctx context.Context, run *state.Run, ticket state.Ticket, cherryErr error) error {
	unresolved, _ := repo.Git(ctx, run.Worktree, "diff", "--name-only", "--diff-filter=U")
	allowed := nonemptyLines(unresolved)
	if len(allowed) == 0 {
		return fmt.Errorf("cherry-pick failed without unresolved paths: %w", cherryErr)
	}
	beforePaths, _ := repo.Git(ctx, run.Worktree, "diff", "--name-only", "HEAD")
	before := map[string]string{}
	for _, path := range nonemptyLines(beforePaths) {
		if contains(allowed, path) {
			continue
		}
		before[path], _ = repo.Git(ctx, run.Worktree, "diff", "HEAD", "--", path)
	}
	agent, err := readAgent(run.Worktree, e.Config.Agents["conflict"])
	if err != nil {
		return err
	}
	prompt := fmt.Sprintf("%s\n\n## Conflict contract\nTicket: %s\nUnresolved files (the only files you may modify):\n- %s\n\nResolve and stage the files, run focused checks, and do not commit or continue the cherry-pick.\n", agent, ticketJSON(ticket), strings.Join(allowed, "\n- "))
	if _, err := e.runAgent(ctx, run, "conflict-"+safeRef(ticket.Key), prompt, "workspace-write"); err != nil {
		return err
	}
	remaining, _ := repo.Git(ctx, run.Worktree, "diff", "--name-only", "--diff-filter=U")
	if strings.TrimSpace(remaining) != "" {
		return fmt.Errorf("conflict agent left unresolved files: %s", strings.TrimSpace(remaining))
	}
	changed, _ := repo.Git(ctx, run.Worktree, "diff", "--name-only", "HEAD")
	for _, path := range nonemptyLines(changed) {
		if contains(allowed, path) {
			continue
		}
		after, _ := repo.Git(ctx, run.Worktree, "diff", "HEAD", "--", path)
		if original, existed := before[path]; !existed || original != after {
			return fmt.Errorf("conflict agent changed %s outside unresolved files", path)
		}
	}
	for path := range before {
		if !contains(nonemptyLines(changed), path) {
			return fmt.Errorf("conflict agent removed staged change for %s outside unresolved files", path)
		}
	}
	for index, check := range ticket.FocusedChecks {
		logPath := filepath.Join(e.Root, ".harness", "runs", run.ID, fmt.Sprintf("conflict-%s-check-%d.log", safeRef(ticket.Key), index+1))
		if err := runConfiguredCommand(ctx, run.Worktree, check, logPath, e.Output); err != nil {
			return fmt.Errorf("conflict resolution focused check failed: %w", err)
		}
	}
	if _, err := repo.Git(ctx, run.Worktree, "cherry-pick", "--continue"); err != nil {
		return fmt.Errorf("continue cherry-pick: %w", err)
	}
	return nil
}

func (e Engine) executeGate(ctx context.Context, run *state.Run, phase string) error {
	command := strings.TrimSpace(e.Config.Commands[phase])
	run.CurrentPhase = phase
	_ = e.Store.UpdateRun(ctx, run)
	if command == "" {
		_ = e.Store.SetPhase(ctx, run.ID, phase, "skipped", "")
		_, _ = e.Store.AppendEvent(ctx, run.ID, "phase.skipped", map[string]any{"phase": phase, "reason": "no command configured"})
		return nil
	}
	_ = e.Store.SetPhase(ctx, run.ID, phase, "running", "")
	_, _ = e.Store.AppendEvent(ctx, run.ID, "phase.started", map[string]any{"phase": phase})
	logPath := filepath.Join(e.Root, ".harness", "runs", run.ID, phase+".log")
	var gateErr error
	for attempt := 0; attempt <= e.Config.Execution.GateRepairAttempts; attempt++ {
		gateErr = runConfiguredCommand(ctx, run.Worktree, command, logPath, e.Output)
		if gateErr == nil {
			_ = e.Store.SetPhase(ctx, run.ID, phase, "completed", "")
			_, _ = e.Store.AppendEvent(ctx, run.ID, "phase.completed", map[string]any{"phase": phase, "repair_attempts": attempt})
			return nil
		}
		if attempt == e.Config.Execution.GateRepairAttempts {
			break
		}
		_ = e.Store.IncrementPhaseAttempts(ctx, run.ID, phase)
		if err := e.repairGate(ctx, run, phase, command, gateErr, attempt+1); err != nil {
			return fmt.Errorf("%w; repair attempt %d did not produce a valid scoped commit: %v", gateErr, attempt+1, err)
		}
	}
	return fmt.Errorf("%s gate failed after %d repair attempts: %w", phase, e.Config.Execution.GateRepairAttempts, gateErr)
}

func (e Engine) repairGate(ctx context.Context, run *state.Run, phase, command string, failure error, attempt int) error {
	agent, err := readAgent(run.Worktree, e.Config.Agents[phase])
	if err != nil {
		return err
	}
	before, _ := repo.Git(ctx, run.Worktree, "rev-parse", "HEAD")
	prompt := fmt.Sprintf("%s\n\n## Repair contract\nRun the exact command below, repair its failure, and commit only the repair. Leave a clean worktree.\n\n```sh\n%s\n```\n\nAuthoritative engine failure:\n%s\n", agent, command, failure)
	if _, err := e.runAgent(ctx, run, fmt.Sprintf("%s-repair-%d", phase, attempt), prompt, "workspace-write"); err != nil {
		return err
	}
	status, _ := repo.Git(ctx, run.Worktree, "status", "--porcelain")
	if strings.TrimSpace(status) != "" {
		return fmt.Errorf("repair agent left a dirty worktree")
	}
	after, _ := repo.Git(ctx, run.Worktree, "rev-parse", "HEAD")
	if strings.TrimSpace(before) == strings.TrimSpace(after) {
		return fmt.Errorf("repair agent did not commit a repair")
	}
	changed, _ := repo.Git(ctx, run.Worktree, "diff", "--name-only", strings.TrimSpace(before)+".."+strings.TrimSpace(after))
	for _, path := range nonemptyLines(changed) {
		if strings.HasPrefix(path, ".harness/") || strings.HasPrefix(path, "docs/epics/") {
			return fmt.Errorf("repair commit changed protected path %s", path)
		}
	}
	return nil
}

type prOutput struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

func (e Engine) executePR(ctx context.Context, run *state.Run) error {
	run.CurrentPhase = "pr"
	_ = e.Store.UpdateRun(ctx, run)
	_ = e.Store.SetPhase(ctx, run.ID, "pr", "running", "")
	_, _ = e.Store.AppendEvent(ctx, run.ID, "phase.started", map[string]any{"phase": "pr"})
	epic, err := e.Store.GetEpic(ctx, run.EpicID)
	if err != nil {
		return err
	}
	artifacts, _ := e.Store.ListArtifacts(ctx, run.ID)
	tickets, _ := e.Store.ListTickets(ctx, run.ID)
	phases, _ := e.Store.ListPhases(ctx, run.ID)
	agent, err := readAgent(run.Worktree, e.Config.Agents["pr"])
	if err != nil {
		return err
	}
	prompt := prPrompt(agent, *epic, *run, artifacts, tickets, phases)
	result, err := e.runAgent(ctx, run, "pr", prompt, "read-only")
	if err != nil {
		return err
	}
	var prepared prOutput
	if err := json.Unmarshal([]byte(stripJSONFence(result.Output)), &prepared); err != nil || strings.TrimSpace(prepared.Title) == "" || strings.TrimSpace(prepared.Body) == "" {
		return fmt.Errorf("PR agent must return JSON with non-empty title and body")
	}
	if _, err := repo.Git(ctx, run.Worktree, "push", "-u", epic.UpstreamRemote, run.IntegrationBranch); err != nil {
		return fmt.Errorf("push integration branch: %w", err)
	}
	temp, err := os.CreateTemp("", "harness-pr-*.md")
	if err != nil {
		return err
	}
	name := temp.Name()
	defer os.Remove(name)
	if _, err := temp.WriteString(prepared.Body); err != nil {
		temp.Close()
		return err
	}
	_ = temp.Close()
	args := []string{"pr", "create", "--draft", "--base", epic.UpstreamBranch, "--head", run.IntegrationBranch, "--title", prepared.Title, "--body-file", name}
	url, err := repo.Command(ctx, run.Worktree, "gh", args...)
	if err != nil {
		return fmt.Errorf("create draft GitHub PR: %w", err)
	}
	run.PRURL = strings.TrimSpace(url)
	_ = e.Store.SetPhase(ctx, run.ID, "pr", "completed", "")
	_, _ = e.Store.AppendEvent(ctx, run.ID, "pr.created", map[string]any{"url": run.PRURL, "branch": run.IntegrationBranch})
	return nil
}

func (e Engine) validateRemote(ctx context.Context, run *state.Run) error {
	epic, err := e.Store.GetEpic(ctx, run.EpicID)
	if err != nil {
		return err
	}
	if _, err := repo.Command(ctx, e.Root, "gh", "auth", "status"); err != nil {
		return fmt.Errorf("GitHub CLI authentication is required before coding: %w", err)
	}
	if _, err := repo.Git(ctx, e.Root, "fetch", "--quiet", epic.UpstreamRemote, epic.UpstreamBranch); err != nil {
		return fmt.Errorf("fetch configured upstream: %w", err)
	}
	remoteRef := epic.UpstreamRemote + "/" + epic.UpstreamBranch
	if _, err := repo.Git(ctx, e.Root, "merge-base", "--is-ancestor", epic.BaseSHA, remoteRef); err != nil {
		return fmt.Errorf("epic base %s is not available on %s", epic.BaseSHA, remoteRef)
	}
	return nil
}

func (e Engine) Cleanup(ctx context.Context, runID string) error {
	run, err := e.Store.GetRun(ctx, runID)
	if err != nil {
		return err
	}
	if run.WorkerPID != 0 {
		return fmt.Errorf("run %s still has worker %d", runID, run.WorkerPID)
	}
	tickets, err := e.Store.ListTickets(ctx, runID)
	if err != nil {
		return err
	}
	for _, ticket := range tickets {
		worktree := filepath.Join(filepath.Dir(run.Worktree), "tickets", safeRef(ticket.Key))
		_, _ = repo.Git(ctx, e.Root, "worktree", "remove", "--force", worktree)
		branch := ticket.Branch
		if branch == "" {
			branch = "harness/" + run.ID + "/" + safeRef(ticket.Key)
		}
		_, _ = repo.Git(ctx, e.Root, "branch", "-D", branch)
	}
	if _, err := repo.Git(ctx, e.Root, "worktree", "remove", "--force", run.Worktree); err != nil && !os.IsNotExist(err) {
		return err
	}
	if _, err := repo.Git(ctx, e.Root, "branch", "-D", run.IntegrationBranch); err != nil {
		return fmt.Errorf("delete integration branch: %w", err)
	}
	_ = os.RemoveAll(filepath.Dir(run.Worktree))
	_, _ = e.Store.AppendEvent(ctx, run.ID, "run.cleaned", map[string]any{"worktree": run.Worktree})
	return nil
}

func (e Engine) Detail(ctx context.Context, runID string) (state.RunDetail, error) {
	run, err := e.Store.GetRun(ctx, runID)
	if err != nil {
		return state.RunDetail{}, err
	}
	phases, err := e.Store.ListPhases(ctx, runID)
	if err != nil {
		return state.RunDetail{}, err
	}
	tickets, err := e.Store.ListTickets(ctx, runID)
	if err != nil {
		return state.RunDetail{}, err
	}
	artifacts, err := e.Store.ListArtifacts(ctx, runID)
	return state.RunDetail{Run: *run, Phases: phases, Tickets: tickets, Artifacts: artifacts}, err
}

func (e Engine) fail(ctx context.Context, run *state.Run, phase string, failure error) error {
	run.Status, run.CurrentPhase, run.Error = "failed", phase, failure.Error()
	_ = e.Store.UpdateRun(ctx, run)
	_ = e.Store.SetPhase(ctx, run.ID, phase, "failed", failure.Error())
	_, _ = e.Store.AppendEvent(ctx, run.ID, "run.failed", map[string]any{"phase": phase, "error": failure.Error(), "resume_command": "harness run resume " + run.ID + " --from " + phase + " --detach --yes --json"})
	return failure
}

func (e Engine) runAgent(ctx context.Context, run *state.Run, name, prompt, sandbox string) (runner.Result, error) {
	return e.runAgentAt(ctx, run, name, run.Worktree, prompt, sandbox)
}

func (e Engine) runAgentAt(ctx context.Context, run *state.Run, name, root, prompt, sandbox string) (runner.Result, error) {
	base := filepath.Join(e.Root, ".harness", "runs", run.ID)
	return e.Runner.Run(ctx, runner.Request{Root: root, Prompt: prompt, Sandbox: sandbox, Model: e.Config.Runner.Model, ReasoningEffort: e.Config.Runner.ReasoningEffort, OutputPath: filepath.Join(base, name+".out"), LogPath: filepath.Join(base, name+".log")})
}

func (e Engine) writePlanningArtifacts(run *state.Run, bundle PlanningBundle) ([]state.Artifact, error) {
	dir := filepath.ToSlash(filepath.Join(e.Config.Artifacts.Directory, run.EpicID))
	files := []struct{ typ, name, body string }{{"prd", "PRD.md", bundle.PRDMarkdown}, {"adr", "ADR.md", bundle.ADRMarkdown}, {"validation_plan", "VALIDATION_PLAN.md", bundle.ValidationPlanMarkdown}, {"ticket_plan", "TICKETS.md", bundle.TicketPlanMarkdown()}}
	artifacts := make([]state.Artifact, 0, len(files))
	for _, file := range files {
		rel := filepath.ToSlash(filepath.Join(dir, file.name))
		body := []byte(strings.TrimSpace(file.body) + "\n")
		path := filepath.Join(run.Worktree, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(path, body, 0o644); err != nil {
			return nil, err
		}
		hash := sha256.Sum256(body)
		artifacts = append(artifacts, state.Artifact{ID: state.NewID("artifact"), RunID: run.ID, Type: file.typ, Path: rel, SHA256: hex.EncodeToString(hash[:]), CreatedAt: state.Now()})
	}
	return artifacts, nil
}

func (e Engine) workerHeartbeat(ctx context.Context, runID string, pid int, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := e.Store.HeartbeatWorker(ctx, runID, pid); err != nil {
				return
			}
		}
	}
}

func (e Engine) ticketHeartbeat(ctx context.Context, runID, key, agent string, lease time.Duration) {
	interval := lease / 3
	if interval > time.Minute {
		interval = time.Minute
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := e.Store.HeartbeatTicket(ctx, runID, key, agent, lease); err != nil {
				return
			}
		}
	}
}

func planPrompt(agent string, epic state.Epic, feedback string) string {
	return fmt.Sprintf("%s\n\n## Engine contract\nReturn exactly one JSON object matching the output schema. Do not edit files. The engine validates the graph, computes waves, writes all four artifacts, and commits them.\n\nEpic title: %s\n\nEpic intent:\n%s\n\nReplanning feedback:\n%s\n", agent, epic.Title, epic.Body, feedback)
}

func codePrompt(agent string, ticket state.Ticket, artifacts []state.Artifact, integration string) string {
	var links []string
	for _, artifact := range artifacts {
		links = append(links, filepath.Join(integration, filepath.FromSlash(artifact.Path)))
	}
	return fmt.Sprintf("%s\n\n## Engine ticket contract\n%s\n\nPlanning artifacts:\n- %s\n\nFollow red-green-refactor TDD. Commit only this ticket's changes, do not push, and leave a clean worktree.\n", agent, ticketJSON(ticket), strings.Join(links, "\n- "))
}

func prPrompt(agent string, epic state.Epic, run state.Run, artifacts []state.Artifact, tickets []state.Ticket, phases []state.Phase) string {
	payload := map[string]any{"epic": epic, "run": run, "artifacts": artifacts, "tickets": tickets, "phases": phases}
	body, _ := json.MarshalIndent(payload, "", "  ")
	return agent + "\n\n## PR evidence\nReturn exactly one JSON object with `title` and Markdown `body`. Do not run git, gh, or edit files.\n\n" + string(body)
}

func ticketJSON(ticket state.Ticket) string {
	body, _ := json.MarshalIndent(ticket, "", "  ")
	return string(body)
}
func readAgent(root, rel string) (string, error) {
	body, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return "", fmt.Errorf("read agent %s: %w", rel, err)
	}
	return string(body), nil
}
func stripJSONFence(v string) string {
	v = strings.TrimSpace(v)
	if strings.HasPrefix(v, "```") {
		lines := strings.Split(v, "\n")
		if len(lines) >= 3 {
			lines = lines[1 : len(lines)-1]
			v = strings.Join(lines, "\n")
		}
	}
	return strings.TrimSpace(v)
}
func safeRef(v string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(v) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String(), "-")
}
func waveCount(tickets []state.Ticket) int {
	max := 0
	for _, ticket := range tickets {
		if ticket.Wave > max {
			max = ticket.Wave
		}
	}
	return max
}
func groupWaves(tickets []state.Ticket) [][]state.Ticket {
	by := map[int][]state.Ticket{}
	var keys []int
	for _, t := range tickets {
		if _, ok := by[t.Wave]; !ok {
			keys = append(keys, t.Wave)
		}
		by[t.Wave] = append(by[t.Wave], t)
	}
	sort.Ints(keys)
	var out [][]state.Ticket
	for _, key := range keys {
		out = append(out, by[key])
	}
	return out
}
func ticketOwns(ticket state.Ticket, path string) bool {
	if len(ticket.OwnedPaths) == 0 {
		return !strings.HasPrefix(path, ".harness/") && !strings.HasPrefix(path, "docs/epics/")
	}
	clean := strings.TrimSuffix(filepath.ToSlash(filepath.Clean(path)), "/")
	for _, owned := range ticket.OwnedPaths {
		prefix := strings.TrimSuffix(filepath.ToSlash(filepath.Clean(owned)), "/")
		if prefix == "." || clean == prefix || strings.HasPrefix(clean, prefix+"/") {
			return true
		}
	}
	return false
}
func nonemptyLines(v string) []string {
	var out []string
	for _, line := range strings.Split(v, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}
func contains(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}
func indexOf(values []string, value string) int {
	for i, candidate := range values {
		if candidate == value {
			return i
		}
	}
	return -1
}
