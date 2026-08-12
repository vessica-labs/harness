package runner

import "context"

type Request struct {
	Root            string
	Prompt          string
	Sandbox         string
	Model           string
	ReasoningEffort string
	OutputPath      string
	LogPath         string
}

type Result struct {
	Output string `json:"output"`
}

type Runner interface {
	Run(context.Context, Request) (Result, error)
}
