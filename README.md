# Gubber

Gubber backs up GitHub repositories visible to your token onto local disk. It starts a backup check when it launches and waits a day between checks by default.

Gubber compares remote Git refs with the latest saved bundle. It creates a full bundle when branches, tags, or other advertised refs change. Each successful bundle replaces the current copy under `T-0/<owner>/<repo>.bundle`. If a repository fails, Gubber continues with the others and checks the failed repository again on the next run.

Earlier versions rotate through the numbered backup directories. The latest saved bundle stays in `T-0` if the upstream repository is deleted or becomes inaccessible. Bundles contain Git refs and their reachable objects. GitHub release artifacts and Git LFS object contents are outside the backup.

## Installation

```bash
cp .example.env .env
nano .env # add your GitHub token and configure the backup interval and retention
docker compose --env-file .env up -d
```

## Licensing and Contribution

Unless otherwise stated, all contributions will be licensed under the [MIT license](./LICENSE).
