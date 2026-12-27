package conformance

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// This file is the repository-shape check for the CI workflow, beside
// TestDocsPathsExist (conformance/docs_paths_test.go) and the other
// repo-shape tests. It pins Epic 1128.1's decided design: the workflow
// finds its siblings in go.mod, uses no secret and no token, and has no
// step that cannot fail. The workflow itself first runs on GitHub after
// landing.

// ciPaths returns the workflow and sibling-clone script paths, the two CI
// surfaces checked here, relative to the repository root.
func ciPaths(t *testing.T) (workflow, script string) {
	t.Helper()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Dir(cwd)
	return filepath.Join(root, ".github", "workflows", "ci.yml"),
		filepath.Join(root, ".github", "clone-siblings.sh")
}

// stripYAMLComments removes whole-line YAML comments so the per-step
// searches see only workflow configuration, not explanatory prose.
func stripYAMLComments(s string) string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

// ciDoc is the workflow's top level: one job holding the steps.
type ciDoc struct {
	Jobs map[string]ciJob `yaml:"jobs"`
}

type ciJob struct {
	Steps []yaml.Node `yaml:"steps"`
}

// ciSteps returns the workflow's steps in order as yaml nodes.
func ciSteps(t *testing.T, raw []byte) []yaml.Node {
	t.Helper()
	var doc ciDoc
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("parse ci.yml: %v", err)
	}
	if len(doc.Jobs) != 1 {
		t.Fatalf("ci.yml: want exactly one job, got %d", len(doc.Jobs))
	}
	var steps []yaml.Node
	for _, job := range doc.Jobs {
		steps = job.Steps
	}
	if len(steps) == 0 {
		t.Fatal("ci.yml: job has no steps")
	}
	return steps
}

// stepText renders one step node back to YAML text, so a per-step search
// (|| true, continue-on-error, token) sees the whole step.
func stepText(t *testing.T, step yaml.Node) string {
	t.Helper()
	var b strings.Builder
	enc := yaml.NewEncoder(&b)
	if err := enc.Encode(step); err != nil {
		t.Fatalf("encode step: %v", err)
	}
	enc.Close()
	return b.String()
}

// TestCIClonesSiblingsFromGoMod pins the CI workflow's shape: it calls
// .github/clone-siblings.sh before the first Go step, neither the workflow
// nor the script contains `secrets.` or `token:`, no sibling repository
// name is written in the workflow (go.mod is the only source of truth),
// and no step swallows a failure with `|| true` or `continue-on-error`.
func TestCIClonesSiblingsFromGoMod(t *testing.T) {
	t.Parallel()
	workflowPath, scriptPath := ciPaths(t)
	raw, err := os.ReadFile(workflowPath)
	if err != nil {
		t.Fatal(err)
	}
	scriptRaw, err := os.ReadFile(scriptPath)
	if err != nil {
		t.Fatal(err)
	}
	wf := string(raw)
	script := string(scriptRaw)

	// The workflow calls the script before the first Go step, and every
	// Go step runs in the garnish checkout directory.
	steps := ciSteps(t, raw)
	var cloneIdx, firstGoIdx = -1, -1
	for i, step := range steps {
		text := stripYAMLComments(stepText(t, step))
		if cloneIdx < 0 && strings.Contains(text, "clone-siblings.sh") {
			cloneIdx = i
		}
		if firstGoIdx < 0 && (strings.Contains(text, "go build") || strings.Contains(text, "go vet") ||
			strings.Contains(text, "go test") || strings.Contains(text, "setup-go")) {
			firstGoIdx = i
		}
		if strings.Contains(text, "working-directory:") && !strings.Contains(text, "garnish") {
			t.Errorf("step %d: working-directory does not point at garnish:\n%s", i, text)
		}
	}
	if cloneIdx < 0 {
		t.Error("ci.yml never calls clone-siblings.sh")
	}
	if firstGoIdx < 0 {
		t.Error("ci.yml has no Go step")
	}
	if cloneIdx >= 0 && firstGoIdx >= 0 && cloneIdx > firstGoIdx {
		t.Errorf("ci.yml calls clone-siblings.sh at step %d, after the first Go step %d", cloneIdx, firstGoIdx)
	}

	// No secret, no token: the siblings are public.
	for name, text := range map[string]string{"ci.yml": wf, "clone-siblings.sh": script} {
		if strings.Contains(text, "secrets.") {
			t.Errorf("%s contains `secrets.` — the workflow uses no secret", name)
		}
		if strings.Contains(text, "token:") {
			t.Errorf("%s contains `token:` — the workflow uses no token", name)
		}
	}

	// No sibling name is written in the workflow: go.mod is the only
	// source of truth. Comments are explanatory prose, so the check reads
	// the workflow with its comments stripped. The clone URL template in
	// the script names $GITHUB_REPOSITORY_OWNER/<name>, never a repo.
	wfNoComments := stripYAMLComments(wf)
	for _, sib := range []string{"glimmer", "ariadne", "omni"} {
		if strings.Contains(wfNoComments, sib) {
			t.Errorf("ci.yml names sibling %q — the siblings come from go.mod, not a list", sib)
		}
	}

	// No step may swallow a failure.
	for i, step := range steps {
		text := stepText(t, step)
		if strings.Contains(text, "|| true") {
			t.Errorf("step %d contains `|| true` — every step must be able to fail", i)
		}
		if strings.Contains(text, "continue-on-error") {
			t.Errorf("step %d contains continue-on-error — every step must be able to fail", i)
		}
	}

	// The script clones from the go.mod replace lines with no credentials.
	if !strings.Contains(script, "go mod edit -json") {
		t.Error("clone-siblings.sh does not read `go mod edit -json`")
	}
	if !strings.Contains(script, `jq`) {
		t.Error("clone-siblings.sh does not parse the JSON with jq")
	}
	if !strings.Contains(script, "github.com/$GITHUB_REPOSITORY_OWNER/") {
		t.Error("clone-siblings.sh does not clone from https://github.com/$GITHUB_REPOSITORY_OWNER/<name>")
	}
	for _, cred := range []string{"GITHUB_TOKEN", "ghp_", "oauth2:", "x-access-token", "-c http.extraHeader"} {
		if strings.Contains(script, cred) {
			t.Errorf("clone-siblings.sh mentions %q — the clone must be credential-free", cred)
		}
	}

	// The script itself is exercised here: garnish's go.mod copied into an
	// empty temp directory's garnish/, with the owner set, must produce
	// glimmer, ariadne and omni beside it.
	if testing.Short() {
		t.Skip("clone test: network clone of the public siblings; -short tier skips it")
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Dir(cwd)
	tmp := t.TempDir()
	garnishDir := filepath.Join(tmp, "garnish")
	if err := os.MkdirAll(garnishDir, 0o755); err != nil {
		t.Fatal(err)
	}
	mod, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(garnishDir, "go.mod"), mod, 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", scriptPath, garnishDir)
	cmd.Env = append(os.Environ(), "GITHUB_REPOSITORY_OWNER=Codega-dev")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("clone-siblings.sh %s: %v\n%s", garnishDir, err, out)
	}
	for _, sib := range []string{"glimmer", "ariadne", "omni"} {
		if st, err := os.Stat(filepath.Join(tmp, sib)); err != nil || !st.IsDir() {
			t.Errorf("sibling %s missing beside the module after the script ran", sib)
		}
	}
}

