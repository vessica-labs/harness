package state

type Epic struct {
	ID             string `json:"id"`
	Title          string `json:"title"`
	Body           string `json:"body"`
	Status         string `json:"status"`
	BaseSHA        string `json:"base_sha"`
	BaseBranch     string `json:"base_branch"`
	UpstreamRemote string `json:"upstream_remote"`
	UpstreamBranch string `json:"upstream_branch"`
	CreatedAt      string `json:"created_at"`
	UpdatedAt      string `json:"updated_at"`
}

type Run struct {
	ID                string `json:"id"`
	EpicID            string `json:"epic_id"`
	Status            string `json:"status"`
	CurrentPhase      string `json:"current_phase,omitempty"`
	BaseSHA           string `json:"base_sha"`
	IntegrationBranch string `json:"integration_branch"`
	Worktree          string `json:"worktree"`
	Complexity        string `json:"complexity,omitempty"`
	ComplexityReason  string `json:"complexity_rationale,omitempty"`
	WorkerPID         int    `json:"worker_pid,omitempty"`
	WorkerHeartbeat   string `json:"worker_heartbeat,omitempty"`
	PRURL             string `json:"pr_url,omitempty"`
	Error             string `json:"error,omitempty"`
	CreatedAt         string `json:"created_at"`
	UpdatedAt         string `json:"updated_at"`
}

type Phase struct {
	RunID      string `json:"run_id"`
	Name       string `json:"name"`
	Status     string `json:"status"`
	Attempts   int    `json:"attempts"`
	StartedAt  string `json:"started_at,omitempty"`
	FinishedAt string `json:"finished_at,omitempty"`
	Error      string `json:"error,omitempty"`
}

type RunDetail struct {
	Run       Run        `json:"run"`
	Phases    []Phase    `json:"phases"`
	Tickets   []Ticket   `json:"tickets"`
	Artifacts []Artifact `json:"artifacts"`
}

type Artifact struct {
	ID        string `json:"id"`
	RunID     string `json:"run_id"`
	Type      string `json:"type"`
	Path      string `json:"path"`
	SHA256    string `json:"sha256"`
	CreatedAt string `json:"created_at"`
}

type Ticket struct {
	ID                  string   `json:"id"`
	RunID               string   `json:"run_id"`
	Key                 string   `json:"key"`
	Type                string   `json:"type"`
	Title               string   `json:"title"`
	Body                string   `json:"body"`
	AcceptanceCriteria  []string `json:"acceptance_criteria"`
	OwnedPaths          []string `json:"owned_paths"`
	FocusedChecks       []string `json:"focused_checks"`
	SplitJustification  string   `json:"split_justification,omitempty"`
	EstimatedComplexity string   `json:"estimated_complexity"`
	DependsOn           []string `json:"depends_on"`
	Wave                int      `json:"wave"`
	Status              string   `json:"status"`
	AgentID             string   `json:"agent_id,omitempty"`
	LeaseUntil          string   `json:"lease_until,omitempty"`
	Branch              string   `json:"branch,omitempty"`
	CommitSHA           string   `json:"commit_sha,omitempty"`
	Error               string   `json:"error,omitempty"`
}

type Event struct {
	Seq       int64          `json:"seq"`
	RunID     string         `json:"run_id"`
	Type      string         `json:"type"`
	Timestamp string         `json:"timestamp"`
	Payload   map[string]any `json:"payload"`
}

type EpicSpec struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}
