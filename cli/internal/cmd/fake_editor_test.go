package cmd

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// fakeEditor writes a small shell script that stands in for the user's
// editor. It first records facts about how it was started (argument count,
// file name, modes, initial content), then runs body, in which $last is the
// file to edit. The script lives in a directory with a space in its name,
// so that quoting is exercised. It returns the value to put in $EDITOR and
// the record.
type fakeEditorRun struct {
	t      *testing.T
	cmd    string
	logDir string
}

func newFakeEditor(t *testing.T, body string) *fakeEditorRun {
	t.Helper()
	// On Windows the script runs through the sh that ships with Git for
	// Windows, since an editor command is executed without a shell.
	sh := ""
	if runtime.GOOS == "windows" {
		var err error
		if sh, err = exec.LookPath("sh"); err != nil {
			t.Skip("no sh on PATH to run the fake editor")
		}
	}
	dir := filepath.Join(t.TempDir(), "my editors")
	must(t, os.Mkdir(dir, 0o700))
	slashDir := filepath.ToSlash(dir)
	script := `#!/bin/sh
for last; do :; done
{
  echo "args=$#"
  echo "first=$1"
  echo "file=$last"
  echo "filemode=$(stat -c %a "$last" 2>/dev/null || stat -f %Lp "$last")"
  echo "dirmode=$(stat -c %a "$(dirname "$last")" 2>/dev/null || stat -f %Lp "$(dirname "$last")")"
} > "` + slashDir + `/record"
cp "$last" "` + slashDir + `/initial"
` + body + "\n"
	path := filepath.Join(dir, "fake editor.sh")
	must(t, os.WriteFile(path, []byte(script), 0o700))
	cmd := `"` + path + `" --wait`
	if sh != "" {
		cmd = `"` + filepath.ToSlash(sh) + `" "` + filepath.ToSlash(path) + `" --wait`
	}
	return &fakeEditorRun{t: t, cmd: cmd, logDir: dir}
}

// record returns the facts the editor wrote down.
func (f *fakeEditorRun) record() map[string]string {
	f.t.Helper()
	b, err := os.ReadFile(filepath.Join(f.logDir, "record"))
	if err != nil {
		f.t.Fatalf("the editor did not run: %v", err)
	}
	out := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		k, v, _ := strings.Cut(line, "=")
		out[k] = v
	}
	return out
}

// initial returns the content the file had when the editor started.
func (f *fakeEditorRun) initial() string {
	f.t.Helper()
	b, err := os.ReadFile(filepath.Join(f.logDir, "initial"))
	must(f.t, err)
	return string(b)
}

// runEditing runs the CLI with the fake editor as $EDITOR and a private
// TMPDIR, which it returns so that tests can check for leftovers.
func runEditing(t *testing.T, dir string, f *fakeEditorRun, args ...string) (result, string) {
	t.Helper()
	tmp := t.TempDir()
	setTempDir(t, tmp)
	r := runOpts(t, opts{env: map[string]string{"BEARINGS_NOTEBOOK": dir, "EDITOR": f.cmd}, now: laterNow}, args...)
	return r, tmp
}

// leftovers lists what is left in the temp directory matching prefix.
func leftovers(t *testing.T, tmp, prefix string) []string {
	t.Helper()
	entries, err := os.ReadDir(tmp)
	must(t, err)
	var out []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), prefix) {
			out = append(out, filepath.Join(tmp, e.Name()))
		}
	}
	return out
}

// setTempDir points os.TempDir at dir: TMPDIR on POSIX systems, TMP and TEMP
// on Windows.
func setTempDir(t *testing.T, dir string) {
	t.Helper()
	t.Setenv("TMPDIR", dir)
	t.Setenv("TMP", dir)
	t.Setenv("TEMP", dir)
}
