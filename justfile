# Test entry points; every recipe runs through scripts/test-run, which applies the host test budget.
set positional-arguments
set windows-shell := ["bash", "-ec"]

run := "scripts/test-run"

# Packages whose tests test-fast runs on every call; it serves all others from the Go test cache.
export FRESH_PKGS := ". ./internal/cli ./internal/membudget ./internal/provider ./internal/selfupdate ./internal/vaultproc ./internal/web ./scripts"

# Downloads the Go modules; the only recipe that needs the network.
deps:
    @go mod download

# Formatting, size limits, vet and the tests of the given packages; stops at the first failure. Without
# arguments all packages except the root package, whose e2e tests run in CI only.
test-fast *args:
    @{{run}} scripts/test-stage fast "$@"

# Formatting, size limits, vet and all tests of the given packages, default all.
test *args:
    @{{run}} scripts/test-stage full "$@"

# Runs the test functions that differ from a base (commit or branch) several times each; CI only, see
# scripts/test-repeat.
test-repeat base count="5":
    @{{run}} scripts/test-repeat "$@"
