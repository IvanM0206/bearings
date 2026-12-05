package notebook

import (
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
)

// MaxKeptNames is the most names a [DeletePlan] lists in Kept; KeptCount
// has the full count.
const MaxKeptNames = 20

// DeletePlan is what [Notebook.Delete] removes: exactly the files whose
// paths match the layout of SPEC §2, plus the directories of the layout
// once they are empty. Anything else in the notebook directory (a .git
// directory, a README, a symlink, a misplaced file) is kept and listed in
// Kept, so that deleting a notebook never deletes something that is not
// part of it.
type DeletePlan struct {
	Sections int // section metadata files
	Topics   int // topic files
	Entries  int // journal entry files

	Kept      []string // relative paths that are kept, sorted, at most MaxKeptNames
	KeptCount int      // number of kept paths

	files []string // relative paths of files to remove, bearings.yaml last
	dirs  []string // relative paths of directories to remove when empty, deepest first
}

// DeleteResult reports what [Notebook.Delete] did.
type DeleteResult struct {
	// FolderRemoved says that the notebook directory itself was removed;
	// it stays when it holds anything that is not part of the notebook.
	FolderRemoved bool
}

// Encloses reports whether dir, once resolved to an absolute, symlink-free
// path, is the notebook root or a directory inside it. A dir that cannot
// be resolved is not enclosed.
func (nb *Notebook) Encloses(dir string) bool {
	resolved, ok := resolveExisting(dir)
	if !ok {
		return false
	}
	r, err := filepath.Rel(nb.fs.root, resolved)
	if err != nil || filepath.IsAbs(r) {
		return false
	}
	return r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator))
}

// PlanDelete lists what [Notebook.Delete] would remove. It changes nothing.
// It refuses with CodeOutsideRoot when the notebook root is the root of a
// filesystem or volume, and enforces the count limits of SPEC §7.
func (nb *Notebook) PlanDelete() (*DeletePlan, error) {
	nb.mu.Lock()
	defer nb.mu.Unlock()
	if isVolumeRoot(nb.fs.root) {
		return nil, newErr(CodeOutsideRoot, "", "")
	}
	p := &deletePlanner{nb: nb, plan: &DeletePlan{}}
	if err := p.walkRoot(); err != nil {
		return nil, err
	}
	pl := p.plan
	sort.Strings(p.kept)
	pl.KeptCount = len(p.kept)
	pl.Kept = p.kept[:min(len(p.kept), MaxKeptNames)]
	// Deepest directories first, so that each is empty when it is removed.
	sort.SliceStable(pl.dirs, func(i, j int) bool {
		return strings.Count(pl.dirs[i], "/") > strings.Count(pl.dirs[j], "/")
	})
	// The configuration goes last: if the deletion stops halfway, what is
	// left is still a notebook and the deletion can be run again.
	pl.files = append(pl.files, ConfigFile)
	return pl, nil
}

// Delete removes the files and directories of plan, which must come from
// [Notebook.PlanDelete] on this notebook, and then the notebook directory
// itself if nothing else is left in it. It never follows a symlink and
// never removes a directory that is not empty: files that appeared after
// the plan was made are kept. Files that disappeared are ignored.
//
// After Delete the Notebook must not be used.
func (nb *Notebook) Delete(plan *DeletePlan) (DeleteResult, error) {
	nb.mu.Lock()
	defer nb.mu.Unlock()
	if plan == nil || len(plan.files) == 0 || isVolumeRoot(nb.fs.root) {
		return DeleteResult{}, newErr(CodeOutsideRoot, "", "")
	}
	for _, rel := range plan.files {
		if err := nb.fs.removeRegular(rel); err != nil {
			return DeleteResult{}, err
		}
	}
	for _, rel := range plan.dirs {
		nb.fs.removeEmptyDir(rel)
	}
	return DeleteResult{FolderRemoved: nb.fs.removeRoot()}, nil
}

// isVolumeRoot reports whether root is the root of a filesystem or volume
// (/, C:\, \\server\share\).
func isVolumeRoot(root string) bool {
	return filepath.Dir(root) == root
}

