package cmd

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/alajmo/mani/core"
	"github.com/alajmo/mani/core/dao"
	"github.com/alajmo/mani/core/exec"
)

func pullCmd(config *dao.Config, configErr *error) *cobra.Command {
	var projectFlags core.ProjectFlags
	var forks uint32

	cmd := cobra.Command{
		Use:   "pull [projects]",
		Short: "Pull changes of projects on their configured branch",
		Long: `Pull changes from the remote of each project, with git pull --ff-only.
Every project must be on the branch that is configured for it. For each one
that is not, you are asked to switch it to that branch, set the configured
branch to the one it is on, or skip it, before any project is pulled. Without
a terminal to ask on, none of the projects are pulled. Projects are pulled in parallel; as git can't
prompt for credentials then, use --forks 1 for repositories that need them.`,
		Example: `  # Pull all projects
  mani pull

  # Pull projects by tag
  mani pull --tags frontend

  # Pull projects one at a time
  mani pull --forks 1`,
		Run: func(cmd *cobra.Command, args []string) {
			core.CheckIfError(*configErr)
			if forks == 0 {
				core.Exit(&core.ZeroNotAllowed{Name: "forks"})
			}
			runPull(config, args, projectFlags, forks)
		},
		ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			if *configErr != nil {
				return []string{}, cobra.ShellCompDirectiveDefault
			}

			projectNames := config.GetProjectNameAndDesc()
			return projectNames, cobra.ShellCompDirectiveNoFileComp
		},
		DisableAutoGenTag: true,
	}

	cmd.Flags().Uint32VarP(&forks, "forks", "f", 4, "maximum number of concurrent pulls")

	cmd.Flags().StringSliceVarP(&projectFlags.Tags, "tags", "t", []string{}, "pull projects by tags")
	err := cmd.RegisterFlagCompletionFunc("tags", func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		if *configErr != nil {
			return []string{}, cobra.ShellCompDirectiveDefault
		}

		options := config.GetTags()
		return options, cobra.ShellCompDirectiveDefault
	})
	core.CheckIfError(err)

	cmd.Flags().StringVarP(&projectFlags.TagsExpr, "tags-expr", "E", "", "pull projects by tag expression")

	cmd.Flags().StringSliceVarP(&projectFlags.Paths, "paths", "d", []string{}, "pull projects by path")
	err = cmd.RegisterFlagCompletionFunc("paths", func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		if *configErr != nil {
			return []string{}, cobra.ShellCompDirectiveDefault
		}

		options := config.GetProjectPaths()
		return options, cobra.ShellCompDirectiveDefault
	})
	core.CheckIfError(err)

	return &cmd
}

func runPull(config *dao.Config, args []string, projectFlags core.ProjectFlags, forks uint32) {
	// No targeting flag means all projects
	allProjects := len(args) == 0 &&
		projectFlags.TagsExpr == "" &&
		len(projectFlags.Paths) == 0 &&
		len(projectFlags.Tags) == 0

	projects, err := config.FilterProjects(false, allProjects, args, projectFlags.Paths, projectFlags.Tags, projectFlags.TagsExpr)
	core.CheckIfError(err)

	checks, err := exec.CheckBranches(config, projects)
	core.CheckIfError(err)

	reasons := map[string]string{}
	for _, check := range checks {
		if !check.OK() {
			reasons[check.Project.Name] = check.Reason()
		}
	}
	if len(reasons) > 0 && (!term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd()))) {
		core.CheckIfError(&core.ProjectsNotPullable{Reasons: reasons})
	}

	// Every project that is not on its configured branch is resolved before
	// any project is pulled, so that an abort leaves them all unpulled.
	var pull []exec.BranchCheck
	for _, check := range checks {
		if check.OK() {
			pull = append(pull, check)
			continue
		}
		switch resolveBranch(config, check, readKey) {
		case pullProject:
			pull = append(pull, check)
		case abortPull:
			fmt.Println("Aborted: no projects were pulled.")
			return
		}
	}

	core.CheckIfError(exec.PullProjects(pull, forks))
}

type branchResolution int

const (
	pullProject branchResolution = iota
	skipProject
	abortPull
)

// resolveBranch asks what to do with a project that is not on its configured
// branch: switch it to that branch, set the configured branch to the one it is
// on, skip it, or abort. A key that is not an option is ignored, and a switch
// or an update that fails asks again.
func resolveBranch(config *dao.Config, check exec.BranchCheck, readKey func() (byte, error)) branchResolution {
	name, branch, current := check.Project.Name, check.Project.Branch, check.Current
	canSwitch := check.IsClone && branch != ""
	canUpdate := check.IsClone && current != ""

	var options []string
	if canSwitch {
		options = append(options, fmt.Sprintf("  [s]witch to `%s`", branch))
	}
	if canUpdate {
		options = append(options, fmt.Sprintf("  [u]pdate branch config to `%s`", current))
	}
	options = append(options, "  s[k]ip", "  [a]bort")
	menu := fmt.Sprintf("Project `%s`: %s\n%s\n", name, check.Reason(), strings.Join(options, "\n"))

	fmt.Print(menu)
	for {
		key, err := readKey()
		if err != nil {
			return abortPull
		}
		switch key {
		case 's', 'S':
			if !canSwitch {
				continue
			}
			if err := exec.SwitchBranch(check); err != nil {
				fmt.Printf("Failed to switch project `%s` to `%s`\n", name, branch)
				fmt.Print(menu)
				continue
			}
			return pullProject
		case 'u', 'U':
			if !canUpdate {
				continue
			}
			if err := dao.SetProjectBranch(config.Path, name, current); err != nil {
				fmt.Printf("error: %v\n", err)
				fmt.Print(menu)
				continue
			}
			fmt.Printf("Set the branch of project `%s` to `%s` in %s\n", name, current, config.Path)
			return pullProject
		case 'k', 'K':
			return skipProject
		// Ctrl-C and Ctrl-D, which raw mode hands over as keys
		case 'a', 'A', 3, 4:
			return abortPull
		}
	}
}

// readKey reads one key from the terminal, without waiting for Enter.
func readKey() (byte, error) {
	fd := int(os.Stdin.Fd())
	state, err := term.MakeRaw(fd)
	if err != nil {
		return 0, err
	}
	defer func() { _ = term.Restore(fd, state) }()

	var b [1]byte
	if _, err := os.Stdin.Read(b[:]); err != nil {
		return 0, err
	}
	return b[0], nil
}
