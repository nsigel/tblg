# tblg

Read-only CLI for the Japanese Tabelog app. JSON goes to stdout, diagnostics to stderr, and Japanese text is returned without translation.

## Install

```sh
go install github.com/nsigel/tblg/cmd/tblg@latest
```

## Commands

```text
tblg search [flags] <query>
tblg store <restaurant-id-or-url>
tblg items [--type TYPE] <restaurant-id-or-url>
tblg images [flags] <restaurant-id-or-url>
tblg reviews [flags] <restaurant-id-or-url>
tblg version
```

A restaurant ID or full Tabelog URL works wherever `<restaurant-id-or-url>` appears. Use `tblg <command> -h` for complete flag help.

## Search

```sh
tblg search --area 東京 寿司
tblg search --lat 35.6812 --lon 139.7671 --radius 3 \
  --meal dinner --max-budget 8000 --open-sunday --sort distance 焼き鳥
```

- Location: `--area`, or `--lat`, `--lon`, and `--radius` together
- Budget: `--meal lunch|dinner`, `--min-budget`, `--max-budget`
- Availability: `--open-now`, `--open-sunday`, `--parking`, `--reservable`
- Sort: `default`, `new`, `distance`, `reservations`, `access`
- Pagination: `--page`

Score and review-count sorts are unavailable through the anonymous session API. Unsupported sort names fail rather than returning default order.

## Store data

```sh
tblg store 13182612
tblg items --type food 13182612
tblg images --type menu --page 1 13182612
tblg reviews --sort likes --use dinner --page 1 13182612
```

- `items --type`: `all`, `food`, `drink`, `lunch`, `course`
- `images --type`: `food`, `drink`, `interior`, `exterior`, `menu`, `other`
- `images --mode`: `user`, `owner`
- `reviews --sort`: `default`, `visit`, `likes`
- `reviews --use`: `dinner`, `lunch`, `takeout`, `delivery`, `other`
- `reviews --keyword`: filter review text
- `images` and `reviews` support `--page`

## JSON output

Pipe results through `jq` to select only the fields needed:

```sh
tblg search --area 東京 ラーメン \
  | jq '.restaurant_list[] | {id, name, total_score, area_name}'

tblg items 13182612 \
  | jq '.menu_list[] | select(.content_type == "menu") | {name, price, description}'
```

Fields vary by restaurant and follow Tabelog's response.

## Limits

`tblg` has no login, booking, posting, or account-mutation commands. It uses Tabelog's anonymous Android JSON session flow and was initially tested against `com.kakaku.tabelog` 11.34.0. The unofficial API may change; keep request volume reasonable and follow Tabelog's applicable terms.
