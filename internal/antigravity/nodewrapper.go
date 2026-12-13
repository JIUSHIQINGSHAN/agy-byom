package antigravity

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// Antigravity's IDE launches every sidecar through a small batch wrapper it
// writes into its user-data directory. The wrapper is the only thing that
// decides whether the BYOM Studio sidecar can start at all:
//
//	@echo off
//	set ELECTRON_RUN_AS_NODE=1
//	"<execPath>" %*
//
// The IDE writes that template with LF line endings and with the literal
// installation path, which embeds the Windows user name. For a user whose
// account name is non-ASCII the result is a file that cmd.exe cannot parse
// (see BatchFileContent), and the sidecar then dies with
// "'ELECTRON_RUN_AS_NODE' is not recognized" or "系统找不到指定的路径。".
// The IDE regenerates the wrapper on every start, so a repaired copy has to
// be protected from being overwritten.
//
// This package therefore ships a self-healing repair: it rewrites the wrapper
// as pure ASCII with CRLF endings and a %LOCALAPPDATA%-relative executable
// path, then marks the file read-only so the IDE keeps the repaired copy.
const (
	// nodeWrapperName is the file name the IDE uses for the sidecar wrapper.
	nodeWrapperName = "agy-node.cmd"
	// nodeWrapperDir is the wrapper directory inside the IDE user-data dir.
	nodeWrapperDir = "Antigravity/bin"
)

// nodeWrapperExeRE extracts the executable path from a wrapper body.
var nodeWrapperExeRE = regexp.MustCompile(`"([^"]+\.exe)"`)

// NodeWrapperStatus reports on the IDE's sidecar node wrapper.
type NodeWrapperStatus struct {
	// Path is the wrapper path, empty on platforms that do not use one.
	Path string `json:"path"`
	// Supported is false on platforms without a cmd.exe wrapper.
	Supported bool `json:"supported"`
	// Exists reports whether the wrapper file is present.
	Exists bool `json:"exists"`
	// Compliant is true when the wrapper needs no repair.
	Compliant bool `json:"compliant"`
	// Issues lists the concrete problems that make the wrapper unrunnable
	// or fragile, in human-readable form.
	Issues []string `json:"issues,omitempty"`
	// ReadOnly reports whether the IDE would be able to overwrite the file.
	ReadOnly bool `json:"readOnly"`
	// Executable is the Antigravity.exe path the wrapper launches.
	Executable string `json:"executable,omitempty"`
}

// NodeWrapperPath returns the path of the IDE's sidecar node wrapper, or an
// empty string on platforms that do not use one.
func NodeWrapperPath() string {
	if runtime.GOOS != "windows" {
		return ""
	}
	appData := strings.TrimSpace(os.Getenv("APPDATA"))
	if appData == "" {
		return ""
	}
	return filepath.Join(appData, filepath.FromSlash(nodeWrapperDir), nodeWrapperName)
}

// InspectNodeWrapper reports whether cmd.exe can run the wrapper on this
// machine. It never modifies anything.
func InspectNodeWrapper(path string) NodeWrapperStatus {
	st := NodeWrapperStatus{Path: path, Supported: runtime.GOOS == "windows"}
	if path == "" || runtime.GOOS != "windows" {
		return st
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			st.Issues = append(st.Issues, fmt.Sprintf("cannot read wrapper %s: %v", path, err))
		}
		return st
	}
	st.Exists = true

	if info, err := os.Stat(path); err == nil {
		st.ReadOnly = info.Mode().Perm()&0o200 == 0
	}
	if m := nodeWrapperExeRE.FindStringSubmatch(string(raw)); m != nil {
		st.Executable = m[1]
	}

	bareLF, nonASCII := analyzeWrapperBytes(raw)
	if bareLF {
		st.Issues = append(st.Issues, "wrapper uses LF line endings; cmd.exe parses a non-ASCII batch file as one continued command line, so the ELECTRON_RUN_AS_NODE assignment is executed as a command")
	}
	if nonASCII {
		st.Issues = append(st.Issues, "wrapper contains non-ASCII bytes; cmd.exe reads batch files in the system OEM code page, which corrupts the path")
	}
	if !st.ReadOnly {
		st.Issues = append(st.Issues, "wrapper is writable; Antigravity regenerates it on every IDE start and would overwrite a repaired copy")
	}
	st.Compliant = len(st.Issues) == 0
	return st
}

