package exec

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/alajmo/mani/core"
	"github.com/alajmo/mani/core/dao"
)

// BranchCheck is the branch that a project is on, against the one that is
// configured for it.
type BranchCheck struct {
	Project dao.Project
	Path    string
	IsClone bool
	Current string // the checked out branch, "" for a detached HEAD
}

// OK reports whether the project is on its configured branch.
func (b BranchCheck) OK() bool {
	return b.IsClone && b.Project.Branch != "" && b.Current == b.Project.Branch
}

// Reason returns why the project is not on its configured branch.
func (b BranchCheck) Reason() string {
	switch {
	case !b.IsClone:
		return fmt.Sprintf("%s is not a git repository", b.Path)
	case b.Project.Branch == "":
		return "no branch is configured"
	case b.Current == "":
		return fmt.Sprintf("HEAD is detached, expected `%s`", b.Project.Branch)
	default:
		return fmt.Sprintf("on `%s`, expected `%s`", b.Current, b.Project.Branch)
	}
}

// CheckBranches returns the branch of each project.
func CheckBranches(config *dao.Config, projects []dao.Project) ([]BranchCheck, error) {
	checks := make([]BranchCheck, len(projects))
	for i, project := range projects {
		path, err := core.GetAbsolutePath(config.Path, project.Path, project.Name)
		if err != nil {
			return nil, err
		}
		checks[i] = BranchCheck{Project: project, Path: path, IsClone: isClone(path)}
		if checks[i].IsClone {
			cmd := exec.Command("git", "symbolic-ref", "--short", "-q", "HEAD")
			cmd.Dir = path
			// An error is a detached HEAD
			out, _ := cmd.Output()
			checks[i].Current = strings.TrimSpace(string(out))
		}
	}
	return checks, nil
}

// SwitchBranch checks out the configured branch of a project, with the output
// of git shown.
func SwitchBranch(check BranchCheck) error {
	cmd := exec.Command("git", "switch", check.Project.Branch)
	cmd.Dir = check.Path
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// PullProjects fast-forwards each project, up to forks at once. A failed pull
// doesn't stop the others.
func PullProjects(checks []BranchCheck, forks uint32) error {
	// Each pull's output is buffered and printed in project order as soon as
	// it and the ones before it are done, so the output of projects doesn't
	// interleave.
	outputs := make([][]byte, len(checks))
	errs := make([]error, len(checks))
	done := make([]chan struct{}, len(checks))
	wg := core.NewSizedWaitGroup(forks)
	for i := range checks {
		done[i] = make(chan struct{})
		wg.Add()
		go func(i int) {
			defer wg.Done()
			defer close(done[i])
			// ponytail: inherits mani's env, not the project's env; pass project.EnvList if a remote needs it.
			cmd := exec.Command("git", "pull", "--ff-only")
			cmd.Dir = checks[i].Path
			if forks > 1 {
				// A credential prompt would wait unseen behind the buffered
				// output: fail instead.
				cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
			}
			outputs[i], errs[i] = cmd.CombinedOutput()
		}(i)
	}

	var failed []string
	for i, check := range checks {
		<-done[i]
		fmt.Printf("\nProject [%s]\n%s", check.Project.Name, outputs[i])
		if errs[i] != nil {
			failed = append(failed, check.Project.Name)
		}
	}
	wg.Wait()

	if len(failed) > 0 {
		return &core.ProjectsPullFailed{Names: failed}
	}
	return nil
}
