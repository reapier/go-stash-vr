# Standalone service instead of a Stash plugin

DeoVR needs HTTP endpoints at `/deovr*`, but Stash plugins cannot register custom HTTP routes, host long-lived servers, or serve dynamic JSON at root paths; they only add tasks/hooks, static plugin assets, and React UI. The player HTTP service therefore lives as a standalone Go binary with its own ingress, while the old companion remains untouched.

## Considered Options

- Stash plugin task generating static DeoVR JSON under plugin assets; rejected because plugin assets are auth-protected, path-prefixed, not live, and not at `/deovr`.
- Thin Stash UI plugin plus standalone service; deferred as optional future polish.
