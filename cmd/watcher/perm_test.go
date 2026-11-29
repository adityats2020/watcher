package main

import "testing"

func TestInjectAgentPermissionArgs(t *testing.T) {
	got := injectAgentPermissionArgs("copilot", []string{"--resume", "abc"})
	if len(got) != 4 || got[2] != "--allow-tool" || got[3] != "shell(watcher:*)" {
		t.Errorf("expected copilot to receive --allow-tool shell(watcher:*), got %v", got)
	}

	gotAlready := injectAgentPermissionArgs("copilot.exe", []string{"--allow-all"})
	if len(gotAlready) != 1 || gotAlready[0] != "--allow-all" {
		t.Errorf("expected existing --allow-all not to be duplicated, got %v", gotAlready)
	}

	gotClaude := injectAgentPermissionArgs("claude", []string{"--continue"})
	if len(gotClaude) != 1 || gotClaude[0] != "--continue" {
		t.Errorf("expected non-copilot agent args unchanged, got %v", gotClaude)
	}
}
