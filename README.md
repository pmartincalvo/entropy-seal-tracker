# Entropy Seal Tracker

## How to set up dev env

```
./scripts/prepare-env.sh
```

Installs:

| tool | version | where |
| --- | --- | --- |
| Go | latest 1.26.x | `/usr/local/go` |
| just | 1.58.0 | `~/.local/bin/just` |
| bats-core | v1.14.0 | `third_party/bats` (gitignored) |

Re-running it is a no-op once everything is at the pinned versions.

Set `GO_INSTALL_DIR` to a path you own if you would rather not give it sudo:

```
GO_INSTALL_DIR="$HOME/.local" ./scripts/prepare-env.sh
```

## Building

Run `just build`. Results will be in `bin/`.

## Testing

Run `just test`.