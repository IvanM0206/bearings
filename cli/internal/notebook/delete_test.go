package notebook

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"testing"
)

// fillDeleteFixture adds two sections, three topics and two journal entries.
func fillDeleteFixture(t *testing.T, h *harness) {
	t.Helper()
	must[Section](t)(h.nb.AddSection(NewSection{Slug: "tech", Title: "Tech"}))
	must[Section](t)(h.nb.AddSection(NewSection{Slug: "team", Title: "Team"}))
	must[Topic](t)(h.nb.AddTopic(NewTopic{Section: "tech", Slug: "a", Title: "A"}))
	must[Topic](t)(h.nb.AddTopic(NewTopic{Section: "tech", Slug: "b", Title: "B"}))
	must[Topic](t)(h.nb.AddTopic(NewTopic{Section: "team", Slug: "c", Title: "C"}))
	must[Entry](t)(h.nb.AddEntry(NewEntry{Body: "one", Section: "tech"}))
	must[Entry](t)(h.nb.AddEntry(NewEntry{Date: Date{2025, 2, 1}, Body: "two"}))
}

func exists(t *testing.T, p string) bool {
	t.Helper()
	_, err := os.Lstat(p)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	return err == nil
}

func TestDeleteRemovesWholeNotebook(t *testing.T) {
	h := newHarness(t)
	fillDeleteFixture(t, h)
	root := h.nb.Root()
	plan := must[*DeletePlan](t)(h.nb.PlanDelete())
	if plan.Sections != 2 || plan.Topics != 3 || plan.Entries != 2 || plan.KeptCount != 0 || len(plan.Kept) != 0 {
		t.Fatalf("plan %+v", plan)
	}
	if last := plan.files[len(plan.files)-1]; last != ConfigFile {
		t.Errorf("bearings.yaml must be removed last, got %s", last)
	}
	if !exists(t, root) {
		t.Fatal("PlanDelete changed something")
	}
	res := must[DeleteResult](t)(h.nb.Delete(plan))
	if !res.FolderRemoved {
		t.Error("folder not removed")
	}
	if exists(t, root) {
		t.Error("notebook folder still exists")
	}
	if !exists(t, filepath.Dir(root)) {
		t.Error("parent folder was removed")
	}
}

func TestDeleteKeepsFilesOutsideTheFormat(t *testing.T) {
	h := newHarness(t)
	fillDeleteFixture(t, h)
	others := []string{
		".git/config",
		"README.md",
		"sections/tech/notes.txt",
		"sections/Bad Name/x.md",
		"journal/2025/02/2024-01-01-0123456789.md", // date does not match its folders
		"journal/misc.md",
	}
	for _, rel := range others {
		h.write(t, rel, "keep me")
	}
	plan := must[*DeletePlan](t)(h.nb.PlanDelete())
	want := []string{".git", "README.md", "journal/2025/02/2024-01-01-0123456789.md", "journal/misc.md", "sections/Bad Name", "sections/tech/notes.txt"}
	if !reflect.DeepEqual(plan.Kept, want) || plan.KeptCount != len(want) {
		t.Fatalf("kept %v (%d), want %v", plan.Kept, plan.KeptCount, want)
	}
	if plan.Sections != 2 || plan.Topics != 3 || plan.Entries != 2 {
		t.Fatalf("plan %+v", plan)
	}
	res := must[DeleteResult](t)(h.nb.Delete(plan))
	if res.FolderRemoved {
		t.Error("folder removed although it holds other files")
	}
	for _, rel := range others {
		if !exists(t, h.path(rel)) {
			t.Errorf("%s was deleted", rel)
		}
	}
	for _, rel := range []string{ConfigFile, "sections/tech/_section.md", "sections/tech/a.md", "sections/team", "journal/2026"} {
		if exists(t, h.path(rel)) {
			t.Errorf("%s was not deleted", rel)
		}
	}
	if _, err := Open(h.dir, nil); CodeOf(err) != CodeNotNotebook {
		t.Errorf("what is left must not be a notebook: %v", err)
	}
}

