package templates

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	texttemplate "text/template"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	taskruntime "github.com/wailsapp/task/v3"
	"github.com/wailsapp/task/v3/taskfile/ast"
)

func TestLegacyTaskfileAppVariablesPreserveEnvironmentAndCLIOverrides(t *testing.T) {
	appVariables := []string{
		"APP_TAGS",
		"APP_TAGS_LINUX",
		"APP_TAGS_DARWIN",
		"APP_TAGS_WINDOWS",
		"APP_TAGS_ANDROID",
		"APP_TAGS_IOS",
		"APP_TAGS_SERVER",
		"APP_LDFLAGS",
		"APP_CGO_ENABLED",
	}

	for _, variable := range appVariables {
		t.Setenv(variable, "environment-"+variable)
	}

	projectDir := t.TempDir()
	require.NoError(t, os.WriteFile(
		filepath.Join(projectDir, "Taskfile.yml"),
		[]byte(renderLegacyTaskfile(t)),
		0o644,
	))
	writeStubIncludedTaskfiles(t, projectDir)

	executor := taskruntime.Executor{
		Dir:                 projectDir,
		Offline:             true,
		DisableVersionCheck: true,
		Stdin:               strings.NewReader(""),
		Stdout:              io.Discard,
		Stderr:              io.Discard,
	}
	require.NoError(t, executor.Setup())

	resolved, err := executor.Compiler.GetTaskfileVariables()
	require.NoError(t, err)
	resolvedValues := resolved.ToCacheMap()
	for _, variable := range appVariables {
		assert.Equal(t, "environment-"+variable, resolvedValues[variable],
			"the generated root variable %s should self-default to its environment value", variable)
	}

	callVars := &ast.Vars{}
	callVars.Set("APP_TAGS", ast.Var{Value: "cli-tags"})
	callVars.Set("APP_CGO_ENABLED", ast.Var{Value: "0"})
	call := &ast.Call{Task: "build", Vars: callVars}
	taskDefinition, err := executor.GetTask(call)
	require.NoError(t, err)
	resolved, err = executor.Compiler.GetVariables(taskDefinition, call)
	require.NoError(t, err)
	resolvedValues = resolved.ToCacheMap()
	assert.Equal(t, "cli-tags", resolvedValues["APP_TAGS"])
	assert.Equal(t, "0", resolvedValues["APP_CGO_ENABLED"])
}

func TestLegacyTaskfileAppVariablesDefaultToEmpty(t *testing.T) {
	content := renderLegacyTaskfile(t)
	for _, variable := range []string{
		"APP_TAGS", "APP_TAGS_LINUX", "APP_TAGS_DARWIN", "APP_TAGS_WINDOWS",
		"APP_TAGS_ANDROID", "APP_TAGS_IOS", "APP_TAGS_SERVER", "APP_LDFLAGS", "APP_CGO_ENABLED",
	} {
		assert.Contains(t, content, variable+`: '{{.`+variable+` | default ""}}'`)
		assert.NotContains(t, content, variable+": ''")
	}
}

func renderLegacyTaskfile(t *testing.T) string {
	t.Helper()
	data, err := templates.ReadFile("_legacy/Taskfile.tmpl.yml")
	require.NoError(t, err)

	tmpl, err := texttemplate.New("Taskfile.tmpl.yml").Parse(string(data))
	require.NoError(t, err)

	var rendered bytes.Buffer
	require.NoError(t, tmpl.Execute(&rendered, map[string]any{
		"BinaryName": "test-app",
		"Opn":        "{{",
		"Cls":        "}}",
	}))
	return rendered.String()
}

func writeStubIncludedTaskfiles(t *testing.T, projectDir string) {
	t.Helper()
	const stub = `version: '3'

tasks:
  build:
    cmds:
      - echo build
  package:
    cmds:
      - echo package
  run:
    cmds:
      - echo run
`
	for _, relativePath := range []string{
		"build/Taskfile.yml",
		"build/windows/Taskfile.yml",
		"build/darwin/Taskfile.yml",
		"build/linux/Taskfile.yml",
		"build/ios/Taskfile.yml",
		"build/android/Taskfile.yml",
	} {
		path := filepath.Join(projectDir, relativePath)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(stub), 0o644))
	}
}
