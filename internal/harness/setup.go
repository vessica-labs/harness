package harness

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/vessica-labs/vessica-harness/internal/config"
	"github.com/vessica-labs/vessica-harness/internal/inspect"
)

type SetupResult struct {
	Root      string   `json:"root"`
	Created   []string `json:"created"`
	Preserved []string `json:"preserved"`
	DryRun    bool     `json:"dry_run"`
}

func Setup(root string, forceAgents, dryRun bool) (SetupResult, error) {
	report, err := inspect.Repository(root)
	if err != nil {
		return SetupResult{}, err
	}
	result := SetupResult{Root: report.Root, DryRun: dryRun}
	if _, err := os.Stat(config.Path(report.Root)); os.IsNotExist(err) {
		result.Created = append(result.Created, filepath.ToSlash(filepath.Join(config.DirName, config.ConfigFile)))
		if !dryRun {
			if err := config.Save(report.Root, config.Default(report.Commands)); err != nil {
				return result, err
			}
		}
	} else if err != nil {
		return result, err
	} else {
		result.Preserved = append(result.Preserved, filepath.ToSlash(filepath.Join(config.DirName, config.ConfigFile)))
	}

	err = fs.WalkDir(canonicalAgents, "agents", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() {
			return walkErr
		}
		rel := strings.TrimPrefix(filepath.ToSlash(path), "agents/")
		destinationRel := filepath.ToSlash(filepath.Join(".agents", rel))
		destination := filepath.Join(report.Root, filepath.FromSlash(destinationRel))
		if _, statErr := os.Stat(destination); statErr == nil && !forceAgents {
			result.Preserved = append(result.Preserved, destinationRel)
			return nil
		} else if statErr != nil && !os.IsNotExist(statErr) {
			return statErr
		}
		result.Created = append(result.Created, destinationRel)
		if dryRun {
			return nil
		}
		body, readErr := canonicalAgents.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
			return err
		}
		return os.WriteFile(destination, body, 0o644)
	})
	if err != nil {
		return result, fmt.Errorf("install agent definitions: %w", err)
	}
	sort.Strings(result.Created)
	sort.Strings(result.Preserved)
	return result, nil
}

func CanonicalAgent(name string) ([]byte, error) {
	if strings.Contains(name, "/") || strings.Contains(name, "\\") || name == "" {
		return nil, fmt.Errorf("invalid agent name %q", name)
	}
	return canonicalAgents.ReadFile("agents/" + name + ".md")
}
