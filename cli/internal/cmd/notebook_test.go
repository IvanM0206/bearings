package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func gone(t *testing.T, p string) bool {
	t.Helper()
	_, err := os.Lstat(p)
	return os.IsNotExist(err)
}

func TestNotebookRm(t *testing.T) {
	t.Run("refuses without --yes when not on a terminal", func(t *testing.T) {
		dir := newFixture(t)
		r := runOpts(t, opts{env: map[string]string{"BEARINGS_NOTEBOOK": dir}, stdin: "nb\n"}, "notebook", "rm")
		wantFail(t, r, ExitUsage, "needs confirmation")
		if gone(t, filepath.Join(dir, "bearings.yaml")) {
			t.Fatal("deleted without confirmation")
		}
	})

	t.Run("--yes deletes the notebook and its folder", func(t *testing.T) {
		dir := newFixture(t)
		r := runIn(t, dir, "notebook", "rm", "--yes")
		wantOK(t, r)
		want := "Deleted the notebook at " + dir + ": 2 sections, 5 topics, 3 journal entries.\n"
		if r.stdout != want {
			t.Errorf("stdout %q, want %q", r.stdout, want)
		}
		if !gone(t, dir) {
			t.Error("folder still exists")
		}
		if gone(t, filepath.Dir(dir)) {
			t.Error("parent folder removed")
		}
	})

	t.Run("terminal: prompt states what is deleted and asks for the folder name", func(t *testing.T) {
		dir := newFixture(t)
		r := runOpts(t, opts{env: map[string]string{"BEARINGS_NOTEBOOK": dir}, stdin: "nb\n", interactive: true}, "notebook", "rm")
		wantOK(t, r)
		for _, s := range []string{"Delete the notebook at " + dir, "2 sections, 5 topics and 3 journal entries", "cannot be undone", "Type the folder name (nb) to confirm:"} {
			if !strings.Contains(r.stderr, s) {
				t.Errorf("prompt lacks %q:\n%s", s, r.stderr)
			}
		}
		if !gone(t, dir) {
			t.Error("not deleted")
		}
	})

	t.Run("terminal: y or a wrong name cancels", func(t *testing.T) {
		for _, answer := range []string{"y\n", "yes\n", "NB\n", "n\n", ""} {
			dir := newFixture(t)
			r := runOpts(t, opts{env: map[string]string{"BEARINGS_NOTEBOOK": dir}, stdin: answer, interactive: true}, "notebook", "rm")
			wantFail(t, r, ExitFailure, "nothing was changed")
			if gone(t, filepath.Join(dir, "bearings.yaml")) {
				t.Fatalf("answer %q deleted the notebook", answer)
			}
		}
	})

	t.Run("keeps other files and says so", func(t *testing.T) {
		dir := newFixture(t)
		must(t, os.MkdirAll(filepath.Join(dir, ".git"), 0o700))
		must(t, os.WriteFile(filepath.Join(dir, ".git", "HEAD"), []byte("x"), 0o600))
		must(t, os.WriteFile(filepath.Join(dir, "README.md"), []byte("x"), 0o600))
		r := runOpts(t, opts{env: map[string]string{"BEARINGS_NOTEBOOK": dir}, stdin: "nb\n", interactive: true}, "notebook", "rm")
		wantOK(t, r)
		if !strings.Contains(r.stderr, "Files that are not part of the notebook are kept: .git, README.md.") {
			t.Errorf("prompt does not list kept files:\n%s", r.stderr)
		}
		if !strings.Contains(r.stdout, "The folder was kept because it holds other files: .git, README.md.") {
			t.Errorf("stdout %q", r.stdout)
		}
		for _, rel := range []string{".git/HEAD", "README.md"} {
			if gone(t, filepath.Join(dir, rel)) {
				t.Errorf("%s was deleted", rel)
			}
		}
		if !gone(t, filepath.Join(dir, "bearings.yaml")) || !gone(t, filepath.Join(dir, "sections")) || !gone(t, filepath.Join(dir, "journal")) {
			t.Error("notebook files left behind")
		}
	})

	t.Run("json", func(t *testing.T) {
		dir := newFixture(t)
		must(t, os.WriteFile(filepath.Join(dir, "README.md"), []byte("x"), 0o600))
		j := decode(t, runIn(t, dir, "notebook", "rm", "-y", "--json").stdout)
		d := j["deleted"].(map[string]any)
		if d["path"] != dir || d["sections"] != 2.0 || d["topics"] != 5.0 || d["journal_entries"] != 3.0 || d["folder_removed"] != false {
			t.Errorf("deleted %v", d)
		}
		if k := j["kept"].([]any); len(k) != 1 || k[0] != "README.md" || j["kept_count"] != 1.0 {
			t.Errorf("kept %v", j)
		}
	})

	t.Run("refuses a folder that is not a notebook", func(t *testing.T) {
		dir := t.TempDir()
		must(t, os.WriteFile(filepath.Join(dir, "important.txt"), []byte("x"), 0o600))
		wantFail(t, runIn(t, dir, "notebook", "rm", "--yes"), ExitNotebook, "no notebook found")
		if gone(t, filepath.Join(dir, "important.txt")) {
			t.Fatal("deleted a file of a folder that is not a notebook")
		}
		wantFail(t, runIn(t, filepath.Join(dir, "missing"), "notebook", "rm", "--yes"), ExitNotebook, "no notebook found")
	})

	t.Run("refuses a notebook that is or holds the home folder", func(t *testing.T) {
		dir := newFixture(t)
		home := filepath.Join(dir, "home")
		must(t, os.MkdirAll(home, 0o700))
		for _, h := range []string{dir, home} {
			r := runCLI(t, map[string]string{"BEARINGS_NOTEBOOK": dir, "HOME": h}, "notebook", "rm", "--yes")
			wantFail(t, r, ExitUsage, "home folder")
			if gone(t, filepath.Join(dir, "bearings.yaml")) {
				t.Fatalf("home %s: notebook deleted", h)
			}
		}
		// A notebook inside the home folder is fine.
		r := runCLI(t, map[string]string{"BEARINGS_NOTEBOOK": dir, "HOME": filepath.Dir(dir)}, "notebook", "rm", "--yes")
		wantOK(t, r)
	})

	t.Run("rejects arguments", func(t *testing.T) {
		dir := newFixture(t)
		wantFail(t, runIn(t, dir, "notebook", "rm", "other", "--yes"), ExitUsage, "unknown command")
		if gone(t, filepath.Join(dir, "bearings.yaml")) {
			t.Fatal("deleted")
		}
	})

	t.Run("spanish", func(t *testing.T) {
		dir := newFixture(t)
		r := runOpts(t, opts{env: map[string]string{"BEARINGS_NOTEBOOK": dir, "BEARINGS_LANG": "es"}, stdin: "nb\n", interactive: true}, "notebook", "rm")
		wantOK(t, r)
		if !strings.Contains(r.stderr, "Escribe el nombre de la carpeta (nb) para confirmar:") {
			t.Errorf("stderr %q", r.stderr)
		}
		if r.stdout != "Cuaderno en "+dir+" eliminado: 2 secciones, 5 temas, 3 entradas de bitácora.\n" {
			t.Errorf("stdout %q", r.stdout)
		}
	})

	t.Run("folder name with escape sequences is shown sanitized", func(t *testing.T) {
		tmp, err := filepath.EvalSymlinks(t.TempDir())
		must(t, err)
		dir := filepath.Join(tmp, "nb\x1b[31m")
		r := runCLI(t, map[string]string{"BEARINGS_NOTEBOOK": dir}, "init")
		if r.code != 0 {
			t.Skipf("cannot create such a folder here: %s", r.stderr)
		}
		r = runOpts(t, opts{env: map[string]string{"BEARINGS_NOTEBOOK": dir}, stdin: "x\n", interactive: true}, "notebook", "rm")
		if bytes.ContainsRune([]byte(r.stderr), 0x1b) {
			t.Errorf("escape sequence reached the terminal: %q", r.stderr)
		}
	})
}
