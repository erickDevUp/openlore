# OpenLore — Brand Kit

**Official version:** light only — use the light assets (`hero-light`, `avatar-light`, `favicon`, `lockup-horizontal-light`, `lockup-stacked-light`). The dark variants stay in this kit as unused alternates, kept for later.

**Mascot:** Aro — the Estratos ring, peeking.
An open amber ring: the thick band is the "O" of OpenLore, slightly open on the left where a thin strand closes the gap; a friendly ink face peeks from the center hole, two little ink hands grip the inner bottom edge, and an ink seed sits on top. One character, one mark.

## Palette

| Token | Hex | Use |
| --- | --- | --- |
| Amber | `#C67C1E` | Ring, primary mark, accents |
| Ink | `#1C1610` | Face, hands, seed, body text on paper |
| Paper | `#F6F0E4` | Backgrounds, cream in the face hole |
| Dark BG | `#17130E` | Dark surfaces |
| Amber ON dark | `#E7A543` | Ring and accents on dark |
| Soft | `#8C7B63` | Secondary text, dividers (not needed in the mark) |

Never introduce a fourth hue in the mark. Amber is the only accent, ink is the only dark.

## Typography

- **Wordmark:** Space Grotesk 600, lowercase `openlore`, tracking `-0.045em`.
- **UI / body:** Inter (400/500/600).
- **Code / CLI:** JetBrains Mono (400/500).

## Assets

| File | Description |
| --- | --- |
| `openlore-aro-hero-master-1600.png` | Flat 1600×1600 master on paper (exact palette) |
| `openlore-aro-hero-light-1024.png` | Hero on paper, 1024×1024 |
| `openlore-aro-hero-dark-1024.png` | Hero on dark, 1024×1024 |
| `openlore-aro-hero-transparent.png` | 1600×1600, transparent background |
| `openlore-aro-hero-transparent-dark.png` | 1600×1600, transparent, cream ring for dark surfaces |
| `openlore-aro-mono-ink.png` | Single-color ink, transparent |
| `openlore-aro-mono-cream.png` | Single-color cream, transparent |
| `openlore-aro-avatar-light-1024.png` / `-512.png` | GitHub/social avatar, circular-safe crop |
| `openlore-aro-avatar-dark-1024.png` | Avatar for dark surfaces |
| `apple-touch-icon-180.png` | Touch icon |
| `openlore-aro-icon-256.png` | App / large icon |
| `favicon-16/32/48/64.png`, `favicon.ico` | Favicons |
| `openlore-aro-lockup-horizontal-light.png` | Mascot + wordmark, light |
| `openlore-aro-lockup-horizontal-dark.png` | Mascot + wordmark, dark |
| `openlore-aro-lockup-stacked-light.png` | Vertical lockup |

## Usage rules

- Place Aro on Paper `#F6F0E4` or Dark BG `#17130E`. Never on photos or loud colors.
- Do not recolor, stretch, rotate or split the character: the face stays in the hole, the hands grip the inner bottom edge, the seed stays on top, the opening stays on the left.
- Minimum size: 24 px tall for the full character; icons use the face-centered crop.
- Avatars are cropped circular-safe; keep the supplied square files as-is.
- Keep at least one ring-width of clear space around the lockup.

## Motion

- Idle: slow sway — `rotate(-2.2deg) ↔ rotate(2.2deg)`, `4.4s` ease-in-out, infinite.
- Hover/focus: a short hop, `0.7s`.
- Don't spin, flash or bounce fast. Respect `prefers-reduced-motion: reduce` (disable motion).

```css
@keyframes rock { 0%, 100% { transform: rotate(-2.2deg); } 50% { transform: rotate(2.2deg); } }
@keyframes hop  { 0%, 100% { transform: translateY(0); } 30% { transform: translateY(-9px) rotate(-3deg); } }
@media (prefers-reduced-motion: reduce) { .openlore-mascot { animation: none !important; } }
```
