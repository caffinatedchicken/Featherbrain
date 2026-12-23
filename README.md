# Feather Brain

A small helper that keeps an eye on things for you. The first one is called Igor.
*Working for you. Not watching you.*

**Early version (0.1).** Made to be tested, not to be relied on.

## Try it
1. Get the zip under [Releases](../../releases) and unpack it.
2. Run `FeatherBrain.exe`. The page opens in your browser at `http://127.0.0.1:3690`.
3. Close the black window and Igor goes to bed. He only watches while it is open.

The exe is not signed, so Windows may warn or block it. You can build it yourself with `go build`.

## What Igor does today
| | |
|---|---|
| **Husk** | Reminders in plain Danish: `læse i aften`, `om 20 min te`, `24/12 kl 9 rødkål` |
| **Popop** | A reminder counts up at the bottom right until you answer it, while Igor exercises |
| **Servere** | Looks every 5 minutes. Tells you after two failures in a row |
| **Nyt** | New videos and articles from the channels and sites you pick, with word filters. Quiet, pling, bawk or popup, chosen for each |
| **Prisvagt** | Looks twice a day at the products you choose and remembers the price |
| **Morgenbrev** | One short summary a day, if you want it |

The page is in Danish for now. English is planned.

## What he does not do
- He suggests. He never buys, sends mail or changes settings on your computer.
- No telemetry, no account, no ads. He only contacts the servers, shops, sites and channels you add, and ntfy if you turn it on.
- There is no AI in him yet.
- He cannot read the price in every shop. If he cannot, he says so instead of guessing.
- Prices do not include shipping or customs.
- Your list is in `igor-data.json` next to the program. It is **not encrypted** yet.
- With a proxy set, web lookups go through it and stop if it is down. `host:port` checks always go direct.

Where this is going: [ROADMAP.md](ROADMAP.md) and [VISION.md](VISION.md). Most of that is not built yet.

GPLv3. Part of the BAWK Collective.
