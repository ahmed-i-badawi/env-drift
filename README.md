# env-drift

CLI that compares `.env.example` against `.env` files or Kubernetes `ConfigMap`/`Secret` YAML manifests to catch missing keys, empty required values, and undocumented extra keys. Written with the Go 1.24 standard library and zero external dependencies.

```text
$ env-drift --example .env.example --target .env
env-drift: comparing .env against .env.example (dotenv)

MISSING (1)
  - JWT_SECRET (defined at .env.example:3)

EMPTY (1)
  - DATABASE_URL (empty at .env:2, defined at .env.example:2)

EXTRA (1, warning)
  - LEGACY_WEBHOOK_SECRET (present at .env:3, not in .env.example)

Summary: 1 missing, 1 empty, 1 extra (drift detected)
```

## Checks

- Missing keys: keys present in `--example` that are missing from `--target` or `--k8s-manifest` (skipped when marked `# optional`).
- Empty required values: keys present in the target with an empty value (`KEY=`, `""`, `null`, or `~`) unless marked `# optional` in `--example` or listed in `--allow-empty`.
- Undocumented extra keys: keys present in the target that do not exist in `--example`. Reported as warnings by default, or failing errors when `--strict` is set.

Mark optional keys in `.env.example` with `# optional` either on the line above or inline:

```dotenv
# optional
SENTRY_DSN=

DEBUG=false # optional
```

## Install

With Go 1.24+:

```sh
go install github.com/ahmed-i-badawi/env-drift/cmd/env-drift@latest
```

From a local checkout:

```sh
make build
sudo install -m 0755 env-drift /usr/local/bin/env-drift
```

## Flags

| Flag | Default | Description |
| --- | --- | --- |
| `--example` | `.env.example` | Path to the reference dotenv file |
| `--target` | `.env` | Path to the target dotenv file |
| `--k8s-manifest` | `""` | Path to a Kubernetes `ConfigMap`/`Secret` YAML manifest |
| `--format` | `text` | Output format: `text`, `json`, or `github` |
| `--strict` | `false` | Exit 1 when undocumented extra keys exist |
| `--allow-empty` | `""` | Comma-separated key names allowed to have empty values |
| `--version` | `false` | Print version and exit |

Allow specific keys to remain empty without editing `.env.example`:

```sh
env-drift --example .env.example --target .env --allow-empty=DEBUG_TOKEN,OPTIONAL_WEBHOOK
```

## Kubernetes manifests

Use `--k8s-manifest` to compare `.env.example` against `data:` and `stringData:` keys in `ConfigMap` and `Secret` YAML documents (including multi-document manifests separated by `---`):

```sh
env-drift --example .env.example --k8s-manifest deploy/configmap.yaml --strict
```

Non-`ConfigMap`/`Secret` documents in the same file (such as `Deployment` or `Service`) are ignored.

## GitHub Actions

Use `--format=github` to emit workflow annotations directly on pull requests:

```yaml
- run: env-drift --example .env.example --target .env.production --format=github
```

Exit codes: `0` when no failing drift is found, `1` on drift, and `2` on invalid flags or file errors.

## Limitations

- `--k8s-manifest` reads `data:` and `stringData:` mappings directly and does not expand Helm templates or Kustomize overlays.
- Values stored as base64 in `Secret.data` are checked for presence and non-emptiness rather than decoded.

## License

MIT. See [LICENSE](LICENSE).
