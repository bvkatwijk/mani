package dao

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSetProjectBranch(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "replace a branch, keeping a comment after it",
			input: "projects:\n  a:\n    branch: main  # mine\n    url: u\n",
			want:  "projects:\n  a:\n    branch: feature  # mine\n    url: u\n",
		},
		{
			name:  "replace a quoted branch",
			input: "projects:\n  a:\n    branch: 'main'\n",
			want:  "projects:\n  a:\n    branch: feature\n",
		},
		{
			name:  "add a branch to a project without one",
			input: "projects:\n  a:\n    url: u\n",
			want:  "projects:\n  a:\n    url: u\n    branch: feature\n",
		},
		{
			name:  "add a branch to a project without fields",
			input: "projects:\n  a:\n  b:\n    url: u\n",
			want:  "projects:\n  a:\n    branch: feature\n  b:\n    url: u\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "mani.yaml")
			if err := os.WriteFile(path, []byte(tt.input), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := SetProjectBranch(path, "a", "feature"); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.want {
				t.Errorf("got:\n%q\nwant:\n%q", got, tt.want)
			}
		})
	}
}
