# go-stash-vr

Vocabulary for the standalone DeoVR companion service for Stash.

## Language

**Scene**:
A Stash scene that belongs to the DeoVR library because it carries the `export_deovr` tag.
_Avoid_: video, item, clip

**Filter**:
A named, ordered view of scenes stored in the shared config; built-ins include Recent, VR, 2D, 5star, Random, Interactive, and Markers, and pinned filters follow Stash tags, studios, and performers.
_Avoid_: category, tab, playlist

**Snapshot**:
The in-memory copy of eligible scenes and Stash metadata used to answer list requests until the next refresh.
_Avoid_: cache, index

**Config**:
The shared JSON document in the `vr-companion-config` studio's details field that holds filters and `title_as_filename`.
_Avoid_: settings file, config page state

**DeoVR metadata endpoint**:
The HTTP URLs `/deovr`, `/deovr/<id>`, and `/deovr/<id>.json` that return the JSON DeoVR reads.
_Avoid_: DeoVR page, meta-store page

**Image proxy**:
The pass-through routes `/thumb/<id>` and `/image/<id>` that fetch a scene screenshot from Stash without storing it.
_Avoid_: image cache, thumbnail cache

**Stash web UI**:
The Stash user interface linked from the detail page for performers, studios, and tags.
_Avoid_: Stash app, upstream UI
