# Analytics

Every redirect becomes a row in ClickHouse, and the dashboard's charts are queries over those rows.

```
redirect ──Click (protobuf)──▶ tern.clicks ──▶ worker ──batch insert──▶ ClickHouse ◀── GET /stats (api)
```

## The event

`contracts/events/v1/click.proto`: an ID (UUIDv7), the time, the code, link ID and owner ID, the `Referer` and `User-Agent` headers as sent, a country, and a visitor hash. The redirect service does as little as it can: no parsing, no lookups, just copying headers. Parsing happens in the worker, off the hot path.

**Country** comes from the CDN: Cloudflare adds `CF-IPCountry`. Set `TERN_REDIRECT_COUNTRY_HEADER=CF-IPCountry`. The header is only read when `TERN_REDIRECT_TRUSTED_PROXIES` is set too, since anyone can send it. Locally there is no CDN, so every country is "Unknown".

**Unique visitors** without storing IP addresses: the visitor field is `HMAC(key, date + IP + user agent)`, cut to 16 bytes. The same person on the same day gets the same value; the next day, a different one. With the key secret, nobody can work back to an IP by hashing all 4 billion of them. The cost: someone visiting on two days counts as two unique visitors over the period. Set `TERN_REDIRECT_VISITOR_KEY` to the same value on every instance. Without it, each process picks a random key, and unique counts start over when it restarts.

## Loading

The worker reads `tern.clicks` in batches of up to 10,000 and writes each batch in **one** insert. ClickHouse wants few large inserts: each insert creates a part on disk that has to be merged later, and thousands of tiny ones make it fall behind.

For each click the worker keeps the referrer's host only (`news.ycombinator.com`; paths can carry personal data), and parses the user agent into device, browser and OS. Bots, and requests with no user agent, are stored but marked `is_bot` and left out of every stat. Slack's and Twitter's link previews would otherwise count as visits.

Offsets are committed after the insert. A crash between the two loads that batch twice, so counts can run slightly high, just as dropped clicks on the redirect side make them slightly low. That is fine for analytics. A `ReplacingMergeTree` keyed on the click ID would remove duplicates, at the price of `FINAL` in every query.

## The table

`internal/analytics/schema.sql`, created by the worker at startup. Sorted by `(owner_id, link_id, occurred_at)`, so a query for one user's or one link's clicks reads only that range. Partitioned by month, and rows older than two years are dropped.

## Reading

`GET /stats?days=30` (all of the user's links) and `GET /links/{code}/stats?days=30` return totals, a daily series with empty days filled in, and the top 10 referrers, countries, devices and browsers. The six queries run in parallel. Without `TERN_CLICKHOUSE_URL` the API doesn't serve these routes, and the dashboard says stats aren't recorded.

To look at the raw rows:

```bash
docker compose -f docker-compose.local.yml exec clickhouse \
  clickhouse-client -u tern --password tern -d tern \
  -q "SELECT occurred_at, code, referrer_host, device, browser FROM clicks ORDER BY occurred_at DESC LIMIT 10"
```