func TestDeleteKeptListIsCapped(t *testing.T) {
	h := newHarness(t)
	for i := range MaxKeptNames + 5 {
		h.write(t, "extra-"+strconv.Itoa(100+i), "x")
	}
	plan := must[*DeletePlan](t)(h.nb.PlanDelete())
	if len(plan.Kept) != MaxKeptNames || plan.KeptCount != MaxKeptNames+5 {
		t.Fatalf("kept %d names, count %d", len(plan.Kept), plan.KeptCount)
	}
}

func TestDeleteNeverFollowsSymlinks(t *testing.T) {
	h := newHarness(t)
	fillDeleteFixture(t, h)
	outside := t.TempDir()
	victim := filepath.Join(outside, "victim.md")
	if err := os.WriteFile(victim, []byte("outside"), 0o600); err != nil {
		t.Fatal(err)
	}
	outsideSec := filepath.Join(outside, "sec")
	if err := os.MkdirAll(outsideSec, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"_section.md", "x.md"} {
		if err := os.WriteFile(filepath.Join(outsideSec, f), []byte("outside"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	links := map[string]string{
		"sections/tech/linked.md": victim,     // a topic path that is a symlink
		"sections/other":          outsideSec, // a section directory that is a symlink
		"journal/2027":            outside,    // a year directory that is a symlink
	}
	for rel, target := range links {
		if err := os.Symlink(target, h.path(rel)); err != nil {
			if runtime.GOOS == "windows" {
				t.Skipf("symlinks not available: %v", err)
			}
			t.Fatal(err)
		}
	}
	plan := must[*DeletePlan](t)(h.nb.PlanDelete())
	want := []string{"journal/2027", "sections/other", "sections/tech/linked.md"}
	if !reflect.DeepEqual(plan.Kept, want) {
		t.Fatalf("kept %v, want %v", plan.Kept, want)
	}
	res := must[DeleteResult](t)(h.nb.Delete(plan))
	if res.FolderRemoved {
		t.Error("folder removed although it holds symlinks")
	}
	for _, p := range []string{victim, filepath.Join(outsideSec, "_section.md"), filepath.Join(outsideSec, "x.md")} {
		if !exists(t, p) {
			t.Errorf("%s outside the notebook was deleted", p)
		}
	}
	for rel := range links {
		if !exists(t, h.path(rel)) {
			t.Errorf("symlink %s was removed", rel)
		}
	}
}

func TestDeleteSwappedForSymlinkAfterPlan(t *testing.T) {
	h := newHarness(t)
	fillDeleteFixture(t, h)
	plan := must[*DeletePlan](t)(h.nb.PlanDelete())
	// Between the plan and the deletion, a planned directory is replaced
	// by a symlink to a directory outside with files of the same names.
	outside := t.TempDir()
	for _, f := range []string{"_section.md", "a.md", "b.md"} {
		if err := os.WriteFile(filepath.Join(outside, f), []byte("outside"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.RemoveAll(h.path("sections/tech")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, h.path("sections/tech")); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symlinks not available: %v", err)
		}
		t.Fatal(err)
	}
	if _, err := h.nb.Delete(plan); CodeOf(err) != CodeSymlink {
		t.Fatalf("want a symlink error, got %v", err)
	}
	for _, f := range []string{"_section.md", "a.md", "b.md"} {
		if !exists(t, filepath.Join(outside, f)) {
			t.Errorf("%s outside the notebook was deleted", f)
		}
	}
	if !exists(t, h.path(ConfigFile)) {
		t.Error("bearings.yaml must survive a stopped deletion")
	}
}

func TestDeleteKeepsFilesAddedAfterPlan(t *testing.T) {
	h := newHarness(t)
	fillDeleteFixture(t, h)
	plan := must[*DeletePlan](t)(h.nb.PlanDelete())
	must[Topic](t)(h.nb.AddTopic(NewTopic{Section: "tech", Slug: "late", Title: "Late"}))
	res := must[DeleteResult](t)(h.nb.Delete(plan))
	if res.FolderRemoved {
		t.Error("folder removed although a new topic appeared")
	}
	if !exists(t, h.path("sections/tech/late.md")) {
		t.Error("a topic added after the plan was deleted")
	}
}

func TestDeleteLimits(t *testing.T) {
	t.Run("sections", func(t *testing.T) {
		h := newHarness(t)
		for i := range MaxSections + 1 {
			if err := os.MkdirAll(h.path("sections/s"+strconv.Itoa(i)), 0o700); err != nil {
				t.Fatal(err)
			}
		}
		_, err := h.nb.PlanDelete()
		var e *Error
		if !errors.As(err, &e) || e.Code != CodeLimit || e.Limit != LimitSections {
			t.Fatalf("want sections limit, got %v", err)
		}
	})
	t.Run("topics per section", func(t *testing.T) {
		h := newHarness(t)
		must[Section](t)(h.nb.AddSection(NewSection{Slug: "tech", Title: "Tech"}))
		for i := range MaxTopicsPerSection + 1 {
			h.write(t, "sections/tech/t"+strconv.Itoa(i)+".md", "")
		}
		_, err := h.nb.PlanDelete()
		var e *Error
		if !errors.As(err, &e) || e.Code != CodeLimit || e.Limit != LimitTopicsPerSection {
			t.Fatalf("want topics limit, got %v", err)
		}
	})
}

func TestDeleteRefusesWithoutConfig(t *testing.T) {
	h := newHarness(t)
	if err := os.Remove(h.path(ConfigFile)); err != nil {
		t.Fatal(err)
	}
	if _, err := h.nb.PlanDelete(); CodeOf(err) != CodeNotFound {
		t.Fatalf("got %v", err)
	}
	if !exists(t, h.nb.Root()) {
		t.Fatal("folder removed")
	}
}

func TestDeleteRefusesBadPlan(t *testing.T) {
	h := newHarness(t)
	if _, err := h.nb.Delete(nil); CodeOf(err) != CodeOutsideRoot {
		t.Fatalf("nil plan: %v", err)
	}
	if _, err := h.nb.Delete(&DeletePlan{}); CodeOf(err) != CodeOutsideRoot {
		t.Fatalf("empty plan: %v", err)
	}
	if !exists(t, h.path(ConfigFile)) {
		t.Fatal("something was deleted")
	}
}

func TestIsVolumeRoot(t *testing.T) {
	root := string(filepath.Separator)
	if runtime.GOOS == "windows" {
		root = `C:\`
	}
	if !isVolumeRoot(root) {
		t.Errorf("%s is a volume root", root)
	}
	if isVolumeRoot(filepath.Join(root, "x")) {
		t.Error("a folder is not a volume root")
	}
	// A notebook at a volume root is refused before anything is listed.
	nb := &Notebook{fs: fsys{root: root}}
	if _, err := nb.PlanDelete(); CodeOf(err) != CodeOutsideRoot {
		t.Errorf("PlanDelete at %s: %v", root, err)
	}
	if _, err := nb.Delete(&DeletePlan{files: []string{ConfigFile}}); CodeOf(err) != CodeOutsideRoot {
		t.Errorf("Delete at %s: %v", root, err)
	}
}

func TestEncloses(t *testing.T) {
	h := newHarness(t)
	root := h.nb.Root()
	inside := h.path("sections")
	if err := os.MkdirAll(inside, 0o700); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		dir  string
		want bool
	}{
		{root, true},
		{inside, true},
		{filepath.Dir(root), false},
		{t.TempDir(), false},
		{root + "-sibling", false},
		{filepath.Join(root, "missing"), false},
		{"", false},
	}
	for _, tc := range tests {
		if got := h.nb.Encloses(tc.dir); got != tc.want {
			t.Errorf("Encloses(%q) = %v, want %v", tc.dir, got, tc.want)
		}
	}
}
