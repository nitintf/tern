# URL safety

A public link shortener gets used to hide phishing and malware links. Tern checks every destination against [Google Safe Browsing](https://developers.google.com/safe-browsing) twice: when the link is created, and again every day while it is active.

## When a link is created

The API sends the URL to the Safe Browsing Lookup API before it reserves an ID. A listed URL gets `422 unsafe_url`, and nothing is saved.

If Google doesn't answer within 2 seconds, or answers with an error, the link is created anyway, and the request log line says `link.unchecked=true`. Refusing every link while Google is down would be worse, and the rescan checks new links within a minute.

This check is synchronous, not a Kafka consumer, on purpose: the user learns at once that the URL is refused, and a phishing link never gets a single click.

## Rescans

A URL that was safe when it was shortened can turn bad later: the site gets hacked, the domain expires and someone else buys it, or the attacker shortens a clean page first and swaps the content after. So the worker checks every active link again, once a day.

`link_checks` holds one row per active link: added in the same statement that creates the link, deleted in the one that disables it. The `link-rescan` job runs every minute (`TERN_SAFETY_SCAN_INTERVAL`) and takes the 500 most overdue rows: first the ones never checked by the worker, so new links come first, then those last checked more than a day ago (`TERN_SAFETY_RECHECK_AFTER`). 500 URLs is one Lookup API request.

For each listed URL, the worker blocks the link: it sets `disabled_at` and `disabled_reason` (`phishing`, `malware` or `unwanted_software`) and writes a `link.disabled` event, in one statement. That event takes the same way as an owner disabling the link: Debezium, `tern.link`, then the purge consumer removes it from Redis, every redirect's memory and the CDN. Measured locally, a link answered with the blocked page under 5 seconds after its URL was listed, with a 5 second scan interval.

Expired links are removed from `link_checks` when the job finds them. If Safe Browsing fails, nothing is marked checked and the next run tries the same links.

`link_checks` is a separate table so the daily `checked_at` update doesn't rewrite rows in `links`, the table every redirect reads from the replica.

**Capacity.** One request a minute is 1,440 requests and 720,000 URLs a day: enough to recheck 720,000 active links daily. Past that, links are checked less often than daily: raise the batch count per run, within the API's quota.

## What people see

- The redirect answers `410` with "This link was blocked", and doesn't say where the link went.
- The dashboard shows a red "Blocked" badge and the reason. The destination is shown struck through, not as a link.
- A blocked link stays blocked: there is no way to turn it back on. If the site was cleaned up, the owner can make a new link, which is checked again.

## Getting a Safe Browsing API key

1. In the [Google Cloud console](https://console.cloud.google.com/), create a project (or pick one).
2. Open **APIs & Services → Library**, search for **Safe Browsing API**, and click **Enable**.
3. Open **APIs & Services → Credentials → Create credentials → API key**.
4. Edit the key: under **API restrictions**, restrict it to the Safe Browsing API.
5. Put it in `.env.local` as `TERN_SAFE_BROWSING_API_KEY`, then restart the API and worker.

The Lookup API is free, with a default quota of 10,000 requests a day. Google allows Safe Browsing for **non-commercial use only**. A commercial service should use [Web Risk](https://cloud.google.com/web-risk), the paid version, whose Lookup API works the same way.

To try it, Google lists test URLs such as `http://malware.testing.google.test/testing/malware/`: creating a link to it should fail with `unsafe_url`.

## Testing without a key

`TERN_SAFE_BROWSING_ENDPOINT` points the API and worker at another address, such as a small fake that lists the URLs you choose. Any non-empty key works with a fake.
