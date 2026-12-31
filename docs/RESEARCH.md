# Karambol — research: rules, equipment, engine fit, assets

Research for a browser carom-billiards game ("karambol" in Indonesia) to be
built on the same Go physics engine that powers **Breakline**
(`github.com/wongpinter/billiards-physics`).

- Governing rules: **UMB** (Union Mondiale de Billard) World Rules for carom
  billiards — a copy is saved at [`UMB-world-rules.pdf`](UMB-world-rules.pdf).
- National body in Indonesia: **POBSI** (Persatuan Olahraga Biliar Seluruh
  Indonesia).
- Primary verification target: the engine's existing `carom-10ft` profile
  (`physics/profile.go`, `CaromProfile()`).

---

## 1. Naming and the Indonesian context

- In Indonesia **karambol** is the everyday word for carom billiards: a
  pocketless table with three large balls. It is played in halls ("meja
  karambol", "biliar karambol") and governed under POBSI, which follows UMB
  rules.
- The same word also names a different traditional game — the finger-flicked
  **carrom board** (papan karambol, 100×100 cm, with pocket holes). The game
  UI and docs must always say *karambol biliar* or *biliar karambol* so there
  is no ambiguity.
- Indonesian terminology observed in use (use in UI copy; English in
  parentheses where useful):

| Indonesia | English |
|---|---|
| karambol biliar / biliar karambol | carom billiards |
| meja karambol | carom table (pocketless) |
| bola pukul | cue ball (each player owns one) |
| bola putih / bola kuning | white / yellow cue ball |
| bola merah | red object ball |
| bantalan | cushion (rail) |
| bebas (straight rail, libre) | free game |
| satu bantalan | one-cushion |
| tiga bantalan | three-cushion |
| poin | point (a made carom = "cannon") |
| seri / inning | a player's turn at the table; a scoring run |

Note: web sources in Indonesian use *bantalan* ("meja biliar tiga bantalan");
"tiga banting" is not a standard spelling and should be avoided.

---

## 2. The game in one paragraph

Three balls on a pocketless table: each player has a cue ball (white for
one, yellow for the other) and **red** is a shared object ball. A turn
("inning") is one cue strike. A **carom** scores **1 point** when the cue
ball contacts **both** other balls, all balls come to rest, and no foul was
committed. The player keeps playing as long as they score. Miss or foul and
the opponent takes over with the balls where they lie (with the re-spot
exceptions below). First player to the match distance wins. Unlike pool, a
foul gives the opponent **no penalty points** — only the table position.

The three graded disciplines differ only in a cushion condition applied
**before the cue ball touches the second object ball**:

| Discipline | Condition |
|---|---|
| **Bebas** — straight rail / partie libre | none |
| **Satu bantalan** — one cushion | cue ball must contact ≥ 1 cushion |
| **Tiga bantalan** — three cushion | cue ball must contact ≥ 3 cushions (one or several, repeat contacts count) |

For three-cushion the contacts may occur **before or after** hitting the
first object ball; only the count before the **second** object ball matters.
The first object ball may be hit any number of times.

---

## 3. Equipment specifications (UMB World Rules, Art. 11–15, 23)

| Item | Specification | Tolerance |
|---|---|---|
| Playing surface (inside cushion faces) | **2.84 m × 1.42 m** (approx. 10 × 5 ft) | ± 5 mm |
| Cushion height at frontmost point | **37 mm** | ± 1 mm |
| Cushion frame width | 12.5 cm | ± 1 cm |
| Floor → top of rail frame | 75–80 cm | — |
| Slate | ≥ 45 mm, **heated** (electrical heater on for the whole competition) | — |
| Cloth | worsted wool, nap-free, UMB-approved colour; new for official play | — |
| Ball diameter | **61–61.5 mm** | — |
| Ball weight | **205–220 g**; heaviest − lightest ≤ 2 g | — |
| Balls | 3: white cue, yellow (or white-with-spots) cue, red object | — |
| Cue (typical, not in UMB rules) | 140–142 cm, 470–540 g, tip 11–12 mm | — |
| Lighting | ≥ 520 lux on cloth, source ≥ 1 m above; hall ≥ 50 lux | — |

Engine coordinates are centred on the table: the `carom-10ft` profile is
2.844 × 1.422 m, so half-length is `1.422 m` and half-width `0.711 m`.

### 3.1 Markings — five spots and the starting line (Art. 13, Paper A)

Five small cross marks (fine chalk/pencil/ink; sticker rings are forbidden):

```
             top cushion (+X)
  ┌──────────────────────────────────────┐
  │                                      │
  │                ✕  top spot           │   x = +0.712 (= +L/2 − 0.71 m)
  │                                      │
  │                ✕  centre spot        │   x =  0
  │                                      │
  │         ✕     ✕     ✕                │   x = −0.712 (= −L/2 + 0.71 m)
  │     start   bottom   start           │   starting spots: y = ±0.1825 m
  │                                      │
  └──────────────────────────────────────┘
            bottom cushion (−X)
```

- **Top and bottom spots**: on the long centre line, **71 cm from the
  respective short cushion**.
- **Centre spot**: table centre.
- **Two starting spots**: 18.25 cm either side of the bottom spot, on the
  **starting line** (the transverse line through the bottom spot, parallel to
  the short rails). UMB Art. 22/23 place the balls on this line at the draw
  and the start.
- Positions marked *verify against UMB Paper A* (the appendix figure is not
  machine-readable in the PDF; values are from secondary rules summaries).

Spot occupancy rules (Art. 27.3, used when re-spotting after contact or
ball-out): if a spot is occupied or hidden, use the corresponding free spot;
for three-cushion only the balls involved are re-spotted — red on the top
spot, the others in order.

### 3.2 Sights ("diamonds") on the rails

The frame carries indelible marks at **1/8 of the playing length** (Art. 11):
spacing = 0.3555 m.

- Long rail: **7 diamonds** per side (at 1/8 … 7/8 of the length).
- Short rail: **3 diamonds** per end (at 1/4, 1/2, 3/4 of the width, which is
  1/8-length spacing).
- Corners are sometimes also marked (the "9 + 5" counting including corners).
- These feed the **diamond system** — the standard 3-cushion aiming method
  (rail values numbered by diamond); a nice optional aiming overlay later.

---

## 4. Rules details worth encoding

### 4.1 Start of the match

1. **Cushion draw (lag)** decides who starts: both white balls are sent to
   the top cushion from the starting line; the ball stopping nearer the
   bottom cushion has the choice to begin (or to make the opponent begin).
   For the digital game: random or a simple lag mini-shot.
2. **Starting layout**: red on the **top spot**; the opponent's ball on the
   **bottom spot**; the starter's cue ball on either of the two **starting
   spots**.
3. The starter plays the white ball; **players keep their own ball for the
   whole match**.
4. The opening cannon **must hit the red ball first** (direct attack).

### 4.2 Valid carom, continue/miss

- A cannon (carom) counts **1 point** once all three balls are at rest, the
  discipline's condition is met, and no foul occurred (Art. 24).
- Valid cannon → the player continues (same player strikes again, same cue
  ball).
- Miss or foul → the player quits; the opponent plays from where the balls
  rest. The referee calls "missed" / the specific foul.

### 4.3 Fouls (Art. 41, condensed)

A foul ends the inning; no point for the shooter, **no penalty points** for
the opponent. The balls stay where they are, except:

- **Balls bounding out of the table** (fall out of the frame or touch the
  frame): re-spot. Bebas / cadre / one-cushion: all three back to the initial
  starting position. Three-cushion: only the ball(s) that went out are
  re-placed on the spots (Art. 27.3b).
- **Balls in contact** at the start of the turn (Art. 27): the incoming
  player may (a) have the contact balls re-placed on the spots (for
  three-cushion: red on top spot, etc.), (b) play the free ball or cushion
  first, or (c) play a **detached massé** without moving the ball in contact.
  The incoming player may not play directly into the cushion the cue ball is
  resting against.

Foul causes (call-outs to display):

- no cushion / one cushion / two cushions (discipline cushion condition not met)
- miss: cue ball hits neither object ball, or only one
- wrong ball (striking the opponent's cue ball)
- balls in motion (playing before all balls are at rest)
- touching a ball with cue/hand/object; shifting a ball
- pushed through (double contact; tip still on the cue ball when it reaches
  the second ball or a cushion)
- cue ball played directly into the cushion it is touching
- foot not on the floor; marking the cloth; not playing in time

The engine models strokes as cue-ball impulses and does not model jump shots,
so "balls out of the table" and "pushed through" are not reachable outcomes
in the simulation and can be treated as inapplicable, while "no cushion",
"miss", "wrong ball" and "in contact" are fully reachable.

### 4.4 Match format

- The match distance (points) is set by the competition. UMB World Cup group
  matches are typically **40 points** (some 30/35), knockout **50 points**;
  European/league play often 40–50. For the game: presets **10 / 20 / 30 / 40**
  points.
- UMB shot clock: **40 seconds** per shot with warning at 30 s; a number of
  time-outs per player depending on match distance (2 for shorter formats,
  4 for 40/50). A per-shot **45 s** clock (like Breakline's 45 s) or a
  configurable 40 s is a good digital equivalent.
- Break of 5 minutes at the middle point of the match is a tournament
  convention; not needed in a browser game.
- Equalizing innings: a trailing player who ties the score at the end of the
  last inning forces one more inning for both. Only relevant when a shot
  clock forces the end (the game ends on reaching the target otherwise).

### 4.5 Other disciplines (documented, not launch scope)

- **Balkline** (cadre): 47 cm or 71 cm zones drawn on the cloth; limited
  cannons inside a zone per inning (one or two stroke variants).
- **5 pins** (kegel), **artistic billiards**: out of scope.

---

## 5. Physics engine fit (`billiards-physics`)

The engine is already game-agnostic: `Profile` parameterises table, balls,
cloth, cushions, pockets and cue, and `Engine.Simulate(balls, shot)` returns a
complete deterministic result. `CaromProfile()` already exists.

### 5.1 Existing `carom-10ft` profile

| Parameter | Value | UMB / measured |
|---|---|---|
| Length × Width | 2.844 × 1.422 m | 2.84 × 1.42 m (±5 mm) ✔ |
| Ball radius / mass | 0.03075 m (Ø 61.5 mm) / 0.210 kg | 61–61.5 mm / 205–220 g ✔ |
| HasPockets | false | pocketless ✔ |
| MuSliding | 0.20 | worsted cloth ~0.20 ✔ |
| MuRolling | 0.010 | heated carom cloth ~0.008–0.012 (tune per "speed") |
| SpinDecay | 10 rad/s² | literature 5–15 |
| BallRestitution | 0.94 | phenolic ball-ball ~0.93–0.96 ✔ |
| CushionMu | 0.20 | carom-profile value (pool 0.32, snooker 0.14); no direct measurement published — keep unless reference shots disagree |
| CushionContactRestitution | 0.85 | rolling rebound @1 m/s measured 0.832 |
| CushionNoseHeightRatio | **1.27** (inherited from pool) | **UMB nose 37 mm / R 30.75 mm = 1.203** — retune |
| CueMass / TipRestitution | 0.54 kg / 0.75 | carom cue 470–540 g; tip leather ~0.73–0.75 ✔ |
| EndMassRatio | 24 (pool) | carom shafts are stiffer/lower squirt; optional 30 |

Measured sanity checks from the engine (existing test):
- Rolling cushion rebound at 1 m/s: **ratio 0.832** (pre 0.97 → post 0.81).
- Roll-out at 1 m/s: **5.10 m in 10.2 s** (mu_r = 0.010). A heated carom
  table is faster than pool cloth; keeping 0.010 is a plausible default and
  can be offered as a "meja panas" (heated / fast) vs "standar" slider later.
- Nose height: the UMB 37 mm nose corresponds to ratio 1.203; the profile
  still carries pool's 1.27 — **proposed fix: set 1.203** (a slightly lower
  contact point = more top-spin transfer off cushions, which matters a lot
  in 3-cushion).

### 5.2 What the rules layer gets from `Result`

`Result` already contains everything the carom rules need:

- `Events[]` ordered by time: `cue_strike`, `ball_collision` (BallID,
  OtherBallID), `cushion_hit` (BallID, CushionID, Impulse, Pos),
  `balls_stopped`.
- `FirstContactBallID`, `CushionHits` (total), `Balls`, `Keyframes`,
  `Duration`, `Hash` (deterministic fingerprint).

**Rule evaluation recipe (three-cushion):**

```
cue = player's cue ball id
hits := set of object ball ids (both others) contacted by cue
cushions := 0
for ev in Events:
    if ev.Type == cushion_hit && ev.BallID == cue: cushions++
    if ev.Type == ball_collision && ev involves cue:
        mark other ball as contacted
        if this contact completes hitting BOTH object balls:
            break     // the second object ball was reached
if both object balls hit && cushions >= 3 -> valid carom
else if both hit -> foul "no cushion" / "one cushion" / "two cushions"
else -> miss (no carom)
```

- One-cushion: same with threshold 1.
- Bebas: no cushion condition.
- Break shot: require `FirstContactBallID == red`.
- Same-cushion repeat contacts count; contacts before or after the first
  object ball count — the event scan above handles both.
- No pockets: `EventPocketed` never fires; the 2D model has no jump, so balls
  cannot leave the table.

### 5.3 Engine constraints to respect in the rules layer

- Balls must not overlap at input (`Simulate` errors if distance < 2R − 1e−6);
  "in contact" balls must be placed exactly at 2R (touching legal).
- `ShotInput`: `Angle`, `CueSpeed` ≤ 15 m/s, `TipX/TipY` (English / follow),
  `Elevation` 0–0.6 rad, miscue limit 0.5 R — same as Breakline's client.
- The server is the referee: clients only send shot inputs, the server
  simulates and applies rules, then broadcasts the compact timeline
  (Breakline's `internal/timeline`, 20 Hz int16 mm + event markers).

### 5.4 Engine changes proposed for karambol

1. Add `CaromProfile()` nose ratio = **1.203** (or a `CaromProfileHeated()`
   variant with lower `MuRolling` ≈ 0.008).
2. Optional: expose `CushionHits` **on the cue ball only before the second
   object contact** as derived data in `Result` (convenience; can also be
   computed in the rules layer from `Events`).
3. Nothing else — the solver, event model, and determinism are sufficient.

---

## 6. Assets

Everything is procedural (same strategy as Breakline): no licensed images,
sounds, or fonts.

### 6.1 Visual

| Asset | Plan |
|---|---|
| Table | PixiJS-drawn, **blue tournament cloth** (carom classic; e.g. `#1d4e8a` range, shaded to a darker slate vignette), dark mahogany rail frame (carom frames are wide, 12.5 cm, no pocket castings), **no pockets**. |
| Sight diamonds | Cream/ivory inlays: 7 per long rail, 3 per short rail; corners optionally marked. |
| Markings | Five chalk-coloured spots (fine cross/ring marks) + subtle starting line through the bottom spot; very low contrast so they read as chalk, not paint. |
| Balls | White (ivory), Yellow (amber), Red (crimson); sphere gradient + contact shadow + tiny specular; optional "white with red spots" cue-ball set (UMB-permitted alternative). |
| Cue | Carom cue: 140 cm, thicker butt, short white ferrule, small dark tip, maple shaft + dark spliced butt; pull-back/impact animation from Breakline's input model. |
| Guides | Aim line, ghost-ball contact point, first-cushion bounce reflection; full multi-cushion prediction only in Bebas/optional toggle. |
| HUD | Scoreboard (points, innings, current run, high run, average), ball ownership (white/yellow, "Anda / Lawan"), shot-clock ring, rule banners. |

Proposed palette (to be tuned against Breakline's table art):

| Role | Colour |
|---|---|
| Cloth blue (lit centre → dark edge) | `#2f6fb5` → `#153867` |
| Rail mahogany | `#2a160b` / highlight `#6d4a2c` |
| Diamond inlay | `#f3e2bd` |
| Chalk spots | `#f4ecd8` at low alpha |
| White ball | `#f5f1e6` with warm shadow |
| Yellow ball | `#e8b21c` |
| Red ball | `#c0262b` |

### 6.2 Audio (all synthesized WebAudio, like Breakline's `SoundEngine`)

- ball-ball clack (phenolic, higher pitch than pool), ball-cushion thud
  (rubber-on-wool, softer), cue tip tick, cue strike, rolling rumble bed,
  series/point chime, foul buzz, turn chime, match win/lose stings, UI
  clicks. Volumes derived from event `Impulse`.

### 6.3 Text / fonts

- Reuse the OFL font pair already used by Breakline (`@fontsource-variable/
  bricolage-grotesque`, `@fontsource-variable/hanken-grotesk`) via npm.
- UI copy in Bahasa Indonesia first, with a small English toggle if wanted.

---

## 7. Proposed product: "Karambol" (browser)

- **Launch modes**
  - **Tiga Bantalan** match (default 20 points; presets 10/20/30/40).
  - **Bebas** match (10/20/30 points) — approachable entry point.
  - **Satu Bantalan** match — middle difficulty.
  - **Latihan** (solo practice): free table, reset, shot retry; drills such
    as the opening cannon and one-cushion basics.
- **Online**: same server architecture as Breakline — quick match, private
  table with 4-character code, spectators, chat, rematch, 45 s shot clock,
  60 s disconnect grace. Balls and turns are server-authoritative.
- **Rules call-outs** in Bahasa: "Bola masuk — 1 poin", "Kurang bantalan:
  2", "Meleset", "Foul: bola salah", "Bola bersentuhan".
- **Start**: random first player or lag; opening layout per UMB (red top
  spot, opponent's ball bottom spot, starter's ball on a starting spot; the
  break must hit red first).
- **Aiming**: Breakline-style drag-back shot with power + spin control
  (follow/draw/english); optional aim guidance.

### 7.1 Engineering plan

- New repo **`karambol`** (Go module `github.com/wongpinter/karambol`),
  importing the published physics module:
  `github.com/wongpinter/billiards-physics/physics`.
- Packages mirroring Breakline: `internal/game` (carom rules: 3 disciplines,
  fouls, start, re-spot), `internal/timeline`, `internal/protocol`,
  `internal/server` (hub, rooms, websocket, clocks, chat), `cmd/server`.
- Client: Vite + TypeScript + PixiJS v8, custom carom table art, HUD,
  synthesized audio, vitest.
- Tests: physics golden tests (carom profile), rules unit tests built on
  synthetic event lists + full simulation tests (e.g. break shot, cushion
  counts), server tests.
- Deploy: systemd unit on `127.0.0.1:3105`, Caddy site block, DNS record —
  same pattern as the other games (`karambol.wongpinter.com` proposed).

---

## 8. Risks / open questions

1. **Name**: `karambol.wongpinter.com` (game title "Karambol") vs
   `carom.wongpinter.com`; English vs Indonesian primary copy.
2. **Launch scope**: all three disciplines, or three-cushion first with
   Bebas as practice?
3. **Online first vs solo first**: the server code can be carried over from
   Breakline; a bot opponent for solo match play would need its own search
   (heuristic 3-cushion AI is hard) — propose: no bot at launch, solo =
   practice only.
4. **Physics tuning**: nose ratio 1.203 and heated-table `MuRolling` should
   be validated with a few reference shots (break shot reach, 3-cushion
   rebound paths) before shipping.
5. **In-contact re-spot rule**: implement the full Art. 27 options later; a
   simpler rule ("must play away from the ball in contact") is safe for v1.

---

## 9. Sources

- UMB World Rules for carom billiards (1 Jan 1989 edition, EBC mirror) —
  saved as [`UMB-world-rules.pdf`](UMB-world-rules.pdf).
- Wikipedia: *Carom billiards*, *Three-cushion billiards*.
- UMB World Cup 3-Cushion rules / 2019 rule changes (umb-carom.org) —
  match distances, shot clock, time-outs.
- PoolTablePortfolio, "Carom Billiards Rules: Table Size, Setup, Scoring
  and Fouls" — five-spot layout (71 cm spots, starting spots 18.25 cm).
- B-Spot (Indonesian), "Meja Carom (Karambol Billiard): Harga, Cara Main,
  dan Bedanya dengan Pool" — Indonesian naming, specs, ball set.
- AprenderBillar / McDermott — carom cue dimensions.
- `billiards-physics` repo: `docs/RESEARCH.md`, `physics/profile.go`,
  `physics/engine.go`, `internal/game` — engine parameters and Breakline
  architecture.
