# Versioning and release guide

[Documentation index](README.md) · [Repository entry](../README.md)

The active root source is stable v1. Do not create a major-path migration or
publish a `/v2` module; releases use the canonical root module path.

The root module is the only public release. The peer harness and development
tools do not get tags. Use an immutable semantic version tag on a reviewed
`main` commit. The CI workflow checks pull requests and pushes to `main`.
It does not publish releases.

## Prepare a release

1. Compare the public API and wire behavior with the last published tag.
   Use a minor version for compatible additions. Keep the stable v1 path.
2. Collect the pending changes in a dated [changelog](../CHANGELOG.md) section.
   Leave one Unreleased section and update the comparison links.
3. Open a release preparation pull request. Confirm all applicable checks
   pass on its exact head before merging. After the squash merge, verify
   the source tree and wait for CI to pass on that exact `main` commit.

## Release rehearsal

Use a clean checkout of the candidate, the Go toolchain in
[`.go-version`](../.go-version) and the [contributor checks](../CONTRIBUTING.md).
Set `previous` to the last released tag and `version` to the proposed tag.

```sh
with_release_cache() (
  set -eu
  scratch=$(mktemp -d "${TMPDIR:-/tmp}/jsonrpc-release.XXXXXXXX")
  trap 'rm -rf -- "$scratch"' EXIT
  trap 'exit 1' HUP INT TERM
  export GOCACHE="$scratch/build" GOMODCACHE="$scratch/modules"
  export GOTMPDIR="$scratch/tmp" TMPDIR="$scratch/tmp"
  mkdir -p "$GOTMPDIR"
  export GOFLAGS="-modcacherw"
  "$@"
)

rehearse() {
  GOWORK=off go run ./cmd/semvercheck "$version"
  GOWORK=off go mod tidy -diff
  GOWORK=off go mod verify
  scripts/check.sh
  base=$(git rev-parse "$previous^{commit}")
  API_BASE="$base" scripts/check.sh api
}
with_release_cache rehearse
```

The test step includes the interoperability module against this checkout.
An API comparison checks signatures, not wire behavior. Exercise the
affected public contracts from an external module as well. A manual CI
run checks source only. It does not rehearse publication.

## Publish the verified source

Check that `origin/main` still names the reviewed commit and the proposed
tag and release do not exist. Set `commit` to that commit ID and `notes` to
the reviewed release notes file outside the source tree. Use the repository's
configured signing identity and trusted verification key.

```sh
git tag -s -a "$version" "$commit" -m "$version"
git verify-tag "$version"
git push origin "refs/tags/$version"
git ls-remote --tags origin "refs/tags/$version" "refs/tags/$version^{}"
```

Compare the remote tag object and peeled commit with the signed local
tag and reviewed commit. Stop on any mismatch. When both match, publish
the GitHub release and check its tag, notes and published state.

```sh
gh release create "$version" --verify-tag --title "$version" --notes-file "$notes"
gh release view "$version" --json tagName,isDraft,isPrerelease,publishedAt,url
```

Never move or reuse a published tag. Correct an already published version
with a new patch release.

## Clean consumer verification

Reuse the shell function from the rehearsal in the same shell.
Start outside the checkout in a fresh directory. Put a consumer test in
`consumer_test.go` that imports the
public package and exercises the changed behavior. Set `version` to the
exact tag. Use the public proxy without direct fallback, leave checksum
verification on and clear private-module exemptions.

```sh
verify_consumer() {
  export GOWORK=off GOPROXY=https://proxy.golang.org GOSUMDB=sum.golang.org
  export GOPRIVATE= GONOPROXY= GONOSUMDB=
  go mod init example.test/consumer
  go get "github.com/faustbrian/go-jsonrpc@$version"
  go mod verify
  go list -m -json github.com/faustbrian/go-jsonrpc
  go test -race -count=1 .
}
with_release_cache verify_consumer
```

Check that the selected version matches the tag and has a verified sum
and no replacement. Run the tests with a consumer that calls the released
APIs. A local workspace can prove source compatibility but cannot prove
that the published module is available.

Choose the next guide in the [documentation index](README.md)
or return to the [repository entry](../README.md) for installation and ownership.
