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
// they were. Up to forks projects are pulled at once, and a failed pull doesn't
// stop the others.
func PullRepos(config *dao.Config, projects []dao.Project, forks uint32) error {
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

	// Each pull's output is buffered and printed in project order as soon as
	// it and the ones before it are done, so the output of projects doesn't
	// interleave.
	outputs := make([][]byte, len(projects))
	errs := make([]error, len(projects))
	done := make([]chan struct{}, len(projects))
	wg := core.NewSizedWaitGroup(forks)
	for i := range projects {
		done[i] = make(chan struct{})
		wg.Add()
		go func(i int) {
			defer wg.Done()
			defer close(done[i])
			// ponytail: inherits mani's env, not the project's env; pass project.EnvList if a remote needs it.
			cmd := exec.Command("git", "pull", "--ff-only")
			cmd.Dir = paths[i]
			if forks > 1 {
				// A credential prompt would wait unseen behind the buffered
				// output: fail instead.
				cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
			}
			outputs[i], errs[i] = cmd.CombinedOutput()
		}(i)
	}

	var failed []string
	for i, project := range projects {
		<-done[i]
		fmt.Printf("\nProject [%s]\n%s", project.Name, outputs[i])
		if errs[i] != nil {
			failed = append(failed, project.Name)
		}
	}
	wg.Wait()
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
