package cmd

import (
	"bufio"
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
	in := bufio.NewReader(os.Stdin)
	var pull []exec.BranchCheck
	for _, check := range checks {
		if check.OK() {
			pull = append(pull, check)
			continue
		}
		switch resolveBranch(config, check, in) {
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
// on, skip it, or abort. A switch or an update that fails asks again.
func resolveBranch(config *dao.Config, check exec.BranchCheck, in *bufio.Reader) branchResolution {
	name, branch, current := check.Project.Name, check.Project.Branch, check.Current
	canSwitch := check.IsClone && branch != ""
	canUpdate := check.IsClone && current != ""

	var options []string
	if canSwitch {
		options = append(options, fmt.Sprintf("[s]witch to `%s`", branch))
	}
	if canUpdate {
		options = append(options, fmt.Sprintf("[u]pdate %s to `%s`", config.Path, current))
	}
	options = append(options, "s[k]ip", "[a]bort")

	for {
		fmt.Printf("Project `%s`: %s\n%s: ", name, check.Reason(), strings.Join(options, ", "))
		line, err := in.ReadString('\n')
		if err != nil {
			fmt.Println()
			return abortPull
		}
		switch strings.ToLower(strings.TrimSpace(line)) {
		case "s":
			if !canSwitch {
				continue
			}
			if err := exec.SwitchBranch(check); err != nil {
				fmt.Printf("Failed to switch project `%s` to `%s`\n", name, branch)
				continue
			}
			return pullProject
		case "u":
			if !canUpdate {
				continue
			}
			if err := dao.SetProjectBranch(config.Path, name, current); err != nil {
				fmt.Printf("error: %v\n", err)
				continue
			}
			fmt.Printf("Set the branch of project `%s` to `%s` in %s\n", name, current, config.Path)
			return pullProject
		case "k":
			return skipProject
		case "a":
			return abortPull
		}
	}
}
