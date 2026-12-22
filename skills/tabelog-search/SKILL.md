---
name: tabelog-search
description: Search Japanese Tabelog restaurants and retrieve store details, menus, photos, or reviews with the read-only tblg CLI.
---

# Tabelog Search

## Workflow

1. Check that `tblg` is installed with `command -v tblg`. If it is missing, stop and report that.
2. Search with a Japanese query and either `--area` or the complete `--lat`, `--lon`, `--radius` set. Add only filters the user requested.
   - For score order, use the existing `TBLG_AUTH_TOKEN` environment setting. Never put the token in arguments or output; if Tabelog rejects the Premium sort, report that rather than substituting another order.
3. Use `jq` to retain the relevant candidates and their restaurant IDs instead of carrying the full response.
4. Fetch `store`, `items`, `images`, or `reviews` for shortlisted IDs as needed. Paginate only when the current page is insufficient.
5. Preserve returned Japanese text unless the user separately requests translation.
6. On markdown-enabled channels, link each named place to Google Maps with a constructed search URL: `https://www.google.com/maps/search/?api=1&query=<percent-encoded name + city>`. Percent-encode the query; raw Japanese in the URL may not render as a tappable link.

Run `tblg <command> -h` for the current flags and accepted values. Prefer IDs from search results over reconstructing URLs. Keep requests sequential and bounded; this is an unofficial API, not a bulk scraper.
