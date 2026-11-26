package session_test

import (
	"strings"
	"testing"

	"github.com/adityats2020/watcher/internal/session"
)

func TestEncodeProjectPath(t *testing.T) {
	testCases := []struct {
		input    string
		expected string
	}{
		{
			input:    "C:\\Projects\\watcher",
			expected: "-C-Projects-watcher",
		},
		{
			input:    "/home/user/code/my-project",
			expected: "-home-user-code-my-project",
		},
		{
			input:    "simple_project",
			expected: "-simple-project",
		},
	}

	for _, tc := range testCases {
		res := session.EncodeProjectPath(tc.input)
		// Claude path encoding replaces non-alphanumeric with hyphens and starts with hyphen
		if !strings.HasPrefix(res, "-") {
			t.Errorf("expected leading hyphen for '%s', got '%s'", tc.input, res)
		}
		if strings.Contains(res, "/") || strings.Contains(res, "\\") {
			t.Errorf("expected all slashes to be converted to hyphens in '%s', got '%s'", tc.input, res)
		}
	}
}
