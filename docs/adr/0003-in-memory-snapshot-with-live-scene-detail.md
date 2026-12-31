# In-memory snapshot with live scene detail

Lists, filters, and their Stash metadata live in an in-memory snapshot refreshed on `REFRESH_MINUTES`; a failed refresh keeps the previous snapshot. Scene detail and DeoVR scene responses are fetched live from Stash (falling back to the snapshot) because their stream paths include API-key-bearing URLs that should be current.

## Consequences

- The service starts even when Stash is unreachable and serves friendly empty/stale states.
- The list and DeoVR list can be up to one refresh interval behind.