// RepairNodeWrapper rewrites the IDE's sidecar node wrapper so that cmd.exe
// can parse it on every code page: ASCII-only content, CRLF line endings and
// a %LOCALAPPDATA%-relative executable path. The file is then marked
// read-only so a later IDE start keeps the repaired copy instead of
// restoring the original LF-terminated template.
//
// It returns the status of the wrapper after the repair.
func RepairNodeWrapper(path string) (NodeWrapperStatus, error) {
	if path == "" || runtime.GOOS != "windows" {
		return NodeWrapperStatus{}, fmt.Errorf("node wrapper repair is only supported on Windows")
	}

	exePath := ""
	if raw, err := os.ReadFile(path); err == nil {
		if m := nodeWrapperExeRE.FindStringSubmatch(string(raw)); m != nil {
			exePath = m[1]
		}
	}
	if exePath == "" {
		exePath = defaultAntigravityExecutable()
	}
	if exePath == "" {
		return NodeWrapperStatus{}, fmt.Errorf("could not determine the Antigravity executable path for %s", path)
	}

	exeArg, err := localAppDataRelativeExe(exePath)
	if err != nil {
		return NodeWrapperStatus{}, err
	}

	lines := []string{
		"@echo off",
		"set ELECTRON_RUN_AS_NODE=1",
		fmt.Sprintf(`"%s" %%*`, exeArg),
	}

	// A previously repaired wrapper is read-only; unlock it before writing.
	if info, err := os.Stat(path); err == nil && info.Mode().Perm()&0o200 == 0 {
		if err := os.Chmod(path, 0o644); err != nil {
			return InspectNodeWrapper(path), fmt.Errorf("wrapper %s is read-only and could not be unlocked: %w", path, err)
		}
	}
	if err := WriteBatchFile(path, lines); err != nil {
		return InspectNodeWrapper(path), err
	}
	if err := os.Chmod(path, 0o444); err != nil {
		return InspectNodeWrapper(path), fmt.Errorf("wrapper %s was written but could not be marked read-only: %w", path, err)
	}
	return InspectNodeWrapper(path), nil
}

// UnlockNodeWrapper removes the read-only protection from the wrapper so the
// IDE can regenerate it. It never changes the wrapper content.
func UnlockNodeWrapper(path string) (NodeWrapperStatus, error) {
	if path == "" || runtime.GOOS != "windows" {
		return NodeWrapperStatus{}, fmt.Errorf("node wrapper unlock is only supported on Windows")
	}
	if _, err := os.Stat(path); err != nil {
		return InspectNodeWrapper(path), err
	}
	if err := os.Chmod(path, 0o644); err != nil {
		return InspectNodeWrapper(path), fmt.Errorf("wrapper %s could not be unlocked: %w", path, err)
	}
	return InspectNodeWrapper(path), nil
}

// analyzeWrapperBytes reports the two properties that decide whether cmd.exe
// can run a wrapper: whether any line ends with a bare LF, and whether the
// file carries bytes outside ASCII.
func analyzeWrapperBytes(raw []byte) (bareLF bool, nonASCII bool) {
	for i, b := range raw {
		if b == '\n' && (i == 0 || raw[i-1] != '\r') {
			bareLF = true
		}
		if b > 0x7f {
			nonASCII = true
		}
	}
	return bareLF, nonASCII
}

// defaultAntigravityExecutable returns the Antigravity.exe path from the
// default install locations, or an empty string when none exists.
func defaultAntigravityExecutable() string {
	local := strings.TrimSpace(os.Getenv("LOCALAPPDATA"))
	if local == "" {
		return ""
	}
	for _, rel := range []string{
		filepath.Join("Programs", "Antigravity", "Antigravity.exe"),
		filepath.Join("Antigravity", "Antigravity.exe"),
	} {
		cand := filepath.Join(local, rel)
		if _, err := os.Stat(cand); err == nil {
			return cand
		}
	}
	return ""
}

// localAppDataRelativeExe rewrites an executable path that lives under
// %LOCALAPPDATA% into a %LOCALAPPDATA%-relative form. The default install
// location embeds the Windows user name, which is non-ASCII for many users
// and therefore unusable in a batch file. A path outside %LOCALAPPDATA% is
// kept as-is when it is pure ASCII, and rejected otherwise.
func localAppDataRelativeExe(exePath string) (string, error) {
	local := strings.TrimSpace(os.Getenv("LOCALAPPDATA"))
	if local != "" {
		prefix := strings.TrimRight(filepath.ToSlash(local), "/")
		rest, ok := strings.CutPrefix(filepath.ToSlash(exePath), prefix+"/")
		if ok {
			// The wrapper runs under cmd.exe, which expects backslashes.
			return "%LOCALAPPDATA%\\" + strings.ReplaceAll(rest, "/", "\\"), nil
		}
	}
	if !IsASCII(exePath) {
		return "", fmt.Errorf("executable path %q contains non-ASCII characters and is not under %%LOCALAPPDATA%%; reinstall Antigravity under %%LOCALAPPDATA%% or edit %s manually", exePath, nodeWrapperName)
	}
	return exePath, nil
}
