package state

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

type Store struct {
	db      *sql.DB
	root    string
	eventMu sync.Mutex
}

func Open(root string) (*Store, error) {
	dir := filepath.Join(root, ".harness")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create harness state directory: %w", err)
	}
	path := filepath.Join(dir, "state.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open harness state: %w", err)
	}
	db.SetMaxOpenConns(8)
	store := &Store{db: db, root: root}
	if err := store.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	_ = os.Chmod(path, 0o600)
	return store, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate() error {
	statements := []string{
		`PRAGMA journal_mode=WAL`,
		`PRAGMA busy_timeout=5000`,
		`CREATE TABLE IF NOT EXISTS schema_meta (version INTEGER NOT NULL)`,
		`INSERT INTO schema_meta(version) SELECT 2 WHERE NOT EXISTS (SELECT 1 FROM schema_meta)`,
		`CREATE TABLE IF NOT EXISTS epics (
			id TEXT PRIMARY KEY, title TEXT NOT NULL, body TEXT NOT NULL, status TEXT NOT NULL,
			base_sha TEXT NOT NULL, base_branch TEXT NOT NULL, upstream_remote TEXT NOT NULL,
			upstream_branch TEXT NOT NULL, created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS runs (
			id TEXT PRIMARY KEY, epic_id TEXT NOT NULL, status TEXT NOT NULL, current_phase TEXT NOT NULL DEFAULT '',
			base_sha TEXT NOT NULL, integration_branch TEXT NOT NULL, worktree TEXT NOT NULL,
			complexity TEXT NOT NULL DEFAULT '', complexity_reason TEXT NOT NULL DEFAULT '', worker_pid INTEGER NOT NULL DEFAULT 0,
			worker_heartbeat TEXT NOT NULL DEFAULT '', pr_url TEXT NOT NULL DEFAULT '', error TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS phases (
			run_id TEXT NOT NULL, name TEXT NOT NULL, status TEXT NOT NULL, error TEXT NOT NULL DEFAULT '',
			attempts INTEGER NOT NULL DEFAULT 0, started_at TEXT NOT NULL DEFAULT '', finished_at TEXT NOT NULL DEFAULT '', PRIMARY KEY(run_id,name))`,
		`CREATE TABLE IF NOT EXISTS artifacts (
			id TEXT PRIMARY KEY, run_id TEXT NOT NULL, type TEXT NOT NULL, path TEXT NOT NULL,
			sha256 TEXT NOT NULL, created_at TEXT NOT NULL, UNIQUE(run_id,type))`,
		`CREATE TABLE IF NOT EXISTS tickets (
			id TEXT PRIMARY KEY, run_id TEXT NOT NULL, key_n TEXT NOT NULL, type TEXT NOT NULL, title TEXT NOT NULL,
			body TEXT NOT NULL, acceptance_json TEXT NOT NULL, owned_paths_json TEXT NOT NULL, focused_checks_json TEXT NOT NULL,
			split_justification TEXT NOT NULL, estimated_complexity TEXT NOT NULL, wave INTEGER NOT NULL,
			status TEXT NOT NULL, agent_id TEXT NOT NULL DEFAULT '', lease_until TEXT NOT NULL DEFAULT '', branch TEXT NOT NULL DEFAULT '',
			commit_sha TEXT NOT NULL DEFAULT '', error TEXT NOT NULL DEFAULT '', UNIQUE(run_id,key_n))`,
		`CREATE TABLE IF NOT EXISTS ticket_dependencies (
			run_id TEXT NOT NULL, ticket_key TEXT NOT NULL, dependency_key TEXT NOT NULL,
			PRIMARY KEY(run_id,ticket_key,dependency_key))`,
		`CREATE TABLE IF NOT EXISTS events (
			seq INTEGER PRIMARY KEY AUTOINCREMENT, run_id TEXT NOT NULL, type TEXT NOT NULL,
			timestamp TEXT NOT NULL, payload_json TEXT NOT NULL)`,
		`CREATE INDEX IF NOT EXISTS idx_events_run_seq ON events(run_id,seq)`,
		`CREATE TABLE IF NOT EXISTS idempotency (
			key_n TEXT PRIMARY KEY, operation TEXT NOT NULL, result_json TEXT NOT NULL, created_at TEXT NOT NULL)`,
	}
	for _, statement := range statements {
		if _, err := s.db.Exec(statement); err != nil {
			return fmt.Errorf("migrate harness state: %w", err)
		}
	}
	hasAttempts, err := s.tableHasColumn("phases", "attempts")
	if err != nil {
		return err
	}
	if !hasAttempts {
		if _, err := s.db.Exec(`ALTER TABLE phases ADD COLUMN attempts INTEGER NOT NULL DEFAULT 0`); err != nil {
			return fmt.Errorf("migrate harness phase attempts: %w", err)
		}
	}
	if _, err := s.db.Exec(`UPDATE schema_meta SET version=2`); err != nil {
		return fmt.Errorf("record harness schema version: %w", err)
	}
	return nil
}

