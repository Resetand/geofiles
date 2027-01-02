# Working on geofiles

This repository publishes routing data for Xray and sing-box. A category name is a public interface. Renaming a file in [rules](rules) can break both an Xray selector and a remote SRS subscription. Check affected consumers before removing or renaming a category.

## Editing domain rules

Use one regular file per category, with a lowercase name and no extension. Both directories must exist. Keep comments in the rule files, since the loader treats every directory entry as a category.

- [rules/define](rules/define) adds a category absent from the source GeoSite DAT.
- [rules/extend](rules/extend) appends to a category present in that DAT. The original rules are included automatically.

If a build reports a name collision or a missing extension target, check the actual input DAT and the intended coverage. Moving a file between the two directories changes which domains it matches.

Write one rule per line. A `#` starts a comment. The [parser](internal/geosite/parse.go) supports a subset of [V2Fly syntax](https://github.com/v2fly/domain-list-community#structure-of-domains).

| Example | Matches or includes |
| --- | --- |
| `example.org` or `domain:example.org` | The domain and all its subdomains |
| `full:api.example.org` | Only this hostname |
| `keyword:example` | A substring of the hostname |
| `regexp:^api[0-9]+[.]example[.]org$` | A Go regular expression |
| `include:openai` | The complete category after local additions, independent of file order |

Use the narrowest rule that covers the service. Check other categories that include the one you change. Unknown targets, cycles and empty files fail the build. Local rules cannot assign attributes or filter includes by attribute. Preserve attributes from the source DAT.

## Where changes belong

- [Makefile](Makefile) owns input URLs and downloads. [main.go](main.go) owns CLI flags and defaults. The Go builder works from local files.
- [internal/category](internal/category) holds checks shared by local and imported data. [internal/geosite](internal/geosite) resolves includes and merges additions once. Preserve source order, rule types and attributes when deduplicating.
- [build.go](build.go) writes the resolved GeoSite DAT and passes that same result to [internal/srs](internal/srs). GeoIP DAT must stay byte-for-byte identical to its input. Keep service-specific domains in the rule files.
- [internal/srs](internal/srs) owns sing-box conversion and the binary format version. A base set includes tagged domains. Each attribute also gets a separate subset. When a name exists in both sources, the combined set matches a domain **or** an IP. Keep those as separate rules and test both paths.
- [build.go](build.go) stages output beside the destination, hashes artifacts and swaps directories with rollback on rename failure. Preserve the checks on paths, symlinks, existing contents and hashes. If output validation fails, inspect the unexpected files or use a fresh destination.

## Local verification

Use the Go version in [go.mod](go.mod). Run from the repository root. Keep downloaded inputs, generated output and local binaries out of Git.

```sh
make test
go vet ./...
```

For changes to rules or generated data, also build with real inputs. Run `make fetch` once with curl to populate `inputs/`. It replaces the local input pair. Reuse that pair for before/after comparisons.

```sh
make build
cmp inputs/geoip.dat dist/geoip.dat
```

To compare outputs, run the following command before and after the edit with different output directories. Compare the `files` maps in the two manifests and explain changes outside the intended categories. The `inputs` hashes should match.

```sh
out=$(mktemp -d)
go run . --geosite inputs/geosite.dat --geoip inputs/geoip.dat --rules rules --output "$out/dist"
echo "$out/dist/manifest.json"
```

For format or resolver changes, add small fixtures to the relevant package tests. Decode the generated data and check behavior. [build_test.go](build_test.go) covers end-to-end readback, repeatability, stale files and failure recovery. Use `go test -race ./...` for concurrency changes.

## Publishing

[GitHub Actions](.github/workflows/build.yml) controls triggers and publication from `main`. Pages serves the current contents of `dist/`. The legacy `build` branch is frozen for old URLs. Keep it out of the pipeline.

[scripts/release.sh](scripts/release.sh) compares the `files` map in `manifest.json` with the latest stable release. Unchanged artifacts skip the release, while Pages still deploys. A release tag identifies the run and attempt. Its display title can change independently.

Release the two DAT files and the manifest directly. Only the SRS files go into `sing-box.zip`. Preserve the `sing-box/` prefix so extracted paths match the manifest. Verify the archive entries and their hashes against the manifest, since ZIP metadata can vary between runs.

Check workflow edits with `actionlint` and script edits with `bash -n scripts/release.sh` and `shellcheck scripts/release.sh`. The script can publish to GitHub. Test it with a stub for `gh` on `PATH` and cover first, changed and unchanged releases. Never use a live release as a test.

Keep the [Russian README](README.md) focused on sources, downloads, client examples and migration. Use one shared category to illustrate both clients. Link to the manifest for the current inventory. Keep schedules, tool versions and source URLs in the files that control them.
