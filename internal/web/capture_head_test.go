package web

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestCaptureHead runs the shipped header function against capture states.
// The rows handed to the panel stop at capture.recentKept; the count must not.
func TestCaptureHead(t *testing.T) {
	deno := findDeno()
	if deno == "" {
		t.Skip("deno not installed; this test runs the shipped JavaScript")
	}
	src, err := os.ReadFile("assets/app.js")
	if err != nil {
		t.Fatal(err)
	}
	logic, err := regionBetween(string(src), "capture-head: begin", "capture-head: end")
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct{ name, state, want string }{
		{"running past the rows kept", `{available: true, active: true, session_id: 51, statements: 1480}`, "1480 statements"},
		{"ended past the rows kept", `{available: true, stopped: "stopped", statements: 1480}`, "1480 statements"},
		{"one statement", `{available: true, stopped: "stopped", statements: 1}`, "1 statement"},
		{"idle", `{available: true, active: true, session_id: 51, statements: 0}`, "the session is idle"},
		{"file cut short while running", `{available: true, active: true, statements: 3, write_error: "disk full"}`, "the file is incomplete: disk full"},
		{"file cut short, ended", `{available: true, stopped: "stopped", statements: 3, write_error: "disk full"}`, "the file is incomplete: disk full"},
		{"last read failed", `{available: true, stopped: "stopped", statements: 3, unknown: true}`, "an uncounted gap"},
	}
	var b strings.Builder
	b.WriteString("const fDur = () => \"1s\";\n" + logic + "\nlet bad = 0;\n")
	for _, c := range cases {
		b.WriteString("{ const got = captureHead(" + c.state + ", 500); if (!got.includes(" + jsString(c.want) + ")) { bad++; console.log(" + jsString("FAIL "+c.name+": ") + " + got); } }\n")
	}
	b.WriteString("console.log(bad === 0 ? \"OK\" : \"FAILURES \" + bad);\n")

	script := filepath.Join(t.TempDir(), "capturehead.js")
	if err := os.WriteFile(script, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(deno, "run", "--quiet", script).CombinedOutput()
	if err != nil {
		t.Fatalf("running the lifted function failed: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "OK") {
		t.Errorf("the capture header is wrong:\n%s", out)
	}
}