func (s *Store) tableHasColumn(table, column string) (bool, error) {
	rows, err := s.db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var cid, notNull, primaryKey int
		var name, kind string
		var defaultValue any
		if err := rows.Scan(&cid, &name, &kind, &notNull, &defaultValue, &primaryKey); err != nil {
			return false, err
		}
		if name == column {
			return true, nil
		}
	}
	return false, rows.Err()
}

func NewID(prefix string) string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

func Now() string { return time.Now().UTC().Format(time.RFC3339Nano) }

func (s *Store) CreateEpic(ctx context.Context, spec EpicSpec, baseSHA, baseBranch, remote, upstream, idempotencyKey string) (*Epic, error) {
	spec.Title = strings.TrimSpace(spec.Title)
	spec.Body = strings.TrimSpace(spec.Body)
	if spec.Title == "" || spec.Body == "" {
		return nil, fmt.Errorf("epic title and body are required")
	}
	if idempotencyKey != "" {
		if raw, err := s.idempotentResult(ctx, idempotencyKey, "epic.create"); err == nil {
			var epic Epic
			if json.Unmarshal([]byte(raw), &epic) == nil {
				return &epic, nil
			}
		} else if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
	}
	now := Now()
	epic := &Epic{ID: NewID("epic"), Title: spec.Title, Body: spec.Body, Status: "created", BaseSHA: baseSHA,
		BaseBranch: baseBranch, UpstreamRemote: remote, UpstreamBranch: upstream, CreatedAt: now, UpdatedAt: now}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `INSERT INTO epics(id,title,body,status,base_sha,base_branch,upstream_remote,upstream_branch,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?)`,
		epic.ID, epic.Title, epic.Body, epic.Status, epic.BaseSHA, epic.BaseBranch, epic.UpstreamRemote, epic.UpstreamBranch, now, now)
	if err != nil {
		return nil, err
	}
	if idempotencyKey != "" {
		body, _ := json.Marshal(epic)
		if _, err := tx.ExecContext(ctx, `INSERT INTO idempotency(key_n,operation,result_json,created_at) VALUES(?,?,?,?)`, idempotencyKey, "epic.create", body, now); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return epic, nil
}

func (s *Store) idempotentResult(ctx context.Context, key, operation string) (string, error) {
	var storedOperation, result string
	err := s.db.QueryRowContext(ctx, `SELECT operation,result_json FROM idempotency WHERE key_n=?`, key).Scan(&storedOperation, &result)
	if err != nil {
		return "", err
	}
	if storedOperation != operation {
		return "", fmt.Errorf("idempotency key already used for %s", storedOperation)
	}
	return result, nil
}

