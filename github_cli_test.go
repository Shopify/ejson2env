package ejson2env_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Shopify/ejson"
	"github.com/Shopify/ejson2env/v2"
)

func writeV2Environment(t *testing.T, env map[string]string) (path, privateKey string) {
	t.Helper()
	dir := t.TempDir()
	pub, priv, _, err := ejson.GenerateKeypairForScheme("v2")
	if err != nil {
		t.Fatal(err)
	}

	doc, err := json.Marshal(map[string]any{
		"_public_key": pub,
		"environment": env,
	})
	if err != nil {
		t.Fatal(err)
	}
	path = filepath.Join(dir, "secrets.ejson")
	if err := os.WriteFile(path, doc, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ejson.EncryptFileInPlace(path); err != nil {
		t.Fatal(err)
	}
	return path, priv
}

func TestV2GitHubActionsCLI(t *testing.T) {
	shell := testShell(t)
	value := "test 'value' with $HOME, 25%\t\nEJSON_EOF\n"
	path, priv := writeV2Environment(t, map[string]string{"TOKEN": value, "_REGION": "west"})
	cmd := exec.Command("go", "run", "./cmd/ejson2env", "--key-from-stdin",
		"--gh-mask-sensitive", "--gh-export-to-env", "--trim-underscore", path)
	cmd.Stdin = strings.NewReader(priv + "\n")
	script, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}

	envFile := filepath.Join(t.TempDir(), "GitHub env")
	cmd = exec.Command(shell, "-ec", "eval \"$SCRIPT\"\nprintf '%s' \"$TOKEN\"")
	cmd.Env = []string{"GITHUB_ENV=" + envFile, "SCRIPT=" + string(script)}
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("shell failed: %v\n%s", err, output)
	}
	want := "::add-mask::test 'value' with $HOME, 25%25\t%0AEJSON_EOF%0A\n" + value
	if string(output) != want {
		t.Errorf("runner output = %q, want %q", output, want)
	}

	content, err := os.ReadFile(envFile)
	if err != nil {
		t.Fatal(err)
	}
	want = "REGION=west\nTOKEN<<EJSON_EOF_\n" + value + "\nEJSON_EOF_\n"
	if string(content) != want {
		t.Errorf("environment file = %q, want %q", content, want)
	}
}

func TestCLIRejectsDuplicateTrimmedNames(t *testing.T) {
	path, priv := writeV2Environment(t, map[string]string{"REGION": "secret", "_REGION": "public", "OTHER": "other"})
	for _, flags := range [][]string{nil, {"--gh-mask-sensitive", "--gh-export-to-env"}} {
		args := append([]string{"run", "./cmd/ejson2env", "--key-from-stdin", "--trim-underscore"}, flags...)
		cmd := exec.Command("go", append(args, path)...)
		cmd.Stdin = strings.NewReader(priv)
		stdout, err := cmd.Output()
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("flags %v: expected nonzero exit, got %v", flags, err)
		}
		if !strings.Contains(string(exit.Stderr), `duplicate environment name "REGION"`) {
			t.Fatalf("flags %v: unexpected stderr %s", flags, exit.Stderr)
		}
		if len(stdout) != 0 {
			t.Fatalf("flags %v: unexpected stdout %q", flags, stdout)
		}
	}
}

func TestGitHubOptionsAreIndependent(t *testing.T) {
	values := map[string]string{"TOKEN": "private", "_REGION": "west"}
	const assignments = "TOKEN=private\n_REGION=west\n"
	cases := []struct {
		name    string
		options ejson2env.ExportOptions
		want    string
	}{
		{"quiet", ejson2env.ExportOptions{Quiet: true}, assignments},
		{"mask", ejson2env.ExportOptions{Quiet: true, GitHubMaskSensitive: true},
			"printf '%s\\n' ::add-mask::private\n" + assignments},
		{"env file", ejson2env.ExportOptions{Quiet: true, GitHubExportToEnv: true},
			"printf '%s\\n' TOKEN=private >> \"$GITHUB_ENV\"\n" +
				"printf '%s\\n' _REGION=west >> \"$GITHUB_ENV\"\n" + assignments},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			if err := tc.options.Write(&out, values); err != nil {
				t.Fatal(err)
			}
			if got := out.String(); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
