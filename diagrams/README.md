# Diagrams

Design diagrams for Sealed Referral, in two formats side by side:

- **`.svg`** — drop straight into the report, the paper, or slides. Vector,
  so it stays sharp at any zoom. Nothing to install.
- **`.excalidraw`** — the same scene, fully editable. Every element is a real
  shape you can move, recolour, and re-label.

## Opening the editable ones

| How | Steps |
|---|---|
| Browser | go to [excalidraw.com](https://excalidraw.com) and **drag the `.excalidraw` file onto the canvas** |
| VS Code | install the **Excalidraw** extension (`pomdtr.excalidraw-editor`), then just click the file |
| Obsidian | the Excalidraw plugin opens these natively |

The checked-in SVGs are rendered by `generate.py` in a clean flat style. If
you want Excalidraw's hand-drawn look instead, open the `.excalidraw` file at
excalidraw.com and use `File → Export image → SVG` — that export embeds the
Excalifont handwriting, which a plain SVG renderer cannot reproduce.

For Word, which handles SVG unevenly: `File → Export image → PNG` at 3× scale,
with *"Embed scene"* ticked so the PNG stays re-editable later.

## The five scenes

Each exists as both `<name>.svg` and `<name>.excalidraw`.

| Scene | What it shows | Use it for |
|---|---|---|
| `01-network` | Three orgs, one channel, three chaincodes, the orderer, and who holds which private data | System architecture chapter |
| `02-referral-flow` | The four-step path from student proof to the Dean's screen, what is on the wire, and what each party learns | Methodology / walkthrough |
| `03-ombudsman-gate` | Legitimate vs. attack path through `ResolveIdentity`, side by side, plus why key-level endorsement fails | **The core contribution.** Put this one in the paper |
| `04-zk-circuit` | Merkle tree, private witness vs. public inputs, the four constraints, and the five checks in chaincode | ZK design chapter |
| `05-state-model` | World-state key schema per namespace, both PDC configs, and a who-sees-what matrix | Data model / privacy analysis |
| `00-all` | All five stacked on one canvas | Poster, or reading the whole design at once |

If you only present one slide, present `03`.

## Regenerating

```
python3 generate.py .
```

Writes both the `.excalidraw` and the `.svg` for every scene in one pass.
No dependencies — stdlib only. Edit the scene functions in `generate.py`
(`scene_network`, `scene_flow`, `scene_gate`, `scene_zk`, `scene_state`) and
re-run. This is deliberately code rather than hand-drawn files: when the
endorsement policy or the key schema changes, the diagram changes with it
instead of quietly going stale.

**Regenerating overwrites hand edits.** If you tidy something up by hand in
Excalidraw, either fold the change back into `generate.py` or save the tweaked
version under a different filename.
