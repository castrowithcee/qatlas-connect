package cli

// Architecture guard against own copies of mechanics that the shared kit provides: the packages under
// internal/ that the kit replaced stay gone, and no package declares their characteristic names again. Only
// names that show a copy of the mechanics are listed; names that domain code may use for its own work are not.

import (
	"os"
	"path"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/castrowithcee/qatlas-kit/archtest"
)

const kitModule = "github.com/castrowithcee/qatlas-kit/"

// replacedPackages are the packages under internal/ that a package of the kit replaced as a whole.
var replacedPackages = map[string]string{
	"internal/filelock":            "filelock",
	"internal/fileretry":           "fileretry",
	"internal/i18n":                "i18n",
	"internal/output":              "output",
	"internal/projectpath":         "projectpath",
	"internal/redact":              "redact",
	"internal/provider/ratelimit":  "ratelimit",
	"internal/release/releasetest": "release/releasetest",
}

// kitMechanics lists, per kit package, names of functions and types that only its mechanics declare.
var kitMechanics = map[string][]string{
	"i18n": {"detectFromEnv"},
	"output": {"MarshalTOON", "encodeTOONDocument", "toonEncoder", "toonQuote", "toonNeedsQuote", "toonStringToken",
		"encodeCollectionTable", "encodeCollectionCompact", "encodeObjectCompact", "writeJSONObject"},
	"projectpath": {"mainWorktree", "isGitDir", "IsHomeRelative", "resolveFrom"},
	"redact":      {"Redactor", "jsonEscaped", "withQuoted"},
	"ratelimit":   {"BeyondDeadlineError", "HoldFor"},
	"release":     {"VerifyChecksums", "decodeArmor", "tarProgram", "zipProgram"},
	"selfupdate": {"replaceRunning", "removeLeftovers", "renameRetrying", "validateAssetURL", "releaseURLs",
		"extractPayload", "extractTar", "extractZip"},
	"configfile": {"rotateBackups", "writeBackup", "writeAndSync", "WriteNewPrivateFile"},
	"auditlog":   {"appendLines", "lastLine", "dayFiles", "applyRetention", "countMAC", "unsignedOf"},
	"vault": {"generateIdentity", "encryptKey", "decryptKey", "encryptToRecipient", "setPrivateACL", "mkdirPrivate",
		"ReadPassphrase", "openTTY"},
	"vaultproc": {"solveChallenge", "checkProof", "newChallenge", "StartSuccessorProcess"},
	"localipc":  {"peerCred", "peerPID", "VerifyProgram", "verifyServer", "createPipe", "pipeSecurity", "userRuntimeDir"},
	"tui":       {"paintCanvas", "builtinThemes", "builtinScheme", "fitFooter"},
}

func kitCopyRules() []archtest.Rule {
	var rules []archtest.Rule
	for dir, kit := range replacedPackages {
		rules = append(rules, archtest.Rule{
			Name:  "no package " + dir,
			Files: archtest.Files{Under: []string{"internal"}, Tests: archtest.WithTests},
			Check: forbidPackage(dir),
			Hint:  "use " + kitModule + kit,
		})
	}
	for kit, names := range kitMechanics {
		rules = append(rules, archtest.Rule{
			Name:  "no copy of " + kit,
			Files: archtest.Files{Under: []string{"internal"}},
			Check: archtest.ForbidDeclarations(names...),
			Hint:  "use " + kitModule + kit,
		})
	}
	return rules
}

// forbidPackage reports every file in dir or below it, so a package that nothing imports is found too.
func forbidPackage(dir string) archtest.Checker {
	return func(file *archtest.File) []archtest.Hit {
		if own := path.Dir(file.Path); own == dir || strings.HasPrefix(own, dir+"/") {
			return []archtest.Hit{{Node: file.Syntax.Name, Item: dir}}
		}
		return nil
	}
}

func TestArchitectureNoOwnCopiesOfKitMechanics(t *testing.T) {
	archtest.Check(t, os.DirFS(moduleRoot(t)), kitCopyRules(), nil)
}

func TestArchitectureKitCopyRulesDetectCopies(t *testing.T) {
	module := fstest.MapFS{
		"go.mod":                {Data: []byte("module example.com/m\n")},
		"internal/core/core.go": {Data: []byte("package core\n\nfunc Run() {}\n")},
	}
	find := func() []archtest.Finding {
		findings, err := archtest.Find(module, kitCopyRules()...)
		if err != nil {
			t.Fatal(err)
		}
		return findings
	}
	if findings := find(); len(findings) != 0 {
		t.Fatalf("clean module: findings = %v, want none", findings)
	}
	module["internal/redact/redact.go"] = &fstest.MapFile{Data: []byte("package redact\n")}
	module["internal/core/peer.go"] = &fstest.MapFile{Data: []byte("package core\n\nfunc peerCred() {}\n")}

	got := map[string]string{}
	for _, f := range find() {
		got[f.Item] = f.File + " " + f.Hint
	}
	want := map[string]string{
		"internal/redact": "internal/redact/redact.go use " + kitModule + "redact",
		"peerCred":        "internal/core/peer.go use " + kitModule + "localipc",
	}
	if len(got) != len(want) || got["internal/redact"] != want["internal/redact"] || got["peerCred"] != want["peerCred"] {
		t.Errorf("findings = %v, want %v", got, want)
	}
}
