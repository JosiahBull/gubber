# Gubber

Gubber backs up GitHub repositories visible to your token. It stores full Git bundles on local disk, retains older versions, and keeps the latest saved bundle if a repository disappears from GitHub.

Gubber creates `gubber.db` in `LOCATION` for backup settings and the inventory of current bundles. The inventory is rebuilt from `T-0` after each cycle, including any bundles for repositories that have since been deleted upstream. Git bundles stay on disk. An existing `repos.json` can be removed after upgrading because its event hashes are obsolete.

`LOCATION` selects the backup directory and `GITHUB_TOKEN` supplies the credential. Set `TEMP_LOCATION`, `INTERVAL` (seconds), or `BACKUPS` in the environment to update the settings in SQLite at startup. When omitted, Gubber uses the saved values, with first-run defaults of the system temporary directory, 86400 seconds, and 30 generations.

## Installation

```bash
nano .env #add your gh key, configure variables, see .example.env
docker-compose --env-file .env up -d
```

## Licensing and Contribution

Unless otherwise stated, all contributions will be licensed under the [MIT license](./LICENSE).
