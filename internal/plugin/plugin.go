package plugin

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const pluginName = "vessica-harness"

//go:embed all:assets/vessica-harness
var bundle embed.FS

type Result struct {
	Client      string `json:"client"`
	Path        string `json:"path"`
	Marketplace string `json:"marketplace"`
	Prepared    bool   `json:"prepared"`
	Command     string `json:"activation_command,omitempty"`
}

func Install(_ context.Context, client string) (Result, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Result{}, err
	}
	switch client {
	case "codex":
		return installCodex(home)
	case "claude":
		return installClaude(home)
	default:
		return Result{}, fmt.Errorf("unsupported plugin client %q", client)
	}
}

func installCodex(home string) (Result, error) {
	destination := filepath.Join(home, "plugins", pluginName)
	if err := copyBundle(destination, "codex"); err != nil {
		return Result{}, err
	}
	if err := stampManifest(filepath.Join(destination, ".codex-plugin", "plugin.json"), "codex"); err != nil {
		return Result{}, err
	}
	marketplace := filepath.Join(home, ".agents", "plugins", "marketplace.json")
	if err := updateCodexMarketplace(marketplace); err != nil {
		return Result{}, err
	}
	return Result{Client: "codex", Path: destination, Marketplace: marketplace, Prepared: true, Command: "codex plugin add vessica-harness@personal"}, nil
}

func installClaude(home string) (Result, error) {
	root := filepath.Join(home, ".vessica-harness", "claude-marketplace")
	destination := filepath.Join(root, "plugins", pluginName)
	if err := copyBundle(destination, "claude"); err != nil {
		return Result{}, err
	}
	if err := stampManifest(filepath.Join(destination, ".claude-plugin", "plugin.json"), "claude"); err != nil {
		return Result{}, err
	}
	marketplace := map[string]any{
		"name":  pluginName,
		"owner": map[string]string{"name": "Vessica Labs"},
		"plugins": []any{map[string]any{
			"name": pluginName, "source": "./plugins/" + pluginName,
			"description": "Operate the Vessica Harness Go CLI from Claude Code.",
			"version":     "0.1.0",
		}},
	}
	marketplacePath := filepath.Join(root, ".claude-plugin", "marketplace.json")
	if err := writeJSON(marketplacePath, marketplace); err != nil {
		return Result{}, err
	}
	command := fmt.Sprintf("claude plugin marketplace add %q --scope user && claude plugin install %s@%s --scope user", root, pluginName, pluginName)
	return Result{Client: "claude", Path: destination, Marketplace: marketplacePath, Prepared: true, Command: command}, nil
}

func copyBundle(destination, client string) error {
	if err := os.RemoveAll(destination); err != nil {
		return err
	}
	return fs.WalkDir(bundle, "assets/vessica-harness", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel("assets/vessica-harness", path)
		if err != nil || rel == "." {
			return err
		}
		excluded := ".claude-plugin"
		if client == "claude" {
			excluded = ".codex-plugin"
		}
		if rel == excluded || strings.HasPrefix(rel, excluded+string(filepath.Separator)) {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		destinationPath := filepath.Join(destination, rel)
		if entry.IsDir() {
			return os.MkdirAll(destinationPath, 0o755)
		}
		body, err := bundle.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(destinationPath, body, 0o644)
	})
}

func stampManifest(path, client string) error {
	body, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var manifest map[string]any
	if err := json.Unmarshal(body, &manifest); err != nil {
		return err
	}
	manifest["version"] = versionStamp(client)
	return writeJSON(path, manifest)
}

func versionStamp(client string) string {
	return "0.1.0+" + client + "." + time.Now().UTC().Format("20060102150405")
}

func updateCodexMarketplace(path string) error {
	root := map[string]any{"name": "personal", "interface": map[string]any{"displayName": "Personal"}, "plugins": []any{}}
	if body, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(body, &root); err != nil {
			return fmt.Errorf("parse Codex marketplace: %w", err)
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	plugins, _ := root["plugins"].([]any)
	entry := map[string]any{
		"name":     pluginName,
		"source":   map[string]string{"source": "local", "path": "./plugins/" + pluginName},
		"policy":   map[string]string{"installation": "AVAILABLE", "authentication": "ON_INSTALL"},
		"category": "Developer Tools",
	}
	replaced := false
	for index, raw := range plugins {
		if item, ok := raw.(map[string]any); ok && item["name"] == pluginName {
			plugins[index] = entry
			replaced = true
		}
	}
	if !replaced {
		plugins = append(plugins, entry)
	}
	root["plugins"] = plugins
	if _, ok := root["interface"]; !ok {
		root["interface"] = map[string]any{"displayName": "Personal"}
	}
	return writeJSON(path, root)
}

func writeJSON(path string, value any) error {
	body, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, append(body, '\n'), 0o644)
}