// ciWorkflowYAMLPatterns are the workflow-level checks that do not need a
// YAML library: the triggers and the deleted codegen workflow.
var ciTriggerPattern = regexp.MustCompile(`(?m)^\s*-\s*master\s*$`)

func TestCIWorkflowShape(t *testing.T) {
	t.Parallel()
	workflowPath, _ := ciPaths(t)
	raw, err := os.ReadFile(workflowPath)
	if err != nil {
		t.Fatal(err)
	}
	if ciTriggerPattern.Match(raw) {
		t.Error("ci.yml triggers on master — the triggers are main only")
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(cwd), ".github", "workflows", "codegen-ci.yml")); err == nil {
		t.Error(".github/workflows/codegen-ci.yml still exists — it targets codegen/, which does not exist")
	}
}

// TestCILFSDataIsReal runs the workflow's LFS pointer check in a temporary
// git repository: a committed pointer under testdata must make the step exit
// non-zero, while real binary content must pass.
func TestCILFSDataIsReal(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash not on PATH")
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	workflowPath, _ := ciPaths(t)
	raw, err := os.ReadFile(workflowPath)
	if err != nil {
		t.Fatal(err)
	}
	const stepName = "Check LFS testdata is real, not pointer files"
	var script string
	for _, step := range ciSteps(t, raw) {
		var s struct {
			Name string `yaml:"name"`
			Run  string `yaml:"run"`
		}
		if err := step.Decode(&s); err != nil {
			t.Fatalf("decode step: %v", err)
		}
		if s.Name == stepName {
			script = s.Run
			break
		}
	}
	if script == "" {
		t.Fatalf("ci.yml has no step named %q", stepName)
	}

	pointer := "version https://git-lfs.github.com/spec/v1\noid sha256:" +
		strings.Repeat("a", 64) + "\nsize 123\n"
	realPNG := string([]byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a})
	cases := []struct {
		name    string
		path    string
		content string
		fails   bool
	}{
		{"pointer png", "testdata/x.png", pointer, true},
		{"real png", "testdata/x.png", realPNG, false},
		{"pointer other extension", "testdata/x.bin", pointer, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			repo := t.TempDir()
			file := filepath.Join(repo, filepath.FromSlash(tc.path))
			if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, []byte(tc.content), 0o644); err != nil {
				t.Fatal(err)
			}
			for _, args := range [][]string{
				{"init", "-q"},
				{"add", "--", tc.path},
				{"-c", "user.name=test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "add fixture"},
			} {
				cmd := exec.Command("git", args...)
				cmd.Dir = repo
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
				}
			}
			cmd := exec.Command("bash", "-eo", "pipefail", "-c", script)
			cmd.Dir = repo
			out, err := cmd.CombinedOutput()
			if tc.fails {
				if err == nil {
					t.Fatalf("check passed with a pointer at %s; want non-zero exit\n%s", tc.path, out)
				}
				if !strings.Contains(string(out), "::error file="+tc.path+"::") {
					t.Errorf("check failed without a ::error annotation for %s:\n%s", tc.path, out)
				}
			} else if err != nil {
				t.Fatalf("check failed with real content at %s: %v\n%s", tc.path, err, out)
			}
		})
	}
}
