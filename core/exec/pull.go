package exec

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/alajmo/mani/core"
	"github.com/alajmo/mani/core/dao"
)

// PullRepos checks that every project is on its configured branch, and only
// then fast-forwards each of them, so that a mismatch leaves all projects as
// they were. A failed pull doesn't stop the others.
func PullRepos(config *dao.Config, projects []dao.Project) error {
	paths := make([]string, len(projects))
	reasons := map[string]string{}
	for i, project := range projects {
		path, err := core.GetAbsolutePath(config.Path, project.Path, project.Name)
		if err != nil {
			return err
		}
		paths[i] = path

		if reason := branchMismatch(project, path); reason != "" {
			reasons[project.Name] = reason
		}
	}
	if len(reasons) > 0 {
		return &core.ProjectsNotPullable{Reasons: reasons}
	}

	var failed []string
	for i, project := range projects {
		fmt.Printf("\nProject [%s]\n", project.Name)
		// ponytail: inherits mani's env, not the project's env; pass project.EnvList if a remote needs it.
		cmd := exec.Command("git", "pull", "--ff-only")
		cmd.Dir = paths[i]
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			failed = append(failed, project.Name)
		}
	}
	if len(failed) > 0 {
		return &core.ProjectsPullFailed{Names: failed}
	}
	return nil
}

// branchMismatch returns why the project at path is not on its configured
// branch, or "" when it is.
func branchMismatch(project dao.Project, path string) string {
	if project.Branch == "" {
		return "no branch is configured"
	}
	if !isClone(path) {
		return fmt.Sprintf("%s is not a git repository", path)
	}
	cmd := exec.Command("git", "symbolic-ref", "--short", "-q", "HEAD")
	cmd.Dir = path
	out, err := cmd.Output()
	if err != nil {
		return fmt.Sprintf("HEAD is detached, expected `%s`", project.Branch)
	}
	if current := strings.TrimSpace(string(out)); current != project.Branch {
		return fmt.Sprintf("on `%s`, expected `%s`", current, project.Branch)
	}
	return ""
}
