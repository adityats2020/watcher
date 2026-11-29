package session

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// EncodeProjectPath converts a local filesystem path into Claude Code's project directory slug.
// E.g. "C:\Projects\watcher" -> "-c-Projects-watcher"
func EncodeProjectPath(projectDir string) string {
	abs, err := filepath.Abs(projectDir)
	if err != nil {
		abs = projectDir
	}

	reg := regexp.MustCompile(`[^a-zA-Z0-9]+`)
	encoded := reg.ReplaceAllString(abs, "-")
	if !strings.HasPrefix(encoded, "-") {
		encoded = "-" + encoded
	}
	return encoded
}

// GetClaudeProjectTranscriptsDir returns the directory where Claude logs this project's transcripts.
func GetClaudeProjectTranscriptsDir(projectDir string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}

	encoded := EncodeProjectPath(projectDir)
	return filepath.Join(home, ".claude", "projects", encoded), nil
}

// FindRecentTranscripts lists .jsonl transcript files in the Claude project directory.
func FindRecentTranscripts(projectDir string) ([]string, error) {
	dir, err := GetClaudeProjectTranscriptsDir(projectDir)
	if err != nil {
		return nil, err
	}

	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var transcripts []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".jsonl") {
			transcripts = append(transcripts, filepath.Join(dir, e.Name()))
		}
	}
	return transcripts, nil
}

// DetectStraySessions identifies transcripts that are not logged in any topic's or subtopic's sessions.jsonl.
func DetectStraySessions(rootDir string) ([]string, error) {
	allTranscripts, err := FindRecentTranscripts(rootDir)
	if err != nil || len(allTranscripts) == 0 {
		return nil, nil
	}

	// Read registered session IDs, native conversation IDs, and transcript paths across all topics & subtopics
	registered := make(map[string]bool)
	for _, ref := range allTopicSessionRefs(rootDir) {
		records, err := readSessionsFromFile(ref.FilePath)
		if err != nil {
			continue
		}
		for _, r := range records {
			if r.SessionID != "" {
				registered[r.SessionID] = true
			}
			if nativeID := r.NativeConversationID(); nativeID != "" {
				registered[nativeID] = true
			}
			if normPath := normalizeTranscriptPath(r.TranscriptPath); normPath != "" {
				registered[normPath] = true
			}
		}
	}

	var strays []string
	for _, tPath := range allTranscripts {
		base := filepath.Base(tPath)
		sessID := strings.TrimSuffix(base, ".jsonl")
		normPath := normalizeTranscriptPath(tPath)
		if !registered[sessID] && !registered[normPath] {
			strays = append(strays, tPath)
		}
	}

	if len(strays) == 0 {
		return nil, nil
	}
	return strays, fmt.Errorf("found %d stray session(s)", len(strays))
}
