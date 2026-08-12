package cli

import "testing"

func TestV2CommandSurfaceRemovesLegacyCommands(t *testing.T) {
	root := NewRootCommand()
	legacy := map[string]bool{"init": true, "upgrade": true, "inspect": true, "plugin": true}
	for _, command := range root.Commands() {
		if legacy[command.Name()] {
			t.Fatalf("legacy command %s is still public", command.Name())
		}
	}
	run, _, err := root.Find([]string{"run"})
	if err != nil {
		t.Fatal(err)
	}
	if run == root || run.Name() != "run" || run.RunE != nil {
		t.Fatal("run must be a typed command group, not a free-form goal command")
	}
}
