# No image cache; pass-through resource proxies

The disk image cache and server-side thumbnail resizing were removed. `/thumb/<id>` and `/image/<id>` stream Stash screenshots through the server so the API key stays out of page HTML, and return a 302 to a bundled placeholder on any miss; script and heatmap resources use the same pass-through pattern. No image bytes are stored in Go or on disk.

## Consequences

- Every image request costs one Stash fetch.
- Interactive heatmaps are shown as separate images instead of being composited onto thumbnails.