type deletePlanner struct {
	nb   *Notebook
	plan *DeletePlan
	kept []string
}

func (p *deletePlanner) keep(rel string) { p.kept = append(p.kept, rel) }

// file adds rel to the plan if it is a regular file and keeps it otherwise
// (a symlink or a special file at a notebook path is not ours to remove).
func (p *deletePlanner) file(rel string, e fs.DirEntry) bool {
	if !e.Type().IsRegular() {
		p.keep(rel)
		return false
	}
	p.plan.files = append(p.plan.files, rel)
	return true
}

// dir lists rel when e is a real directory, and keeps it otherwise.
func (p *deletePlanner) dir(rel string, e fs.DirEntry) ([]fs.DirEntry, bool, error) {
	if e.Type()&fs.ModeSymlink != 0 || !e.IsDir() {
		p.keep(rel)
		return nil, false, nil
	}
	entries, err := p.nb.fs.readDir(rel)
	if err != nil {
		return nil, false, err
	}
	p.plan.dirs = append(p.plan.dirs, rel)
	return entries, true, nil
}

func (p *deletePlanner) walkRoot() error {
	fi, err := p.nb.fs.lstat(ConfigFile)
	if err != nil {
		return err
	}
	if err := checkFileInfo(ConfigFile, fi); err != nil {
		return err
	}
	entries, err := p.nb.fs.readRootDir()
	if err != nil {
		return err
	}
	for _, e := range entries {
		name := e.Name()
		switch name {
		case ConfigFile:
			// Added last by PlanDelete.
		case SectionsDir:
			if err := p.walkSections(e); err != nil {
				return err
			}
		case JournalDir:
			if err := p.walkJournal(e); err != nil {
				return err
			}
		default:
			p.keep(name)
		}
	}
	return nil
}

func (p *deletePlanner) walkSections(e fs.DirEntry) error {
	secs, ok, err := p.dir(SectionsDir, e)
	if err != nil || !ok {
		return err
	}
	n := 0
	for _, s := range secs {
		rel := SectionsDir + "/" + s.Name()
		if !ValidSlug(s.Name()) {
			p.keep(rel)
			continue
		}
		files, ok, err := p.dir(rel, s)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		if n++; n > MaxSections {
			return limitErr(LimitSections, SectionsDir, MaxSections)
		}
		topics := 0
		for _, f := range files {
			frel := rel + "/" + f.Name()
			info, err := ClassifyPath(frel)
			if err != nil || info.Kind == PathUnknown {
				p.keep(frel)
				continue
			}
			if !p.file(frel, f) {
				continue
			}
			if info.Kind == PathSection {
				p.plan.Sections++
				continue
			}
			p.plan.Topics++
			if topics++; topics > MaxTopicsPerSection {
				return limitErr(LimitTopicsPerSection, rel, MaxTopicsPerSection)
			}
		}
	}
	return nil
}

func (p *deletePlanner) walkJournal(e fs.DirEntry) error {
	years, ok, err := p.dir(JournalDir, e)
	if err != nil || !ok {
		return err
	}
	for _, y := range years {
		yRel := JournalDir + "/" + y.Name()
		if !yearDirRe.MatchString(y.Name()) {
			p.keep(yRel)
			continue
		}
		months, ok, err := p.dir(yRel, y)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		for _, m := range months {
			mRel := yRel + "/" + m.Name()
			if !monthDirRe.MatchString(m.Name()) {
				p.keep(mRel)
				continue
			}
			files, ok, err := p.dir(mRel, m)
			if err != nil {
				return err
			}
			if !ok {
				continue
			}
			for _, f := range files {
				frel := mRel + "/" + f.Name()
				info, err := ClassifyPath(frel)
				if err != nil || info.Kind != PathEntry {
					p.keep(frel)
					continue
				}
				if !p.file(frel, f) {
					continue
				}
				if p.plan.Entries++; p.plan.Entries > MaxJournalEntries {
					return limitErr(LimitJournalEntries, JournalDir, MaxJournalEntries)
				}
			}
		}
	}
	return nil
}
