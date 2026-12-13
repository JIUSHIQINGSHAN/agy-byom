package antigravity

import (
	"fmt"
	"strings"
	"unicode"
)

// cmd.exe reads a batch file as raw bytes in the console's active code page
// and terminates commands on CRLF. Two properties therefore decide whether
// the file runs at all:
//
//   - Line endings must be CRLF. A file whose lines end with a bare LF is
//     parsed as one continued command line, so "set FOO=1" is executed as a
//     command instead of assigning FOO.
//   - The bytes must be ASCII. cmd.exe decodes them with the system OEM code
//     page (936 on zh-CN Windows, 65001 on a UTF-8 console), so a path that
//     carries a non-ASCII user name is corrupted unless the file happens to be
//     encoded in exactly that code page.
//
// Measured on Windows 11 with a Simplified Chinese user name (system OEM code
// page 936), running the same three-line wrapper against a real executable:
//
//	ASCII + CRLF -> runs
//	ASCII + LF   -> runs
//	UTF-8 + CRLF -> runs (console code page was 65001)
//	UTF-8 + LF   -> fails: 'ELECTRON_RUN_AS_NODE' is not recognized
//	GBK  + CRLF -> runs under cp936, fails under cp65001
//
// ASCII content with CRLF endings is the only combination that is correct on
// every code page, so every .cmd file written by this package goes through
// BatchFileContent.
const (
	batchLineEnding = "\r\n"
)

// batchFolds maps the typographic characters that commonly slip into
// generated batch files onto their ASCII equivalents.
var batchFolds = strings.NewReplacer(
	"—", "-", // em dash
	"–", "-", // en dash
	"…", "...", // horizontal ellipsis
	"‘", "'", // left single quotation mark
	"’", "'", // right single quotation mark
	"“", "\"", // left double quotation mark
	"”", "\"", // right double quotation mark
	"·", "-", // middle dot
)

// BatchFileContent renders lines as an ASCII-only, CRLF-terminated batch
// file. Non-ASCII runes that have no ASCII equivalent are reported instead
// of being silently mangled, so a caller can react instead of shipping a
// wrapper that cmd.exe mis-parses.
func BatchFileContent(lines []string) ([]byte, error) {
	var b strings.Builder
	for _, line := range lines {
		folded := batchFolds.Replace(line)
		for _, r := range folded {
			if r > unicode.MaxASCII {
				return nil, fmt.Errorf("batch file line contains non-ASCII rune %q: %q", r, line)
			}
		}
		b.WriteString(folded)
		b.WriteString(batchLineEnding)
	}
	return []byte(b.String()), nil
}

// WriteBatchFile writes lines to path as an ASCII-only, CRLF-terminated
// batch file. The write is atomic and keeps the permissions of an existing
// file.
func WriteBatchFile(path string, lines []string) error {
	data, err := BatchFileContent(lines)
	if err != nil {
		return err
	}
	return writeFileAtomicPreserveMode(path, data, 0o644)
}

// IsASCII reports whether s contains only ASCII bytes.
func IsASCII(s string) bool {
	for _, r := range s {
		if r > unicode.MaxASCII {
			return false
		}
	}
	return true
}
