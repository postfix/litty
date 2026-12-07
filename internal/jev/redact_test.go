package jev

import (
	"strings"
	"testing"
)

// Each case is one secret shape that must not leave the machine. piece is a
// distinctive part that must be gone from the redacted text.
func TestRedactionClosesTheReportedGaps(t *testing.T) {
	rep := strings.Repeat
	cases := []struct{ name, text, piece string }{
		{"quoted json password", `{"password": "hunter2xyz"}`, "hunter2xyz"},
		{"quoted access_token", `{"access_token": "abcDEF123tok"}`, "abcDEF123tok"},
		{"single-quoted secret", `secret_key: 'sq-secret-value'`, "sq-secret-value"},
		{"aws secret access key", `aws_secret_access_key = wJalrXUtnFEMIK7MDENGbPxRfiCYEXAMPLEKEY`, "wJalrXUtnFEMIK7"},
		{"hyphenated api key header", `X-Api-Key: 9f8e7d6c5b4a`, "9f8e7d6c5b4a"},
		{"authorization basic", `Authorization: Basic dXNlcjpwYXNzd29yZA==`, "dXNlcjpw"},
		{"stripe live", `sk_live_` + rep("A1", 12), "sk_live_A1"},
		{"stripe test", `sk_test_` + rep("b2", 12), "sk_test_b2"},
		{"split across rows", "ghp_" + rep("a1", 9) + "\n" + rep("Z9", 9), "Z9Z9"},
		{"split across bordered rows", "│ ghp_" + rep("a1", 9) + "  │\n│ " + rep("Z9", 9) + "  │", "Z9Z9"},
		{"bordered sk key", "┃ sk-" + rep("q7", 8) + " ┃\n┃ " + rep("w3", 8) + " ┃", "w3w3"},
		{"high entropy token", "export FOO=" + "t7Qz9LmX2vKp4RwB8nYc1HdJ6sGfA3eU5o", "t7Qz9LmX2v"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := redact("before\n" + tc.text + "\n\nafter")
			if strings.Contains(out, tc.piece) || !strings.Contains(out, "[REDACTED]") || !strings.HasPrefix(out, "before\n") || !strings.HasSuffix(out, "\nafter") {
				t.Errorf("redact = %q", out)
			}
		})
	}
}

// Ordinary prompt text, diffs, paths and identifiers are left alone.
func TestRedactionLeavesOrdinaryTextAlone(t *testing.T) {
	texts := map[string]string{
		"approval prompt": "╭──────────────────────────────────────────╮\n│ Bash command                             │\n│   go test ./internal/jev/                │\n│ Do you want to proceed?                  │\n│ ❯ 1. Yes                                 │\n│   2. Yes, and don't ask again            │\n│   3. No, and tell Claude what to do      │\n╰──────────────────────────────────────────╯",
		"git diff":        "diff --git a/internal/jev/jev.go b/internal/jev/jev.go\nindex 3f2a9c1..9b1c7e4 100644\n@@ -12,7 +12,7 @@ func (c *Client) call(\n-\tif len(options) > 0 {\n+\tif len(options) != 0 {",
		"file path":       "Edit file /home/john/WorkSpace/litty/internal/daemon/daemon_integration_helper_test.go ?",
		"commit hash":     "commit 3f2a9c1e5b7d8a0c4e6f1b2d3a4c5e6f7a8b9c0d",
		"sha256":          "sha256: 9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08",
		"uuid":            "id 123e4567-e89b-12d3-a456-426614174000",
		"long identifier": "TestRuleEngineAsksOnlyAfterTheDeterministicPartHolds_with_a_long_name",
		"wrapped path":    "see /home/john/WorkSpace/litty/internal/jev\n/jev_test.go for the case",
		"prose wrap":      "The build failed while compiling the package named\nlitty and exited",
	}
	for name, text := range texts {
		t.Run(name, func(t *testing.T) {
			if out := redact(text); out != text {
				t.Errorf("redact changed ordinary text:\n%q\n->\n%q", text, out)
			}
		})
	}
}
