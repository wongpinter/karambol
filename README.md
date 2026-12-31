# Karambol

**Live:** https://karambol.wongpinter.com

Karambol (carom billiards) untuk tiga disiplin UMB — **Tiga Bantalan**, **Satu
Bantalan**, dan **Bebas** — dibangun di atas mesin fisika `billiards-physics`:
server Go otoritatif, klien PixiJS dengan meja carom 10 kaki, dan multiplayer
langsung lewat WebSocket.

## Screenshots

| Lobi | Latihan solo |
|---|---|
| ![Lobi](docs/screenshots/lobby.png) | ![Latihan](docs/screenshots/practice.png) |
| Pertandingan online | Menunggu penantang |
| ![Pertandingan](docs/screenshots/match.png) | ![Menunggu](docs/screenshots/waiting.png) |
| Meja langsung (produksi) | Pukulan berjalan |
| ![Live](docs/screenshots/live.png) | ![Pukulan](docs/screenshots/shot.png) |

## Play

```sh
# 1. build the PixiJS client (Vite + TypeScript)
cd client && npm install && npm run build && cd ..

# 2. run the game server (serves the built client and /ws)
go run ./cmd/server -addr :8080 -web client/dist
```

Buka http://localhost:8080, isi nama, pilih disiplin dan target poin, lalu:

- **Main cepat** — masuk antrean meja terbuka untuk disiplin & target yang dipilih.
- **Buka meja** — meja publik; bagikan kode empat karakternya.
- **Meja privat** — hanya bisa masuk dengan kode.
- **Latihan** — sesi solo tanpa jam dan tanpa target: ulangi tembakan terakhir
  atau atur ulang meja kapan saja.

## Aturan

Tiga bola di meja carom 2.844 × 1.422 m (bola Ø 61,5 mm, 210 g): putih (id 0,
milik pemain kursi 0), kuning (id 1, kursi 1), dan merah (id 2, bola objek).
Satu karambol = 1 poin bila bola pukul menyentuh kedua bola lainnya; pemain
tetap bermain. Gagal = giliran berpindah tanpa penalti poin. Pukulan pembuka
wajib mengenai bola merah lebih dulu.

| Disiplin | Bantalan sebelum bola kedua |
|---|---|
| Tiga Bantalan (`tiga-bantalan`) | 3 |
| Satu Bantalan (`satu-bantalan`) | 1 |
| Bebas (`bebas`) | 0 |

Aturan lengkap dan sumbernya ada di [docs/RESEARCH.md](docs/RESEARCH.md) serta
[docs/UMB-world-rules.pdf](docs/UMB-world-rules.pdf). Jam pukul 40 detik per
giliran (lewat waktu = giliran pindah, tanpa penalti), toleransi putus 60 detik
sebelum pertandingan diforfeit.

## Tests

```sh
go test ./...                    # physics, rules, timeline, server integration
cd client && npm test           # geometry, aim, sticks, play model
cd client && npm run typecheck  # tsc --noEmit
```

`internal/server/server_test.go` memainkan alur WebSocket nyata: sesi latihan
(termasuk retry dan reset), pertandingan online (giliran, chat, forfeit saat
putus), rotasi pemecah saat rematch, validasi pengaturan, dan quick match.

## Arsitektur

- `physics/` — mesin simulasi murni (tanpa IO/jam/acak); profil carom UMB
  (`CaromProfile()`), bantalan, gesekan kain, efek putaran.
- `internal/game/` — geometri meja carom, aturan UMB per disiplin, state
  pertandingan, latihan solo.
- `internal/timeline/` — keyframe padat untuk pemutaran ulang tembakan.
- `internal/protocol/` — kontrak JSON wire (server ↔ klien).
- `internal/server/` — hub, room, jam giliran, grace reconnect, WebSocket.
- `cmd/server/` — flag & environment, server statis + `/ws` + `/api/health`.
- `client/` — PixiJS + TypeScript (Vite): render meja, input stik, HUD, lobi.

### Protokol singkat

Klien → server: `hello`, `set_name`, `create_room {private, practice,
discipline, target}`, `join_room {roomCode}`, `quick_match {discipline, target}`,
`leave_room`, `ready`, `rematch`, `shoot {shot}`, `retry_shot`, `reset_table`,
`chat {text}`, `get_lobby`, `ping`.

Server → klien: `welcome`, `lobby`, `room_state`, `shot_result`, `error`,
`room_closed`, `chat`, `pong`.

`shot` berisi `{angle, cueSpeed, tipX, tipY, elevation}` — satu-satunya input
yang memengaruhi hasil; fisika dihitung penuh di server.

## Konfigurasi & deployment

Nilai dapat diatur lewat environment atau flag (flag menang):

| Environment | Flag | Default |
|---|---|---|
| `KARAMBOL_ADDR` | `-addr` | `:8080` |
| `KARAMBOL_WEB_DIR` | `-web` | `client/dist` |
| `KARAMBOL_TURN_TIMEOUT` | `-turn-timeout` | `40s` |
| `KARAMBOL_DISCONNECT_GRACE` | `-disconnect-grace` | `60s` |
| `KARAMBOL_DEBUG` | `-debug` | `false` |

Produksi: `karambol.wongpinter.com` di-proxy Caddy ke `127.0.0.1:3105`
(`infra/Caddyfile.example`), unit systemd `infra/karambol.service` dengan
`~/.config/karambol/karambol.env`, dan `scripts/deploy.sh` membangun klien +
server, memasang binary ke `~/.local/bin/karambol-server`, me-restart unit,
lalu menunggu `/api/health`.
