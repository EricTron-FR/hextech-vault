# Hextech Vault

English · [Français](README.fr.md)

**A self-hosted Riftbound collection tracker, deck builder and price tracker.** Hextech Vault
manages your **Riftbound** cards (the League of Legends trading card game): what you own card by
card, what you still need to finish a set, what your collection is worth at Cardmarket prices, your
decks and your matches — no account, no cloud, on a Raspberry Pi or any Linux machine.

Card scanner · set completion · Cardmarket price history and alerts · binders · deck builder with
tournament legality check · sideboard plans · match tracker · card translation (Chinese / English)
· installable on the phone (PWA) · French and English interface.

![Dashboard](docs/screenshots/dashboard.jpg)

> A personal project, not affiliated with Riot Games or Cardmarket. The screenshots come from a
> demo collection.

## What it does

**Follow a set to the end.** Each set is shown as a binder: cards owned, cards missing, the price
of the full set and what is left to pay. The full set follows the collectors' rule: non-foil for
commons and uncommons, foil from rare up.

![A set](docs/screenshots/set.jpg)

**Know what it is worth.** Prices come from Cardmarket's public files, read twice a day. The value
of the collection is followed over time, telling apart what comes from the market and what comes
from your additions, with the day's rises and falls.

![Market](docs/screenshots/market.jpg)

**Store cards as in real life.** Named binders, leafed through in pages of 2 × 2 up to 6 × 6, with
the sheen of foil cards. A binder exports as a picture, to show the cards you have for trade.

![Binder](docs/screenshots/binder.jpg)

**Build decks.** Import a pasted list, see the missing cards and the cost of finishing the deck,
choose the art of each card, read the energy curve by domain, draw opening hands and get the
chances of opening on a card or a family of cards, mulligan included.

A deck is checked against tournament rules (40 cards, 12 runes, 3 battlefields, the legend's
domains, banned cards), exports as one picture, keeps versions you can compare and go back to,
sideboard plans by opponent and notes. Matches are recorded in a few taps and read as a record by
opponent, going first or second. The list of decks shows the cards several decks compete for.

| The deck | Its statistics |
|---|---|
| ![Deck](docs/screenshots/deck.jpg) | ![Deck statistics](docs/screenshots/deck-stats.jpg) |

**Everything about a card.** Copies by finish and by language (EN, FR, ZH), price history, alerts
on a fall (wishlist) and on a rise (cards owned), link to Cardmarket.

![A card](docs/screenshots/card.jpg)

**And on the phone.** The app installs on the home screen, scans a card with the camera, sends a
notification when a wanted card falls under your price, and stays readable away from home with the
data of the last visit.

<p>
  <img src="docs/screenshots/phone-dashboard.jpg" alt="Home on a phone" width="32%">
  <img src="docs/screenshots/phone-binder.jpg" alt="Binder on a phone" width="32%">
  <img src="docs/screenshots/phone-deck.jpg" alt="Deck statistics on a phone" width="32%">
</p>

**Playing abroad.** Find a card by name, number or photo and read it in traditional Chinese,
simplified Chinese or English, large enough to show your opponent across the table.

The interface comes in French and English (Settings → App language).

Also: a wishlist with alert prices, a trade list and the balance of a trade, sealed or opened boxes
with their contents, booster openings, profit and loss on the cards whose price you noted, a log of
every movement with undo, a daily backup.

## How it works

A single Go binary, `collector`, serves the web app and reads the prices. The data lives in one
SQLite file; stock only changes through log lines, so everything can be undone.

| Part | Choice |
|---|---|
| Server | Go, SQLite (pure Go driver, no cgo) |
| Interface | React, TypeScript, Vite, TanStack Query; embedded in the binary |
| Deployment | Docker Compose, Caddy for local HTTPS, a systemd timer for the readings |

Where the data comes from:

- **Catalogue**: [OpenRift](https://openrift.app) (cards, printings, the Cardmarket product of
  each), cross-checked with [RiftHunt](https://rifthunt.com). When the two disagree on a product,
  nothing is attached automatically.
- **Prices**: Cardmarket's public files (price guide and product lists). The price kept is the
  "price trend"; the low price is used for alerts. Each published file is one reading, kept at
  its time of publication.
- **Pictures**: downloaded once, then served from the Raspberry.

The app only reads these public files and APIs, with light traffic (two passes a day). It sends
nothing to Cardmarket and opens no port to the outside.

## Installation

You need Docker and Docker Compose, on a Raspberry Pi or any Linux machine.

```sh
git clone <this repository> riftbound-collection
cd riftbound-collection/deploy

# First reading: catalogue, prices, pictures (a few minutes)
docker compose run --rm collector sync

# The app, on http://<machine>:4002
docker compose up -d --build app
```

For the automatic readings (10 am and 10 pm, Paris time), install the timer provided, after
adapting the path in `riftbound-sync.service`:

```sh
sudo cp riftbound-sync.service riftbound-sync.timer /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now riftbound-sync.timer
```

Optional:

- **Local HTTPS** (`docker compose up -d caddy`, with `LAN_IP`, `LAN_NAME` and `LAN_HOST` set in
  `.env`): needed for the live camera, notifications and offline reading. Caddy's root certificate
  is installed once per device.
- **Alerts by e-mail**: copy `.env.example` to `.env` and fill in your SMTP settings.
- **A copy of the backups** on a second drive: the `BACKUP_MIRROR_DIR` variable.

### Commands

```
collector serve                      the web app and its API (ADDR, default :4002)
collector sync [--skip-images]       full reading: catalogue, prices, backup
collector backup                     backup only
collector prices list|add|forget     price readings kept, adding a file set aside
collector match list|set|ignore      Cardmarket products left without a card
collector mail-test                  test e-mail
```

The command-line messages are in French.

## Development

```sh
go test ./...                        # server
cd web && npm install && npm test    # interface
npm run dev                          # with, alongside: DATA_DIR=data ./collector serve
```

## License

[MIT](LICENSE).

## Credits

Hextech Vault is neither endorsed nor sponsored by Riot Games. Riftbound, League of Legends and the
card art belong to Riot Games. Prices belong to Cardmarket. Thanks to OpenRift and RiftHunt for
their open data.
