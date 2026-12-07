package dao

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/alajmo/mani/core"
	"github.com/alajmo/mani/core/yamledit"
)

// SetProjectBranch sets the branch of the project name in the config at
// configPath, keeping the rest of the config as it is, comments and all.
func SetProjectBranch(configPath string, name string, branch string) error {
	configPath, raw, err := readConfigForEdit(configPath)
	if err != nil {
		return err
	}

	opened := openFlowProjects(raw)
	ydoc, err := yamledit.Parse(opened)
	if err != nil {
		return fmt.Errorf("parsing %s for editing: %w", configPath, err)
	}
	projects, err := editableProjects(ydoc, opened)
	if err != nil {
		return fmt.Errorf("%s: %w", configPath, err)
	}
	var root yaml.Node
	if err := yaml.Unmarshal(opened, &root); err != nil {
		return fmt.Errorf("parsing %s: %w", configPath, err)
	}

	var entry *yamledit.Entry
	if projects != nil {
		entry = projects.Entry(name)
	}
	node := findChild(findChild(documentNode(&root), "projects"), name)
	if entry == nil || node == nil {
		return &core.ProjectInImportedConfig{Name: name, Config: configPath}
	}

	_, fieldStep := indentSteps(ydoc, projects)
	if err := setBranch(projects.Indent()+fieldStep, entry, node, branch); err != nil {
		return fmt.Errorf("%s: project `%s`: %w", configPath, name, err)
	}

	old, err := decodeConfig(raw)
	if err != nil {
		return fmt.Errorf("%s: config is not valid YAML: %w", configPath, err)
	}
	oldProjects, _ := projectsOf(old)
	fields := map[string]any{}
	if m, ok := oldProjects[name].(map[string]any); ok {
		for k, v := range m {
			fields[k] = v
		}
	}
	fields["branch"] = branch

	edited := ydoc.Bytes()
	if err := verifyProjectEdit(raw, edited, nil, nil, map[string]any{name: fields}); err != nil {
		return fmt.Errorf("%s: %w", configPath, err)
	}
	return atomicWrite(configPath, edited)
}

// setBranch sets the branch of a project, entry in the editor and node as
// yaml.v3 reads it, whose fields are indented at fieldIndent.
func setBranch(fieldIndent int, entry *yamledit.Entry, node *yaml.Node, branch string) error {
	byHand := func(how string) error {
		return fmt.Errorf("%s, which can't be edited: edit its branch by hand", how)
	}

	switch {
	// `name:`, a project without fields
	case node.Kind == yaml.ScalarNode && node.Tag == "!!null" && node.Value == "":
		entry.EnsureMapping(fieldIndent).InsertEntryValue("branch", yamlQuote(branch))
		return nil
	case node.Kind != yaml.MappingNode:
		return byHand("it isn't a mapping of fields")
	case node.Style&yaml.FlowStyle != 0:
		return byHand("its fields are in a flow mapping ({...})")
	}

	var keys []string
	for i := 0; i+1 < len(node.Content); i += 2 {
		keys = append(keys, node.Content[i].Value)
	}
	if slices.Contains(keys, "<<") {
		return byHand("it has fields that are merged in (<<)")
	}
	fields := entry.EnsureMapping(fieldIndent)
	if !slices.Equal(fields.Keys(), keys) {
		return byHand("the layout of its fields is not supported")
	}

	branchNode := findChild(node, "branch")
	branchEntry := fields.Entry("branch")
	if branchNode == nil {
		fields.InsertEntryValue("branch", yamlQuote(branch))
		return nil
	}

	// The value is replaced on its line, and a comment after it is kept. A
	// git branch has no blanks, so the value ends at the first one.
	text := branchEntry.Text()
	line := strings.TrimRight(text, "\r\n")
	eol := text[len(line):]
	notOneLine := errors.New("its `branch` is not a value on the line of its key, which can't be edited: edit its branch by hand")
	if strings.Contains(line, "\n") || branchNode.Kind != yaml.ScalarNode || branchNode.Line != branchEntry.KeyLine() {
		return notOneLine
	}
	start := byteColumn(line, branchNode.Column)
	if start < 0 {
		return notOneLine
	}
	value, tail, _ := strings.Cut(line[start:], " ")
	if tail != "" {
		tail = " " + tail
	}
	if strings.Trim(value, `'"`) != branchNode.Value {
		return byHand("its `branch` is not a plain value")
	}
	branchEntry.SetText(line[:start] + yamlQuote(branch) + tail + eol)
	return nil
}
