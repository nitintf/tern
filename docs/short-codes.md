# How Tern generates short codes

Every Tern link gets a 7-character code such as `ejQ3f0S`. Two links must never get the same code, and codes should not be guessable from one another. This document explains how Tern guarantees both and why it does not use random codes, hashes or Snowflake IDs.

## The short version

```
Postgres sequence  →  unique number  →  Feistel scramble  →  base62  →  "ejQ3f0S"
```

1. Each API instance reserves a block of 1,000 numbers from a Postgres sequence. No number is ever handed out twice.
2. A Feistel network shuffles each number into another number in the same range. Every step can be undone, so different inputs always give different outputs.
3. Base62 writes the result as 7 characters from `0-9a-zA-Z`.

The only shared state is the sequence, and the API touches it once per 1,000 links. Uniqueness never depends on luck, retries or clocks.

## Why random codes collide: the birthday problem

The obvious approach is to pick a random code and hope it is free. The trouble is the birthday problem: in a room of only 23 people, two probably share a birthday, even though there are 365 days. Collisions arrive far sooner than intuition says, because every new item can collide with every item before it.

For `N` possible codes and `k` codes already handed out, the chance of at least one collision is roughly:

```
p ≈ 1 − e^(−k² / 2N)
```

A collision becomes likely once `k` approaches `√N`. That is the square root of the code space, not the code space itself.

| Random code | Possible codes (N) | 1% chance of a collision after | 50% chance after |
|---|---|---|---|
| 8 hex characters (32 bits) | 4.3 billion | about 9,300 links | about 77,000 links |
| 7 base62 characters | 3.5 trillion | about 266,000 links | about 2.2 million links |
| 8 base62 characters | 218 trillion | about 2.1 million links | about 17 million links |

Even 3.5 trillion possible codes protect you only up to a few hundred thousand links. Random codes therefore need a uniqueness check and a retry on every insert. Retries get more frequent as the table fills, and every retry is another database round trip.

## Options we considered

| Approach | Unique by construction? | Code length | Why not |
|---|---|---|---|
| Random code + retry | No | 7 | The birthday problem above. Needs a check and a retry, which get worse as the table grows |
| Hash of the URL (MD5, SHA) truncated | No | 7 | Truncating a hash has the same birthday problem. The same URL from two users also maps to one code, which breaks per-user links and stats |
| UUID | Practically | 22 in base62 | Too long for a short link |
| Snowflake ID | Yes, with conditions | 11 in base62 | Too long, and needs unique machine IDs and well-behaved clocks (below) |
| Sequence + scramble + base62 | **Yes** | **7** | **Chosen** |

### Why not Snowflake

A Snowflake ID is a 64-bit number built from three parts:

```
| 41 bits: milliseconds since an epoch | 10 bits: machine ID | 12 bits: counter within that millisecond |
```

It is unique without asking a database, as long as two conditions hold:

1. **No two machines ever share a machine ID.** Something still has to assign the IDs, such as Kubernetes StatefulSet ordinals or leases in etcd. The coordination does not go away, it moves.
2. **The clock never goes backwards.** If NTP moves a machine's clock back, it can reissue timestamps it already used. Implementations must detect this and wait or refuse.

Snowflake is a good fit for database primary keys that should sort by time. It is a poor fit for short codes:

- **Length.** A 64-bit number takes 11 base62 characters. Tern's codes are 7.
- **Wasted space.** Most of the 64 bits are a timestamp, so the code space is used very sparsely.
- **It leaks the creation time.** Anyone can decode when a link was made unless the ID is also scrambled.

Shrinking Snowflake to fit 7 characters means cutting the bits for time, machines or the counter, which limits the system's lifetime or its write rate. A sequence uses every number in the space and needs no machine IDs or clock rules.

## How the pieces work

### Blocks from a sequence

```sql
CREATE SEQUENCE link_code_seq INCREMENT BY 1000;
```

Each call to `nextval('link_code_seq')` returns the start of a fresh block: 1, 1001, 2001 and so on. Postgres guarantees that no two callers get the same value, even under heavy concurrency. An instance hands out its 1,000 numbers from memory behind a mutex, then reserves the next block. If an instance restarts, the rest of its block is skipped. Gaps are harmless.

### The Feistel scramble

Consecutive numbers would give consecutive codes, which would let anyone walk through every link. A Feistel network turns the order into noise while staying reversible:

1. Split the 40-bit number into two 20-bit halves, `L` and `R`.
2. Each round replaces `(L, R)` with `(R, L XOR f(R, key))`.
3. Run four rounds with four different keys.

The round function `f` can be any mixing function, and it never needs to be reversed. Given the output `(R, L XOR f(R))`, you already have `R`, so you can compute `f(R)` again and XOR it away to recover `L`. Every round can be undone, so the whole network is a permutation of the 2⁴⁰ numbers: each input maps to exactly one output and no two inputs share one.

The scramble hides order. It is not encryption, and it does not need to be. The keys still live in configuration rather than in the repository.

### Base62 at a fixed width

2⁴⁰ is about 1.1 trillion, and 62⁷ is about 3.5 trillion, so every scrambled number fits in 7 base62 characters. Codes are always padded to exactly 7 characters. Without a fixed width, `"0abc"` and `"abc"` would decode to the same number, and two different strings would point to the same link.

### Custom aliases

Users can choose their own alias. To keep aliases from ever clashing with a generated code, generated codes are always exactly 7 characters from `0-9a-zA-Z`, and aliases must have a different length or contain `-` or `_`. The two sets cannot overlap. A `UNIQUE` index on the code column remains as a final safety net.

## Limits

- **Capacity:** 2⁴⁰ is about 1.1 trillion generated codes. At 100 million links a month, that lasts over 900 years. Raising the limit means moving to 8 characters and a larger Feistel domain.
- **The keys must never change after launch.** New keys give a different permutation, so a new number could map to a code the old keys already produced. Existing links would keep working, because their codes are stored, but new links could clash with them.
- **The sequence lives in the primary database.** If the primary is down, link creation stops. Redirects are unaffected.
