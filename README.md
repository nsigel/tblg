# tblg

`tblg` is a small, agent-friendly Go CLI for the Japanese Tabelog app. It searches restaurants and fetches store details, menu items, images, and reviews. Output is JSON on stdout, errors go to stderr, and Japanese content is preserved exactly as returned. It is not a translator.

## Install

```sh
go install github.com/nsigel/tblg/cmd/tblg@latest
```

Or build locally:

```sh
go build -o tblg ./cmd/tblg
```

## Examples

```sh
# Search. Flags go before the query.
tblg search --area 東京 --sort score 寿司

# Coordinate search with basic filters.
tblg search --lat 35.6812 --lon 139.7671 --radius 3 \
  --meal dinner --max-budget 8000 --open-sunday --sort distance 焼き鳥

# Store detail; an ID or full Tabelog URL works.
tblg store 13182612
tblg store https://tabelog.com/tokyo/A1314/A131403/13182612/

# Menu items, photos, and reviews.
tblg items --type food 13182612
tblg images --type menu --page 1 13182612
tblg reviews --sort likes --use dinner --page 1 13182612
```

Use `jq` to keep agent context small:

```sh
tblg search --area 東京 ラーメン | jq '.restaurant_list[] | {id,name,total_score,area_name}'
tblg items 13182612 | jq '.menu_list[] | select(.content_type == "menu") | {name,price,description}'
```

## Search filters and sorts

- Location: `--area`, or `--lat`, `--lon`, and `--radius` together
- Price: `--meal lunch|dinner` with `--min-budget` and/or `--max-budget`
- Availability: `--open-now`, `--open-sunday`, `--parking`, `--reservable`
- Sort: `default`, `new`, `distance`, `reservations`, `access`
- Pagination: `--page`

Score and review-count ranking are premium app features and are not exposed by Tabelog's anonymous session API. `tblg` rejects unsupported sort names instead of silently returning default-order results.

Run `tblg <command> -h` for the complete flag list.

## Behavior and scope

- Read-only. There are no login, booking, posting, or account mutation commands.
- Uses the same anonymous JSON endpoints and short-lived session-token flow used by the current Japanese Android app.
- Does not bundle the proprietary APK, credentials, static tokens, or copied app code.
- The interface is unofficial and may break when Tabelog changes its app API. Keep request volume reasonable and follow Tabelog's applicable terms.

The Android package inspected during initial development was `com.kakaku.tabelog` version 11.34.0. The APK/XAPK is deliberately excluded from this repository.

## Development

```sh
go test ./...
go vet ./...
go build ./cmd/tblg
```

Live smoke test:

```sh
go run ./cmd/tblg search --area 東京 --sort score 寿司 | jq '.restaurant_list[0]'
```
