package cmd

import (
	"github.com/spf13/cobra"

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
Every project must be on the branch that is configured for it: if one is not,
none of the projects are pulled. Projects are pulled in parallel; as git can't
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

	core.CheckIfError(exec.PullRepos(config, projects, forks))
}
