package integration

import (
	"fmt"
	"testing"
)

// gitRepos makes a bare remote, and the clones a and b of it, that have
// fallen one commit behind. The dates and names are fixed, so the hashes in
// the output of git are the same in each run. The mock git doesn't clone, so
// /usr/bin/git does.
const gitRepos = `
export GIT_AUTHOR_NAME=test GIT_AUTHOR_EMAIL=test@test GIT_COMMITTER_NAME=test GIT_COMMITTER_EMAIL=test@test;
export GIT_AUTHOR_DATE='2026-01-01T00:00:00Z' GIT_COMMITTER_DATE='2026-01-01T00:00:00Z';
/usr/bin/git init -q --bare -b main remote.git;
/usr/bin/git clone -q remote.git seed 2>/dev/null;
(cd seed && git commit -q --allow-empty -m init && git push -q origin main);
/usr/bin/git clone -q remote.git a;
/usr/bin/git clone -q remote.git b;
(cd seed && echo hi > f && git add f && git commit -q -m change && git push -q origin main);
printf 'projects:\n  a:\n    branch: main\n  b:\n    branch: main\n' > mani.yaml;
`

func TestPull(t *testing.T) {
	var cases = []TemplateTest{
		{
			TestName:   "Pull projects that are on their configured branch",
			InputFiles: []string{},
			TestCmd: gitRepos + `
			mani pull;
			status=$?;
			rm -rf remote.git seed a b mani.yaml;
			exit $status
			`,
			WantErr: false,
		},

		{
			// b is on another branch: a is not pulled either
			TestName:   "Pull no project when one is not on its configured branch",
			InputFiles: []string{},
			TestCmd: gitRepos + `
			(cd b && git checkout -q -b feature);
			mani pull;
			status=$?;
			git -C a log --oneline;
			rm -rf remote.git seed a b mani.yaml;
			exit $status
			`,
			WantErr: true,
		},
	}

	for i, tt := range cases {
		cases[i].Golden = fmt.Sprintf("pull/golden-%d", i)
		cases[i].Index = i
		t.Run(tt.TestName, func(t *testing.T) {
			Run(t, cases[i])
		})
	}
}
