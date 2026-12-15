# Gubber

Gubber backs up GitHub repositories visible to your token. It keeps one full Git bundle per repository in `LOCATION/bundles`. It replaces that bundle after a successful update and keeps the last saved copy if the repository disappears from GitHub. Use filesystem snapshots of `LOCATION/bundles` for older versions. Existing `T-1`, `T-2`, and other history directories stay on disk.

Gubber creates `gubber.db` in `LOCATION` for backup settings and the inventory of current bundles. The inventory is rebuilt from `bundles` after each cycle, including any bundles for repositories that have since been deleted upstream. Git bundles stay on disk. An existing `repos.json` can be removed after upgrading because its event hashes are obsolete.

`LOCATION` selects the backup directory and `GITHUB_TOKEN` supplies the credential. Set `TEMP_LOCATION` or `INTERVAL` (seconds) in the environment to update the settings in SQLite at startup. When omitted, Gubber uses the saved values, with first-run defaults of the system temporary directory and 86400 seconds.

When upgrading a generation-based installation, stop Gubber and rename `LOCATION/T-0` to `LOCATION/bundles` to carry forward the latest backups, including those for deleted repositories. Move the old `gubber.db` aside and set any custom interval or staging directory in the environment for the next start. Gubber creates a fresh database and inventories the bundles.

## Repository filters

Set `INCLUDE_REPOS` and `EXCLUDE_REPOS` to comma-separated globs. Patterns with a slash match the full GitHub `owner/repo` name. Patterns without a slash match repository names across owners. Matching is case-insensitive.

```dotenv
INCLUDE_REPOS="my-account/*,my-org/tool-*"
EXCLUDE_REPOS="my-org/tool-sandbox,archive-*"
```

An empty inclusion list allows every repository visible to the token. Exclusions take precedence and existing bundles stay on disk when a repository is filtered out. Gubber saves the lists in SQLite. Set a variable to an empty string to clear its saved list, or omit it to reuse the saved list.

## Installation

```bash
nano .env #add your gh key, configure variables, see .example.env
docker-compose --env-file .env up -d
```

## Licensing and Contribution

Unless otherwise stated, all contributions will be licensed under the [MIT license](./LICENSE).

## Releases

Tag a commit on `main` with a stable version, for example `v0.1.0`, and push the tag. The release workflow runs the standard tests, lint and pre-commit checks, builds Linux amd64 and arm64 images, and publishes a GitHub release with generated notes.

GHCR publishes the combined image as `ghcr.io/josiahbull/gubber:0.1.0`, with rolling `0.1` and `latest` tags. Pin the full version in Compose for a reproducible deployment. The existing `main` image follows changes to the main branch.
