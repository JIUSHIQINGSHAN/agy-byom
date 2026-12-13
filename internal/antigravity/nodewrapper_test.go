package antigravity

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestAnalyzeWrapperBytesDetectsBareLF(t *testing.T) {
	bareLF, nonASCII := analyzeWrapperBytes([]byte("@echo off\nset A=1\n"))
	if !bareLF {
		t.Fatal("bare LF endings must be detected")
	}
	if nonASCII {
		t.Fatal("pure ASCII wrapper must not be reported as non-ASCII")
	}
}

func TestAnalyzeWrapperBytesAcceptsCRLF(t *testing.T) {
	bareLF, nonASCII := analyzeWrapperBytes([]byte("@echo off\r\nset A=1\r\n"))
	if bareLF {
		t.Fatal("CRLF endings must not be reported as bare LF")
	}
	if nonASCII {
		t.Fatal("pure ASCII wrapper must not be reported as non-ASCII")
	}
}

func TestAnalyzeWrapperBytesDetectsNonASCII(t *testing.T) {
	bareLF, nonASCII := analyzeWrapperBytes([]byte("@echo off\r\n\"C:\\Users\\\xe8\x91\xa3\xe7\xba\xa2\xe9\x98\xb3\\A.exe\"\r\n"))
	if !nonASCII {
		t.Fatal("non-ASCII wrapper must be detected")
	}
	if bareLF {
		t.Fatal("CRLF wrapper must not be reported as bare LF")
	}
}

func TestLocalAppDataRelativeExeRewritesPrefix(t *testing.T) {
	t.Setenv("LOCALAPPDATA", "/home/user/AppData/Local")
	got, err := localAppDataRelativeExe("/home/user/AppData/Local/Programs/Antigravity/Antigravity.exe")
	if err != nil {
		t.Fatalf("localAppDataRelativeExe: %v", err)
	}
	want := `%LOCALAPPDATA%\Programs\Antigravity\Antigravity.exe`
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestLocalAppDataRelativeExeKeepsASCIIPathOutsideLocalAppData(t *testing.T) {
	t.Setenv("LOCALAPPDATA", "/home/user/AppData/Local")
	got, err := localAppDataRelativeExe(`C:\Program Files\Antigravity\Antigravity.exe`)
	if err != nil {
		t.Fatalf("localAppDataRelativeExe: %v", err)
	}
	if got != `C:\Program Files\Antigravity\Antigravity.exe` {
		t.Fatalf("unexpected path %q", got)
	}
}

func TestLocalAppDataRelativeExeRejectsNonASCIIPathOutsideLocalAppData(t *testing.T) {
	t.Setenv("LOCALAPPDATA", "/home/user/AppData/Local")
	if _, err := localAppDataRelativeExe(`C:\Users\董红阳\Antigravity.exe`); err == nil {
		t.Fatal("expected an error for a non-ASCII path outside %LOCALAPPDATA%")
	}
}

func TestNodeWrapperPathIsWindowsOnly(t *testing.T) {
	t.Setenv("APPDATA", "/home/user/AppData/Roaming")
	got := NodeWrapperPath()
	if runtime.GOOS != "windows" {
		if got != "" {
			t.Fatalf("node wrapper path must be empty off Windows, got %q", got)
		}
		return
	}
	want := filepath.Join("/home/user/AppData/Roaming", "Antigravity", "bin", "agy-node.cmd")
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// TestInspectNodeWrapperReportsBrokenWrapper covers the exact failure that
// kept the BYOM Studio sidecar from starting: an IDE-written wrapper that
// combines LF line endings with a non-ASCII installation path.
func TestInspectNodeWrapperReportsBrokenWrapper(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("node wrapper inspection is Windows-only")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "agy-node.cmd")
	body := "@echo off\nset ELECTRON_RUN_AS_NODE=1\n\"C:\\Users\\董红阳\\Antigravity.exe\" %*\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write wrapper: %v", err)
	}

	st := InspectNodeWrapper(path)
	if !st.Exists {
		t.Fatal("wrapper must be reported as existing")
	}
	if st.Compliant {
		t.Fatal("a broken wrapper must not be reported as compliant")
	}
	joined := strings.Join(st.Issues, " | ")
	if !strings.Contains(joined, "LF line endings") {
		t.Fatalf("bare LF must be reported: %s", joined)
	}
	if !strings.Contains(joined, "non-ASCII") {
		t.Fatalf("non-ASCII content must be reported: %s", joined)
	}
	if st.Executable != `C:\Users\董红阳\Antigravity.exe` {
		t.Fatalf("unexpected executable %q", st.Executable)
	}
}

func TestRepairNodeWrapperProducesCompliantWrapper(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("node wrapper repair is Windows-only")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "agy-node.cmd")
	t.Cleanup(func() { _ = os.Chmod(path, 0o644) })

	local := filepath.Join(dir, "Local")
	exeDir := filepath.Join(local, "Programs", "Antigravity")
	if err := os.MkdirAll(exeDir, 0o755); err != nil {
		t.Fatalf("create exe dir: %v", err)
	}
	exePath := filepath.Join(exeDir, "Antigravity.exe")
	if err := os.WriteFile(exePath, []byte("stub"), 0o644); err != nil {
		t.Fatalf("write stub exe: %v", err)
	}
	t.Setenv("LOCALAPPDATA", local)

	// The IDE writes the wrapper with LF endings and the literal path.
	body := "@echo off\nset ELECTRON_RUN_AS_NODE=1\n\"" + exePath + "\" %*\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write wrapper: %v", err)
	}

	st, err := RepairNodeWrapper(path)
	if err != nil {
		t.Fatalf("RepairNodeWrapper: %v", err)
	}
	if !st.Compliant {
		t.Fatalf("repaired wrapper must be compliant: %+v", st)
	}
	if !st.ReadOnly {
		t.Fatal("repaired wrapper must be marked read-only")
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read repaired wrapper: %v", err)
	}
	bareLF, nonASCII := analyzeWrapperBytes(raw)
	if bareLF || nonASCII {
		t.Fatalf("repaired wrapper must be ASCII with CRLF endings (bareLF=%v nonASCII=%v)", bareLF, nonASCII)
	}
	if !strings.Contains(string(raw), "%LOCALAPPDATA%") {
		t.Fatalf("repaired wrapper must reference %%LOCALAPPDATA%%: %q", string(raw))
	}
	if !strings.Contains(string(raw), "set ELECTRON_RUN_AS_NODE=1") {
		t.Fatalf("repaired wrapper must keep the ELECTRON_RUN_AS_NODE assignment: %q", string(raw))
	}
}

func TestUnlockNodeWrapperRestoresWriteAccess(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("node wrapper unlock is Windows-only")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "agy-node.cmd")
	t.Cleanup(func() { _ = os.Chmod(path, 0o644) })
	if err := os.WriteFile(path, []byte("@echo off\r\n"), 0o444); err != nil {
		t.Fatalf("write wrapper: %v", err)
	}

	st, err := UnlockNodeWrapper(path)
	if err != nil {
		t.Fatalf("UnlockNodeWrapper: %v", err)
	}
	if st.ReadOnly {
		t.Fatal("unlocked wrapper must be writable")
	}
}
