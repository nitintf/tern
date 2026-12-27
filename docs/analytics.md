# Analytics

Every redirect becomes a row in ClickHouse, and the dashboard's charts are queries over those rows.

```
redirect ──Click (protobuf)──▶ tern.clicks ──▶ worker ──batch insert──▶ ClickHouse ◀── GET /stats (api)
```

## The event

`contracts/events/v1/click.proto`: an ID (UUIDv7), the time, the code, link ID and owner ID, the `Referer` and `User-Agent` headers as sent, a country, a visitor hash, the trigger (`qr` when the visit came through the QR code, which encodes `?qr=1`, otherwise `link`), and the destination it was sent to (which differs from the link's URL when [targeting](redirect.md#targeting) picked another). The redirect service does as little as it can: no parsing, no lookups, just copying headers. Parsing happens in the worker, off the hot path.

**Country** comes from the CDN: Cloudflare adds `CF-IPCountry`. Set `TERN_REDIRECT_COUNTRY_HEADER=CF-IPCountry`. The header is only read when `TERN_REDIRECT_TRUSTED_PROXIES` is set too, since anyone can send it. Locally there is no CDN, so every country is "Unknown".

**City and region** come the same way: Cloudflare's "Add visitor location headers" managed transform adds `CF-IPCity` and `CF-Region`. Set `TERN_REDIRECT_CITY_HEADER` and `TERN_REDIRECT_REGION_HEADER`. They are kept only with a country, since a city name alone is ambiguous (there are dozens of Springfields). The stats API returns them as `IN|Mumbai`, country and name, so the dashboard can show a flag. **Continent** isn't stored: the query computes it from the country with a fixed table (`internal/analytics/geo.go`).

**Unique visitors** without storing IP addresses: the visitor field is `HMAC(key, date + IP + user agent)`, cut to 16 bytes. The same person on the same day gets the same value; the next day, a different one. With the key secret, nobody can work back to an IP by hashing all 4 billion of them. The cost: someone visiting on two days counts as two unique visitors over the period. Set `TERN_REDIRECT_VISITOR_KEY` to the same value on every instance. Without it, each process picks a random key, and unique counts start over when it restarts.

## Loading

The worker reads `tern.clicks` in batches of up to 10,000 and writes each batch in **one** insert. ClickHouse wants few large inserts: each insert creates a part on disk that has to be merged later, and thousands of tiny ones make it fall behind.

For each click the worker keeps the referrer's host only (`news.ycombinator.com`; paths can carry personal data), and parses the user agent into device, browser and OS. Bots, and requests with no user agent, are stored but marked `is_bot` and left out of every stat. Slack's and Twitter's link previews would otherwise count as visits.

Offsets are committed after the insert. A crash between the two loads that batch twice, so counts can run slightly high, just as dropped clicks on the redirect side make them slightly low. That is fine for analytics. A `ReplacingMergeTree` keyed on the click ID would remove duplicates, at the price of `FINAL` in every query.

## The table

`internal/analytics/schema.sql`, created by the worker at startup. Sorted by `(owner_id, link_id, occurred_at)`, so a query for one user's or one link's clicks reads only that range. Partitioned by month, and rows older than two years are dropped.

The file holds several statements, run one by one. Columns added later come as `ALTER TABLE ... ADD COLUMN IF NOT EXISTS` with a default, so old rows read `link` and an empty destination. The worker inserts by column name, so a worker from before a column existed keeps working while a newer one adds it.

## Reading

`GET /stats` (all of the user's links) and `GET /links/{code}/stats` take:

| Parameter | Meaning |
| --- | --- |
| `interval` | `24h`, `7d`, `30d` (default), `90d`, `1y` or `all`. The older `days=7`, `30` or `90` still works. |
| `tz` | An IANA zone such as `Asia/Kolkata`. Buckets start at local midnight (or the local hour), so "today" means the viewer's today. Default UTC. |
| `limit` | Rows per breakdown, 1 to 100. Default 10. |
| `referrer`, `country`, `city`, `region`, `continent`, `device`, `browser`, `os`, `trigger`, `destination`, `link` | Keep only clicks with this value. `(none)` means empty, such as direct visits. Several filters combine with AND. |

The answer has totals (clicks and unique visitors), the same totals for the period before (for the change badges), the period before's series step by step (`previous_timeseries`, drawn dashed under the current one when "Compare" is on: Monday lines up under Monday), a series with empty buckets filled in, and a breakdown per dimension. The granularity follows the interval: hours for 24h, days up to 90 days, months for a year. `all` starts at the first click. The queries run in parallel. A filter applies to the breakdowns too, so filtering by India shows which devices people in India used. Without `TERN_CLICKHOUSE_URL` the API doesn't serve these routes, and the dashboard says stats aren't recorded.

To look at the raw rows:

```bash
docker compose -f docker-compose.local.yml exec clickhouse \
  clickhouse-client -u tern --password tern -d tern \
  -q "SELECT occurred_at, code, referrer_host, device, browser FROM clicks ORDER BY occurred_at DESC LIMIT 10"
```
