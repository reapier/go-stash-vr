# Config in Stash studio JSON, edited live from /config

The single source of truth for filters and `title_as_filename` remains the `vr-companion-config` studio's details JSON in Stash, preserving the Python app's format and unknown fields. The new `/config` page toggles filters, reorders them, and edits the title setting, saves immediately through the Stash GraphQL API, applies changes in memory only after the save succeeds, and creates the studio if missing.

## Consequences

- The old and new apps can read the same config during migration.
- A Stash outage makes `/config` saves fail visibly and leave memory unchanged.
