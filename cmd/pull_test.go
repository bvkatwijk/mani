package cmd

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alajmo/mani/core/dao"
	"github.com/alajmo/mani/core/exec"
)

func TestResolveBranch(t *testing.T) {
	tests := []struct {
		name    string
		check   exec.BranchCheck
		input   string
		want    branchResolution
		wantCfg string // the config after, "" for unchanged
	}{
		{
			name:  "skip after a key that is not an option",
			check: exec.BranchCheck{Project: dao.Project{Name: "a", Branch: "main"}, IsClone: true, Current: "feature"},
			input: "xk",
			want:  skipProject,
		},
		{
			name:  "abort",
			check: exec.BranchCheck{Project: dao.Project{Name: "a", Branch: "main"}, IsClone: true, Current: "feature"},
			input: "a",
			want:  abortPull,
		},
		{
			name:  "abort on Ctrl-C",
			check: exec.BranchCheck{Project: dao.Project{Name: "a", Branch: "main"}, IsClone: true, Current: "feature"},
			input: "\x03",
			want:  abortPull,
		},
		{
			name:  "abort when the input ends",
			check: exec.BranchCheck{Project: dao.Project{Name: "a", Branch: "main"}, IsClone: true, Current: "feature"},
			input: "",
			want:  abortPull,
		},
		{
			name:  "no switch nor update for a directory that is not a clone",
			check: exec.BranchCheck{Project: dao.Project{Name: "a", Branch: "main"}, Path: "/nowhere"},
			input: "suk",
			want:  skipProject,
		},
		{
			name:    "update the config to the branch the project is on",
			check:   exec.BranchCheck{Project: dao.Project{Name: "a", Branch: "main"}, IsClone: true, Current: "feature"},
			input:   "u",
			want:    pullProject,
			wantCfg: "projects:\n  a:\n    branch: feature\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "mani.yaml")
			before := "projects:\n  a:\n    branch: main\n"
			if err := os.WriteFile(path, []byte(before), 0o644); err != nil {
				t.Fatal(err)
			}

			got := resolveBranch(&dao.Config{Path: path}, tt.check, bufio.NewReader(strings.NewReader(tt.input)).ReadByte)
			if got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}

			cfg, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			want := tt.wantCfg
			if want == "" {
				want = before
			}
			if string(cfg) != want {
				t.Errorf("config:\n%q\nwant:\n%q", cfg, want)
			}
		})
	}
}