func (s *Store) GetEpic(ctx context.Context, id string) (*Epic, error) {
	var e Epic
	err := s.db.QueryRowContext(ctx, `SELECT id,title,body,status,base_sha,base_branch,upstream_remote,upstream_branch,created_at,updated_at FROM epics WHERE id=?`, id).
		Scan(&e.ID, &e.Title, &e.Body, &e.Status, &e.BaseSHA, &e.BaseBranch, &e.UpstreamRemote, &e.UpstreamBranch, &e.CreatedAt, &e.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("epic not found: %s", id)
	}
	return &e, err
}

func (s *Store) ListEpics(ctx context.Context) ([]Epic, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,title,body,status,base_sha,base_branch,upstream_remote,upstream_branch,created_at,updated_at FROM epics ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Epic, 0)
	for rows.Next() {
		var e Epic
		if err := rows.Scan(&e.ID, &e.Title, &e.Body, &e.Status, &e.BaseSHA, &e.BaseBranch, &e.UpstreamRemote, &e.UpstreamBranch, &e.CreatedAt, &e.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

var phaseOrder = []string{"plan", "code", "lint", "build", "validate", "pr"}

func (s *Store) CreateRun(ctx context.Context, epic *Epic, id, branch, worktree string) (*Run, error) {
	now := Now()
	if strings.TrimSpace(id) == "" {
		id = NewID("run")
	}
	r := &Run{ID: id, EpicID: epic.ID, Status: "planning", CurrentPhase: "plan", BaseSHA: epic.BaseSHA, IntegrationBranch: branch, Worktree: worktree, CreatedAt: now, UpdatedAt: now}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `INSERT INTO runs(id,epic_id,status,current_phase,base_sha,integration_branch,worktree,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?)`, r.ID, r.EpicID, r.Status, r.CurrentPhase, r.BaseSHA, r.IntegrationBranch, r.Worktree, now, now); err != nil {
		return nil, err
	}
	for _, p := range phaseOrder {
		status := "pending"
		if p == "plan" {
			status = "running"
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO phases(run_id,name,status,started_at) VALUES(?,?,?,?)`, r.ID, p, status, map[bool]string{true: now, false: ""}[p == "plan"]); err != nil {
			return nil, err
		}
	}
	if _, err = tx.ExecContext(ctx, `UPDATE epics SET status='planning',updated_at=? WHERE id=?`, now, epic.ID); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return r, nil
}

func (s *Store) GetRun(ctx context.Context, id string) (*Run, error) {
	var r Run
	err := s.db.QueryRowContext(ctx, `SELECT id,epic_id,status,current_phase,base_sha,integration_branch,worktree,complexity,complexity_reason,worker_pid,worker_heartbeat,pr_url,error,created_at,updated_at FROM runs WHERE id=?`, id).Scan(&r.ID, &r.EpicID, &r.Status, &r.CurrentPhase, &r.BaseSHA, &r.IntegrationBranch, &r.Worktree, &r.Complexity, &r.ComplexityReason, &r.WorkerPID, &r.WorkerHeartbeat, &r.PRURL, &r.Error, &r.CreatedAt, &r.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("run not found: %s", id)
	}
	return &r, err
}

func (s *Store) GetRunForEpic(ctx context.Context, epicID string) (*Run, error) {
	var id string
	err := s.db.QueryRowContext(ctx, `SELECT id FROM runs WHERE epic_id=? ORDER BY created_at DESC LIMIT 1`, epicID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return s.GetRun(ctx, id)
}

func (s *Store) ListRuns(ctx context.Context) ([]Run, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,epic_id,status,current_phase,base_sha,integration_branch,worktree,complexity,complexity_reason,worker_pid,worker_heartbeat,pr_url,error,created_at,updated_at FROM runs ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Run, 0)
	for rows.Next() {
		var r Run
		if err := rows.Scan(&r.ID, &r.EpicID, &r.Status, &r.CurrentPhase, &r.BaseSHA, &r.IntegrationBranch, &r.Worktree, &r.Complexity, &r.ComplexityReason, &r.WorkerPID, &r.WorkerHeartbeat, &r.PRURL, &r.Error, &r.CreatedAt, &r.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) UpdateRun(ctx context.Context, r *Run) error {
	r.UpdatedAt = Now()
	_, err := s.db.ExecContext(ctx, `UPDATE runs SET status=?,current_phase=?,complexity=?,complexity_reason=?,worker_pid=?,worker_heartbeat=?,pr_url=?,error=?,updated_at=? WHERE id=?`, r.Status, r.CurrentPhase, r.Complexity, r.ComplexityReason, r.WorkerPID, r.WorkerHeartbeat, r.PRURL, r.Error, r.UpdatedAt, r.ID)
	return err
}

func (s *Store) SetPhase(ctx context.Context, runID, name, status, phaseErr string) error {
	now := Now()
	started, finished := "", ""
	if status == "running" {
		started = now
	}
	if status == "completed" || status == "failed" {
		finished = now
	}
	_, err := s.db.ExecContext(ctx, `UPDATE phases SET status=?,error=?,started_at=CASE WHEN ?!='' THEN ? ELSE started_at END,finished_at=CASE WHEN ?!='' THEN ? ELSE finished_at END WHERE run_id=? AND name=?`, status, phaseErr, started, started, finished, finished, runID, name)
	return err
}

func (s *Store) IncrementPhaseAttempts(ctx context.Context, runID, name string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE phases SET attempts=attempts+1 WHERE run_id=? AND name=?`, runID, name)
	return err
}

func (s *Store) ListPhases(ctx context.Context, runID string) ([]Phase, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT run_id,name,status,attempts,started_at,finished_at,error FROM phases WHERE run_id=? ORDER BY CASE name WHEN 'plan' THEN 1 WHEN 'code' THEN 2 WHEN 'lint' THEN 3 WHEN 'build' THEN 4 WHEN 'validate' THEN 5 ELSE 6 END`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Phase, 0)
	for rows.Next() {
		var phase Phase
		if err := rows.Scan(&phase.RunID, &phase.Name, &phase.Status, &phase.Attempts, &phase.StartedAt, &phase.FinishedAt, &phase.Error); err != nil {
			return nil, err
		}
		out = append(out, phase)
	}
	return out, rows.Err()
}

func (s *Store) ResumeFrom(ctx context.Context, runID, from string) error {
	order := map[string]int{"plan": 0, "code": 1, "lint": 2, "build": 3, "validate": 4, "pr": 5}
	start, ok := order[from]
	if !ok {
		return fmt.Errorf("unknown resume phase %q", from)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for name, index := range order {
		if index >= start {
			if _, err := tx.ExecContext(ctx, `UPDATE phases SET status='pending',attempts=0,started_at='',finished_at='',error='' WHERE run_id=? AND name=?`, runID, name); err != nil {
				return err
			}
		}
	}
	if from == "code" {
		if _, err := tx.ExecContext(ctx, `UPDATE tickets SET status='pending',agent_id='',lease_until='',branch='',commit_sha='',error='' WHERE run_id=? AND status!='completed'`, runID); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE runs SET status='running',current_phase=?,worker_pid=0,worker_heartbeat='',error='',updated_at=? WHERE id=?`, from, Now(), runID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ClaimWorker(ctx context.Context, runID string, pid int, staleAfter time.Duration) (bool, error) {
	cutoff := time.Now().Add(-staleAfter).UTC().Format(time.RFC3339Nano)
	now := Now()
	res, err := s.db.ExecContext(ctx, `UPDATE runs SET worker_pid=?,worker_heartbeat=?,updated_at=? WHERE id=? AND (worker_pid=0 OR worker_heartbeat='' OR worker_heartbeat<?)`, pid, now, now, runID, cutoff)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}
func (s *Store) HeartbeatWorker(ctx context.Context, runID string, pid int) error {
	now := Now()
	res, err := s.db.ExecContext(ctx, `UPDATE runs SET worker_heartbeat=?,updated_at=? WHERE id=? AND worker_pid=?`, now, now, runID, pid)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return fmt.Errorf("run worker ownership lost")
	}
	return nil
}
func (s *Store) ReleaseWorker(ctx context.Context, runID string, pid int) error {
	_, err := s.db.ExecContext(ctx, `UPDATE runs SET worker_pid=0,worker_heartbeat='',updated_at=? WHERE id=? AND worker_pid=?`, Now(), runID, pid)
	return err
}

func marshalStrings(v []string) string { b, _ := json.Marshal(v); return string(b) }
func unmarshalStrings(v string) []string {
	out := make([]string, 0)
	_ = json.Unmarshal([]byte(v), &out)
	return out
}

func (s *Store) ReplacePlan(ctx context.Context, runID, complexity, reason string, artifacts []Artifact, tickets []Ticket) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var claimed int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM tickets WHERE run_id=? AND status!='pending'`, runID).Scan(&claimed); err != nil {
		return err
	}
	if claimed > 0 {
		return fmt.Errorf("cannot replan after ticket work has started")
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM ticket_dependencies WHERE run_id=?`, runID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM tickets WHERE run_id=?`, runID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM artifacts WHERE run_id=?`, runID); err != nil {
		return err
	}
	for _, a := range artifacts {
		if _, err = tx.ExecContext(ctx, `INSERT INTO artifacts(id,run_id,type,path,sha256,created_at) VALUES(?,?,?,?,?,?)`, a.ID, runID, a.Type, a.Path, a.SHA256, a.CreatedAt); err != nil {
			return err
		}
	}
	for _, t := range tickets {
		if _, err = tx.ExecContext(ctx, `INSERT INTO tickets(id,run_id,key_n,type,title,body,acceptance_json,owned_paths_json,focused_checks_json,split_justification,estimated_complexity,wave,status) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`, t.ID, runID, t.Key, t.Type, t.Title, t.Body, marshalStrings(t.AcceptanceCriteria), marshalStrings(t.OwnedPaths), marshalStrings(t.FocusedChecks), t.SplitJustification, t.EstimatedComplexity, t.Wave, "pending"); err != nil {
			return err
		}
		for _, dep := range t.DependsOn {
			if _, err = tx.ExecContext(ctx, `INSERT INTO ticket_dependencies(run_id,ticket_key,dependency_key) VALUES(?,?,?)`, runID, t.Key, dep); err != nil {
				return err
			}
		}
	}
	if _, err = tx.ExecContext(ctx, `UPDATE runs SET complexity=?,complexity_reason=?,status='awaiting_coding',current_phase='',updated_at=? WHERE id=?`, complexity, reason, Now(), runID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE phases SET status='completed',finished_at=? WHERE run_id=? AND name='plan'`, Now(), runID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ListArtifacts(ctx context.Context, runID string) ([]Artifact, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,run_id,type,path,sha256,created_at FROM artifacts WHERE run_id=? ORDER BY type`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Artifact, 0)
	for rows.Next() {
		var a Artifact
		if err := rows.Scan(&a.ID, &a.RunID, &a.Type, &a.Path, &a.SHA256, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) ListTickets(ctx context.Context, runID string) ([]Ticket, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,run_id,key_n,type,title,body,acceptance_json,owned_paths_json,focused_checks_json,split_justification,estimated_complexity,wave,status,agent_id,lease_until,branch,commit_sha,error FROM tickets WHERE run_id=? ORDER BY wave,key_n`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Ticket, 0)
	for rows.Next() {
		var t Ticket
		var ac, op, fc string
		if err := rows.Scan(&t.ID, &t.RunID, &t.Key, &t.Type, &t.Title, &t.Body, &ac, &op, &fc, &t.SplitJustification, &t.EstimatedComplexity, &t.Wave, &t.Status, &t.AgentID, &t.LeaseUntil, &t.Branch, &t.CommitSHA, &t.Error); err != nil {
			return nil, err
		}
		t.AcceptanceCriteria = unmarshalStrings(ac)
		t.OwnedPaths = unmarshalStrings(op)
		t.FocusedChecks = unmarshalStrings(fc)
		deps, err := s.dependencies(ctx, runID, t.Key)
		if err != nil {
			return nil, err
		}
		t.DependsOn = deps
		out = append(out, t)
	}
	return out, rows.Err()
}
func (s *Store) dependencies(ctx context.Context, runID, key string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT dependency_key FROM ticket_dependencies WHERE run_id=? AND ticket_key=? ORDER BY dependency_key`, runID, key)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]string, 0)
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Store) ClaimTicket(ctx context.Context, runID, key, agent string, lease time.Duration) (bool, error) {
	now := time.Now().UTC()
	until := now.Add(lease).Format(time.RFC3339Nano)
	res, err := s.db.ExecContext(ctx, `UPDATE tickets SET status='claimed',agent_id=?,lease_until=?,error='' WHERE run_id=? AND key_n=? AND (status='pending' OR (status='claimed' AND lease_until<?))`, agent, until, runID, key, now.Format(time.RFC3339Nano))
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}
func (s *Store) HeartbeatTicket(ctx context.Context, runID, key, agent string, lease time.Duration) error {
	res, err := s.db.ExecContext(ctx, `UPDATE tickets SET lease_until=? WHERE run_id=? AND key_n=? AND status='claimed' AND agent_id=?`, time.Now().UTC().Add(lease).Format(time.RFC3339Nano), runID, key, agent)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return fmt.Errorf("ticket claim lost: %s", key)
	}
	return nil
}
func (s *Store) CompleteTicket(ctx context.Context, runID, key, agent, branch, commit string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE tickets SET status='completed',branch=?,commit_sha=?,lease_until='' WHERE run_id=? AND key_n=? AND agent_id=?`, branch, commit, runID, key, agent)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return fmt.Errorf("ticket claim lost: %s", key)
	}
	return nil
}
func (s *Store) FailTicket(ctx context.Context, runID, key, agent, message string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE tickets SET status='failed',error=?,lease_until='' WHERE run_id=? AND key_n=? AND agent_id=?`, message, runID, key, agent)
	return err
}

