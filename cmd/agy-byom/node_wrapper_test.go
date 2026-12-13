package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestDoctorReportsNodeWrapper pins the doctor JSON contract for the sidecar
// node wrapper: the IDE wrapper decides whether the BYOM Studio sidecar can
// start at all, so doctor has to report on it.
func TestDoctorReportsNodeWrapper(t *testing.T) {
	home := cliEnv(t)
	srv := doctorGateway(t, `{"ok":true}`, 200)
	defer srv.Close()
	cfgPath := writeVault(t, home, portOf(t, srv.URL), nil)

	stdout, _, err := runCLI(t, func() error { return cmdDoctor([]string{"--config", cfgPath, "--json"}) })
	if err != nil {
		t.Fatalf("doctor: %v", err)
	}
	var out struct {
		NodeWrapper struct {
			Path      string `json:"path"`
			Supported bool   `json:"supported"`
			Exists    bool   `json:"exists"`
			Compliant bool   `json:"compliant"`
		} `json:"nodeWrapper"`
	}
	if jerr := json.Unmarshal([]byte(stdout), &out); jerr != nil {
		t.Fatalf("doctor --json: %v (%s)", jerr, stdout)
	}
	if out.NodeWrapper.Supported != (runtime.GOOS == "windows") {
		t.Fatalf("unexpected nodeWrapper support flag: %+v", out.NodeWrapper)
	}
	if runtime.GOOS == "windows" && !strings.Contains(out.NodeWrapper.Path, "agy-node.cmd") {
		t.Fatalf("unexpected nodeWrapper path: %+v", out.NodeWrapper)
	}
}

func TestRepairNodeWrapperCommandRepairsBrokenWrapper(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("node wrapper repair is Windows-only")
	}
	home := cliEnv(t)
	wrapper := filepath.Join(home, "AppData", "Roaming", "Antigravity", "bin", "agy-node.cmd")
	if err := os.MkdirAll(filepath.Dir(wrapper), 0o755); err != nil {
		t.Fatalf("create wrapper dir: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(wrapper, 0o644) })

	exeDir := filepath.Join(home, "AppData", "Local", "Programs", "Antigravity")
	if err := os.MkdirAll(exeDir, 0o755); err != nil {
		t.Fatalf("create exe dir: %v", err)
	}
	exePath := filepath.Join(exeDir, "Antigravity.exe")
	if err := os.WriteFile(exePath, []byte("stub"), 0o644); err != nil {
		t.Fatalf("write stub exe: %v", err)
	}

	// The IDE writes the wrapper with LF endings and the literal path.
	body := "@echo off\nset ELECTRON_RUN_AS_NODE=1\n\"" + exePath + "\" %*\n"
	if err := os.WriteFile(wrapper, []byte(body), 0o644); err != nil {
		t.Fatalf("write wrapper: %v", err)
	}

	stdout, stderr, err := runCLI(t, func() error { return cmdRepairNodeWrapper([]string{"--json"}) })
	if err != nil {
		t.Fatalf("repair-node-wrapper: %v (stderr=%s)", err, stderr)
	}
	var out struct {
		OK          bool `json:"ok"`
		NodeWrapper struct {
			Compliant bool `json:"compliant"`
			ReadOnly  bool `json:"readOnly"`
		} `json:"nodeWrapper"`
	}
	if jerr := json.Unmarshal([]byte(stdout), &out); jerr != nil {
		t.Fatalf("repair-node-wrapper --json: %v (%s)", jerr, stdout)
	}
	if !out.OK || !out.NodeWrapper.Compliant || !out.NodeWrapper.ReadOnly {
		t.Fatalf("unexpected repair result: %+v", out)
	}

	raw, err := os.ReadFile(wrapper)
	if err != nil {
		t.Fatalf("read repaired wrapper: %v", err)
	}
	if hasBareLF(raw) {
		t.Fatalf("repaired wrapper must use CRLF endings: %q", string(raw))
	}
	if !strings.Contains(string(raw), "%LOCALAPPDATA%") {
		t.Fatalf("repaired wrapper must reference %%LOCALAPPDATA%%: %q", string(raw))
	}
}

// hasBareLF reports whether raw contains a line feed that is not preceded by
// a carriage return.
func hasBareLF(raw []byte) bool {
	for i, b := range raw {
		if b == '\n' && (i == 0 || raw[i-1] != '\r') {
			return true
		}
	}
	return false
}

func TestRepairNodeWrapperCommandIsNoopOffWindows(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("covers the non-Windows branch")
	}
	cliEnv(t)
	stdout, _, err := runCLI(t, func() error { return cmdRepairNodeWrapper([]string{"--json"}) })
	if err != nil {
		t.Fatalf("repair-node-wrapper: %v", err)
	}
	var out struct {
		OK        bool `json:"ok"`
		Supported bool `json:"supported"`
	}
	if jerr := json.Unmarshal([]byte(stdout), &out); jerr != nil {
		t.Fatalf("repair-node-wrapper --json: %v (%s)", jerr, stdout)
	}
	if !out.OK || out.Supported {
		t.Fatalf("unexpected result off Windows: %+v", out)
	}
}
