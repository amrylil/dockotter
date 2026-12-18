# DockPilot Brand Guidelines — Compass Helm

## 1. Brand Concept
**Compass Helm** pairs a bold 270-degree harbour ring and central helm hub (`#0F172A`) with an independent northeast pilot beacon (`#0B57D0` on light surfaces, `#3B82F6` on dark surfaces). It conveys orchestrated container berthing, directional CI/CD control, and outbound multi-node routing without relying on generic container boxes or cloud clichés.

## 2. Official Colour Palette
| Role | Hex | Usage |
| --- | --- | --- |
| **Harbour Ink** | `#0F172A` | Primary mark body (light surfaces), admin sidebar, app-icon tile |
| **Pilot Cobalt** | `#0B57D0` | Beacon accent on light backgrounds, primary interactive CTAs |
| **Signal Blue** | `#3B82F6` | Beacon accent on `#0F172A` dark surfaces and sidebar active indicators |
| **Stone Canvas** | `#F4F6F8` | Primary dashboard workspace background |
| **Pure White** | `#FFFFFF` | Reversed mark body (`dockpilot-symbol-dark.svg`) |

## 3. Master Files & Variants
- Light colour master: `design/brand/dockpilot-symbol-color.svg`
- Dark / reversed master (thinned by 2 units for optical balance): `design/brand/dockpilot-symbol-dark.svg`
- Small-size optical cut (`16–32 px`): `design/brand/dockpilot-symbol-small.svg`
- Exported variants (`design/brand/variants/`): `dockpilot-black.svg`, `dockpilot-white.svg`, `dockpilot-mono-0b57d0.svg`, `dockpilot-square.svg`, `dockpilot-favicon.svg`, `dockpilot-app-icon.svg`
- Interactive test sheet: `design/brand/brand-preview.html`

## 4. Clear Space, Scale & Misuse Rules
- **Clear space:** Maintain at least `0.25×` of the mark width on all four sides (minimum `24` units on a `256×256` canvas).
- **Minimum size:** `16 × 16 px` for digital favicons (use `dockpilot-symbol-small.svg` or `web/public/favicon.svg`); `20 × 20 px` for standard UI lockups.
- **Typography pairing:** `Plus Jakarta Sans` Bold (`-0.03em` tracking) for the `DockPilot` wordmark; `JetBrains Mono` for CLI, logs, and telemetry values.
- **Do not:** Rotate the mark (the northeast beacon must stay in the upper-right quadrant), add drop shadows/gradients, stretch aspect ratio, or place the light `#0F172A` master directly onto `#0F172A` backgrounds.

## 5. Raster Export Note
Vector masters and delivery SVGs were audited (`100/100`) via `svg_audit.py`. Raster PNG/`favicon.ico` exports require installing a local renderer (`cairosvg`, `rsvg-convert`, or Chromium) and running `export_variants.py ... --web-icons --png 512 1024`.
