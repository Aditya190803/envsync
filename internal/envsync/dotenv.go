package envsync

import (
	"regexp"
	"strconv"
	"strings"
)

// maxValueBytes caps a single stored value. strconv.Quote, the widest
// encoding dotenvValue uses, writes at most 4 bytes per input byte (\xNN), so
// maxImportLineBytes leaves room for any stored value's exported line, plus
// its key, to be read back by ImportEnv.
const (
	maxValueBytes      = 4 << 20
	maxImportLineBytes = 4*maxValueBytes + 1<<20
)

// envKeyPattern matches names that are valid POSIX shell variable names.
// Anything else cannot be exported safely and would be interpreted as shell
// syntax by `eval "$(envsync load)"`.
var envKeyPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func isValidEnvKey(name string) bool {
	return envKeyPattern.MatchString(name)
}

// shellQuote returns s as a single-quoted POSIX shell word. Inside single
// quotes the shell expands nothing ($, `, \ and newlines are literal); the
// only character that needs handling is the single quote itself.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// dotenvValue formats a value for a .env file so that parseDotenvValue reads
// it back unchanged.
func dotenvValue(v string) string {
	if v == "" {
		return ""
	}
	if !strings.ContainsAny(v, " \t\r\n\"'`$#\\=") {
		return v
	}
	if !strings.ContainsAny(v, "'\r\n") {
		return "'" + v + "'"
	}
	return strconv.Quote(v)
}

// parseDotenvValue undoes the quoting written by dotenvValue and the common
// quoting styles of hand-written .env files.
func parseDotenvValue(v string) string {
	if len(v) < 2 {
		return v
	}
	switch {
	case v[0] == '\'' && v[len(v)-1] == '\'':
		return v[1 : len(v)-1]
	case v[0] == '"' && v[len(v)-1] == '"':
		if unq, err := strconv.Unquote(v); err == nil {
			return unq
		}
		return v[1 : len(v)-1]
	}
	return v
}
