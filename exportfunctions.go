package ejson2env

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"unicode"

	"al.essio.dev/pkg/shellescape"
)

// ExportEnv writes the passed environment values to the passed
// io.Writer as POSIX shell code. When using eval, pass the output as a single,
// double-quoted argument to prevent word splitting and filename expansion.
func ExportEnv(w io.Writer, values map[string]string) {
	if err := (ExportOptions{}).Write(w, values); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
}

// ExportQuiet writes the passed environment values to the passed
// io.Writer in %s=%s format, with the same shell quoting requirements as ExportEnv.
func ExportQuiet(w io.Writer, values map[string]string) {
	if err := (ExportOptions{Quiet: true}).Write(w, values); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
}

type exportVariable struct {
	name   string
	value  string
	secret bool
}

func sortedVariables(values map[string]string, trim bool) ([]exportVariable, error) {
	vars := make([]exportVariable, 0, len(values))
	for key, value := range values {
		name := key
		if trim {
			name = strings.TrimLeft(key, "_")
		}
		vars = append(vars, exportVariable{name: name, value: value, secret: !strings.HasPrefix(key, "_")})
	}
	slices.SortFunc(vars, func(a, b exportVariable) int { return strings.Compare(a.name, b.name) })
	for i := 1; i < len(vars); i++ {
		if vars[i-1].name == vars[i].name {
			return nil, fmt.Errorf("duplicate environment name %q after trimming underscores", vars[i].name)
		}
	}
	return vars, nil
}

func TrimLeadingUnderscoreExportWrapper(exportfunc ExportFunction) ExportFunction {
	return func(w io.Writer, values map[string]string) {
		vars, err := sortedVariables(values, true)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return
		}
		trimmed := make(map[string]string, len(vars))
		for _, v := range vars {
			trimmed[v.name] = v.value
		}
		exportfunc(w, trimmed)
	}
}

// ExportOptions controls the POSIX shell code emitted by Write.
type ExportOptions struct {
	Quiet               bool
	TrimUnderscore      bool
	GitHubMaskSensitive bool
	GitHubExportToEnv   bool
}

// Write emits mask commands, environment-file writes, and shell assignments
// in that order. It checks for conflicting names before writing any output.
func (opts ExportOptions) Write(w io.Writer, values map[string]string) error {
	vars, err := sortedVariables(values, opts.TrimUnderscore)
	if err != nil {
		return err
	}
	exported := vars[:0]
	for _, v := range vars {
		if !validKey(v.name) {
			fmt.Fprintln(os.Stderr, "ejson2env blocked invalid key")
			continue
		}
		v.value = printableValue(v.value)
		exported = append(exported, v)
	}

	if opts.GitHubMaskSensitive {
		for _, v := range exported {
			if !v.secret || v.value == "" {
				continue
			}
			data := maskEscapes.Replace(v.value)
			if _, err := fmt.Fprintf(w, "printf '%%s\\n' %s\n", shellescape.Quote("::add-mask::"+data)); err != nil {
				return err
			}
		}
	}

	if opts.GitHubExportToEnv {
		for _, v := range exported {
			record := githubEnvRecord(v.name, v.value)
			if _, err := fmt.Fprintf(w, "printf '%%s\\n' %s >> \"$GITHUB_ENV\"\n", shellescape.Quote(record)); err != nil {
				return err
			}
		}
	}

	prefix := "export "
	if opts.Quiet {
		prefix = ""
	}
	for _, v := range exported {
		if _, err := fmt.Fprintf(w, "%s%s=%s\n", prefix, v.name, quoteValue(v.value)); err != nil {
			return err
		}
	}
	return nil
}

var maskEscapes = strings.NewReplacer("%", "%25", "\n", "%0A")

func githubEnvRecord(name, value string) string {
	if !strings.Contains(value, "\n") {
		return name + "=" + value
	}
	// The runner ends the value at a line equal to the delimiter.
	delimiter := "EJSON_EOF"
	lines := "\n" + value + "\n"
	for strings.Contains(lines, "\n"+delimiter+"\n") {
		delimiter += "_"
	}
	return name + "<<" + delimiter + "\n" + value + "\n" + delimiter
}

// validKey accepts only POSIX shell names. Keys are validated when the file is
// read, but options such as --trim-underscore rewrite them afterwards, and an
// empty or otherwise invalid name here would change what the shell executes.
func validKey(k string) bool {
	return validIdentifierPattern.MatchString(k)
}

func printableValue(v string) string {
	printable := strings.Map(func(r rune) rune {
		// Tabs and newlines are safe inside the single quotes the exporter emits.
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, v)

	if printable != v {
		fmt.Fprintln(os.Stderr, "ejson2env trimmed control characters from value")
	}

	return printable
}

func quoteValue(value string) string {
	quoted := shellescape.Quote(value)
	// shellescape leaves '=' unquoted, but zsh expands a leading '=' in an
	// assignment value to the corresponding command path.
	if strings.HasPrefix(quoted, "=") {
		return "'" + quoted + "'"
	}
	return quoted
}
