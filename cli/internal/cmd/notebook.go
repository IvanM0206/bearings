package cmd

import (
	"bufio"
	"io"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/IvanM0206/bearings/cli/internal/output"
)

func (a *app) newNotebook() *cobra.Command {
	c := a.group("notebook", a.t("cmd.notebook.short"), a.t("cmd.notebook.long"))
	c.AddCommand(a.newNotebookRm())
	return c
}

type notebookRemovedJSON struct {
	Deleted struct {
		Path          string `json:"path"`
		Sections      int    `json:"sections"`
		Topics        int    `json:"topics"`
		Entries       int    `json:"journal_entries"`
		FolderRemoved bool   `json:"folder_removed"`
	} `json:"deleted"`
	Kept      []string `json:"kept"`
	KeptCount int      `json:"kept_count"`
}

func (a *app) newNotebookRm() *cobra.Command {
	var yes bool
	c := &cobra.Command{
		Use:   "rm",
		Short: a.t("cmd.notebook_rm.short"),
		Long:  a.t("cmd.notebook_rm.long"),
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			return a.runNotebookRm(yes)
		},
	}
	c.Flags().BoolVarP(&yes, "yes", "y", false, a.t("flag.yes"))
	return c
}

func (a *app) runNotebookRm(yes bool) error {
	nb, _, err := a.open()
	if err != nil {
		return err
	}
	root := nb.Root()
	// Never delete a notebook that is, or holds, the home directory: a
	// notebook created there by mistake is cleaned up by hand.
	if a.env.UserHomeDir != nil {
		if home, herr := a.env.UserHomeDir(); herr == nil && home != "" && nb.Encloses(home) {
			return a.usagef("err.notebook_rm_home", output.Line(root))
		}
	}
	// Plan before asking: the prompt states exactly what will be deleted
	// and what will be kept.
	plan, err := nb.PlanDelete()
	if err != nil {
		return a.wrap(err)
	}
	name := output.Line(filepath.Base(root))
	prompt := a.t("notebook.rm_prompt", output.Line(root), plan.Sections, plan.Topics, plan.Entries)
	if plan.KeptCount > 0 {
		prompt += "\n" + a.t("notebook.rm_keeps", a.keptList(plan.Kept, plan.KeptCount))
	}
	prompt += "\n" + a.t("notebook.rm_type_name", name)
	if err := a.confirmTyped(yes, prompt, name); err != nil {
		return err
	}
	res, err := nb.Delete(plan)
	if err != nil {
		return a.partial(a.wrap(err))
	}
	if a.jsonOut {
		var j notebookRemovedJSON
		j.Deleted.Path = root
		j.Deleted.Sections, j.Deleted.Topics, j.Deleted.Entries = plan.Sections, plan.Topics, plan.Entries
		j.Deleted.FolderRemoved = res.FolderRemoved
		j.Kept, j.KeptCount = plan.Kept, plan.KeptCount
		if j.Kept == nil {
			j.Kept = []string{}
		}
		return a.writeJSON(j)
	}
	p := a.out()
	p.println(a.t("notebook.removed", output.Line(root), plan.Sections, plan.Topics, plan.Entries))
	if !res.FolderRemoved {
		p.println(a.t("notebook.folder_kept", a.keptList(plan.Kept, plan.KeptCount)))
	}
	return p.err
}

// keptList renders the kept paths for a message, noting how many more
// there are when the list was cut.
func (a *app) keptList(kept []string, count int) string {
	names := make([]string, len(kept))
	for i, k := range kept {
		names[i] = output.Line(k)
	}
	s := strings.Join(names, ", ")
	if more := count - len(kept); more > 0 {
		s += " " + a.t("notebook.kept_more", more)
	}
	return s
}

// confirmTyped is like confirm, but on a terminal the person must type
// want (the notebook's folder name) instead of answering yes: deleting a
// whole notebook should not happen by pressing y out of habit.
func (a *app) confirmTyped(yes bool, prompt, want string) error {
	if yes {
		return nil
	}
	if !a.env.Interactive {
		return a.usagef("err.confirm_needed")
	}
	_, _ = io.WriteString(a.env.Stderr, prompt+" ")
	var line string
	if a.env.Stdin != nil {
		line, _ = bufio.NewReader(io.LimitReader(a.env.Stdin, 1024)).ReadString('\n')
	}
	if want == "" || strings.TrimSpace(line) != want {
		return &exitError{code: ExitFailure, msg: a.t("err.cancelled")}
	}
	return nil
}
