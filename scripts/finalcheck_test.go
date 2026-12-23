package scripts

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// TestFinalCheckCoverage checks that the ubuntu parts of the final check together run every package once.
func TestFinalCheckCoverage(t *testing.T) {
	checkPartsCoverage(t, "../.github/workflows/final-check.yml")
}

// TestPRCheckCoverage checks the same for the parts of the pull request checks.
func TestPRCheckCoverage(t *testing.T) { checkPartsCoverage(t, "../.github/workflows/ci.yml") }

func checkPartsCoverage(t *testing.T, file string) {
	workflow, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var wf struct {
		Jobs struct {
			Part struct {
				Strategy struct {
					Matrix struct {
						Include []map[string]string `yaml:"include"`
					} `yaml:"matrix"`
				} `yaml:"strategy"`
			} `yaml:"part"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(workflow, &wf); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "list", "./...")
	cmd.Dir = ".."
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	all := strings.Fields(string(out))
	module := all[0] // the root package comes first and carries the module path

	runs := map[string]string{}
	for _, part := range wf.Jobs.Part.Strategy.Matrix.Include {
		if part["os"] != "" && part["os"] != "ubuntu-latest" || part["packages"] == "" ||
			part["race"] != "" { // runs packages of the other parts a second time
			continue
		}
		for _, pkg := range matchArgs(module, all, strings.Fields(part["packages"])) {
			if prev, dup := runs[pkg]; dup {
				t.Errorf("%s runs in part %s and in part %s", pkg, prev, part["part"])
			}
			runs[pkg] = part["part"]
		}
	}
	for _, pkg := range all {
		if runs[pkg] == "" {
			t.Errorf("%s is in no ubuntu part of %s", pkg, file)
		}
	}
}

// matchArgs resolves package arguments of "just test": patterns add packages, a leading minus removes them.
func matchArgs(module string, all, args []string) []string {
	var inc, exc []string
	for _, a := range args {
		if p, ok := strings.CutPrefix(a, "-"); ok {
			exc = append(exc, p)
		} else {
			inc = append(inc, a)
		}
	}
	var res []string
	for _, pkg := range all {
		if slices.ContainsFunc(inc, func(p string) bool { return matches(module, p, pkg) }) &&
			!slices.ContainsFunc(exc, func(p string) bool { return matches(module, p, pkg) }) {
			res = append(res, pkg)
		}
	}
	return res
}

// matches reports whether the package pattern ".", "./dir" or "./dir/..." names pkg.
func matches(module, pattern, pkg string) bool {
	full := module + strings.TrimPrefix(pattern, ".")
	if dir, ok := strings.CutSuffix(full, "/..."); ok {
		return pkg == dir || strings.HasPrefix(pkg, dir+"/")
	}
	return pkg == full
}