func (s *Store) AppendEvent(ctx context.Context, runID, typ string, payload map[string]any) (Event, error) {
	s.eventMu.Lock()
	defer s.eventMu.Unlock()
	if payload == nil {
		payload = map[string]any{}
	}
	body, _ := json.Marshal(payload)
	timestamp := Now()
	res, err := s.db.ExecContext(ctx, `INSERT INTO events(run_id,type,timestamp,payload_json) VALUES(?,?,?,?)`, runID, typ, timestamp, string(body))
	if err != nil {
		return Event{}, err
	}
	seq, _ := res.LastInsertId()
	event := Event{Seq: seq, RunID: runID, Type: typ, Timestamp: timestamp, Payload: payload}
	if err := s.mirrorEvent(event); err != nil {
		return Event{}, err
	}
	return event, nil
}
func (s *Store) mirrorEvent(event Event) error {
	dir := filepath.Join(s.root, ".harness", "runs", event.RunID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, "events.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	body, _ := json.Marshal(event)
	_, err = f.Write(append(body, '\n'))
	return err
}
func (s *Store) ListEvents(ctx context.Context, runID string, after int64) ([]Event, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT seq,run_id,type,timestamp,payload_json FROM events WHERE run_id=? AND seq>? ORDER BY seq`, runID, after)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Event, 0)
	for rows.Next() {
		var e Event
		var raw string
		if err := rows.Scan(&e.Seq, &e.RunID, &e.Type, &e.Timestamp, &raw); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(raw), &e.Payload)
		out = append(out, e)
	}
	return out, rows.Err()
}

func SortTickets(tickets []Ticket) {
	sort.Slice(tickets, func(i, j int) bool {
		if tickets[i].Wave == tickets[j].Wave {
			return tickets[i].Key < tickets[j].Key
		}
		return tickets[i].Wave < tickets[j].Wave
	})
}
