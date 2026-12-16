# LazyHundred data API

Job postings and the companies behind them, read straight from employers'
applicant tracking systems (Greenhouse, Lever, Ashby, Workday, SmartRecruiters
and more), checked every day, with what changed and when.

Base address: `https://api.lazyhundred.com/v1/data`

## Your key

Every request sends your key:

```
Authorization: Bearer lh_...
```

We show a key once, when we make it. Keep it secret: anyone with it can use
your account. If it leaks, tell us and we will revoke it and make a new one. A
request with no key, or a revoked one, gets `401`.

You can make up to 120 requests a minute per key (unless we agreed on another
limit). Past that you get `429` with a `Retry-After` header (seconds) and
`X-RateLimit-Limit` / `X-RateLimit-Remaining`.

## Answers

Every answer is JSON:

- One record: `{ "ok": true, "data": { ... } }`
- A list: `{ "ok": true, "data": [ ... ], "nextCursor": "..." }`.
  `nextCursor` is `null` on the last page.
- An error: `{ "ok": false, "error": { "code": "...", "message": "..." } }`.
  Codes: `UNAUTHENTICATED` (401), `VALIDATION_FAILED` (400, with `fields`
  saying what is wrong), `NOT_FOUND` (404), `RATE_LIMITED` (429), `INTERNAL` (500).

Times are ISO 8601 in UTC. Countries are ISO 3166-1 two-letter codes (`US`),
currencies ISO 4217 (`USD`), languages ISO 639-1 (`en`). Something we don't
know is `null` (or an empty list): we never guess.

## Endpoints

| | |
|---|---|
| `GET /jobs` | Jobs, oldest change first |
| `GET /jobs/{id}` | One job, open or closed, with its company |
| `GET /companies` | Companies, oldest change first |
| `GET /companies/{id}` | One company |
| `GET /companies/{id}/jobs` | One company's jobs (the same filters as `/jobs`) |
| `GET /companies/{id}/months` | One company's hiring, month by month |

### Paging

Lists take `limit` (1–500, default 100) and `cursor` (the `nextCursor` of the
page before). Keep the same filters while you follow a cursor.

### Job filters

All optional. Different filters combine (AND); several values in one filter
(`?country=US,CA` or `?country=US&country=CA`) mean any of them (OR).

| Filter | |
|---|---|
| `status` | `open`, `closed` or `all` (default `all`) |
| `country` | Where the job is |
| `category` | `sales`, `marketing`, `support`, `finance`, `admin`, `design`, `tech`, `engineering`, `other` |
| `seniority` | `intern`, `entry`, `mid`, `senior`, `lead`, `executive` |
| `workplace` | `REMOTE`, `HYBRID`, `ONSITE` |
| `minPay`, `payCurrency`, `payUnit` | Send all three: jobs whose top of range (or only figure) is at least `minPay`, stated in that currency per `HOUR`, `DAY`, `WEEK`, `MONTH` or `YEAR`. Never converted. |
| `ats` | `greenhouse`, `lever`, `ashby`, `workday`, `smartrecruiters`, … |
| `employer` | Company ids (`/jobs` only) |
| `updated_since` | Changed at or after this time (see `changedAt`) |
| `first_seen_since` | First found by us at or after this time |

Times may be a date (`2026-12-01`, midnight UTC) or a date-time with its
offset (`2026-12-01T09:30:00Z`).

### Company filters

| Filter | |
|---|---|
| `country` | Where the company is based |
| `industry` | e.g. `software`, `fintech`, `healthcare_services`, `staffing_recruiting` |
| `size` | `1-10`, `11-50`, `51-200`, `201-500`, `501-1000`, `1001-5000`, `5001-10000`, `10001+` |
| `hasOpenJobs` | `true` or `false` |
| `ats` | Companies with a board on this system |
| `updated_since` | Changed at or after this time |

## A job

```json
{
  "id": "01a1ee9f-b657-7b82-b342-d7014a5c0336",
  "title": "AI Transformation Owner, CRO",
  "description": "## An overview of this role\n\n...",
  "url": "https://job-boards.greenhouse.io/gitlab/jobs/8638232002",
  "applyUrl": null,
  "language": "en",
  "status": "open",
  "companyId": "01a1ee9f-b655-7338-a934-2b367ffad956",
  "companyName": "GitLab",
  "hiringFor": null,
  "ats": "greenhouse",
  "places": [{ "addressCountry": "US" }],
  "countries": ["US"],
  "applicantLocations": ["US"],
  "workplace": "REMOTE",
  "category": "tech",
  "seniority": "senior",
  "employmentType": ["FULL_TIME"],
  "department": "Enablement",
  "workHours": null,
  "visaSponsorship": null,
  "experienceYears": 5,
  "educationLevel": null,
  "pay": { "currency": "USD", "unit": "YEAR", "min": 139200, "max": 235200 },
  "datePosted": "2026-07-22T17:38:40.000Z",
  "validThrough": null,
  "firstSeenAt": "2026-11-18T12:26:46.738Z",
  "lastSeenAt": "2026-12-08T14:48:33.733Z",
  "updatedAt": "2026-11-18T12:26:46.738Z",
  "closedAt": null,
  "reopenedAt": null,
  "changedAt": "2026-11-18T12:26:46.738Z",
  "preExisting": false,
  "reposted": false,
  "longOpen": true
}
```

What the less obvious fields mean:

- `description`: clean text; `## ` starts a heading, `- ` a bullet.
- `places`: where the work is (schema.org `jobLocation`: `addressLocality`,
  `addressRegion`, `addressCountry`). `countries` lists their countries once each.
- `applicantLocations`: who may apply: countries and regions (`WORLDWIDE`,
  `EUROPE`, `LATAM`, `APAC`, `AFRICA`, `MENA`, `EMEA`, `NORTH_AMERICA`).
  Empty when the posting doesn't say.
- `pay`: always one form. Amounts in `currency` per `unit`, `min` ≤ `max`; a
  single figure has only one of them. `null` when the posting names no pay.
- `datePosted`, `validThrough`: as the employer states them. Employers often
  leave an old `validThrough` on a job that is still up: the job's `status` is
  the truth, not that date.
- `firstSeenAt`: when we first found it. `preExisting: true` means it was
  already on the board when we started watching that board, so it was posted
  some time before (`datePosted`, if given, says when). `false`: it appeared
  within about one check (a day or two) before `firstSeenAt`. `null`: found before 2026-12-10,
  when we started recording this.
- `lastSeenAt`: the last time we saw it listed.
- `updatedAt`: when what the posting says last changed (title, text, links,
  dates, the pay, workplace and places its system states). Not when we looked.
- `closedAt`: when it went off the employer's board (two checks in a row
  without it). `reopenedAt`: the last time a closed job came back.
- `changedAt`: the latest of `updatedAt`, `closedAt` and `reopenedAt`. This is
  what lists are ordered by and what `updated_since` compares.
- `reposted`: a new posting of a job the same company closed earlier (same
  title and country).
- `longOpen`: open more than 90 days (to its closing, for a closed job),
  counted from the earlier of `datePosted` and `firstSeenAt`.
- `GET /jobs/{id}` adds `company`: the company, as below (`null` while we
  haven't matched one).

## A company

```json
{
  "id": "01a1ee9f-b05e-75ad-a569-e5bef8b9d970",
  "name": "Ramp",
  "website": "ramp.com",
  "linkedin": "https://www.linkedin.com/company/ramp",
  "links": { "linkedin": "https://www.linkedin.com/company/ramp", "x": "https://x.com/tryramp" },
  "logoUrl": "https://next.ramp.com/assets/images/ramp-logo.svg",
  "description": "Make expense management easy with Ramp's spend management platform. ...",
  "industry": "fintech",
  "kind": "direct",
  "size": { "band": "51-200", "stated": false },
  "employeeCount": null,
  "foundedYear": null,
  "hq": { "country": "US", "city": "New York City" },
  "openJobs": 5,
  "newJobs30d": 5,
  "remotePercent": 0,
  "duplicatePercent": null,
  "focusCategories": ["tech"],
  "typicalPay": { "currency": "USD", "unit": "YEAR", "min": 189000, "max": 330000 },
  "ats": ["ashby"],
  "firstSeenAt": "2026-11-18T12:26:45.210Z",
  "changedAt": "2026-12-08T20:22:06.056Z"
}
```

- `kind`: `direct` (hires for itself), `agency` (recruits for clients),
  `staffing` (employs people and places them with clients), `marketplace`
  (an AI-training talent marketplace such as Mercor: gig work for its
  clients' AI models), or `unknown`.
- `size`: a headcount band. `stated: true` when the company says so; otherwise
  we estimated it from how many jobs it has open (never for agencies, staffing
  firms or marketplaces).
- `hq`: where it is based: its own stated address, else worked out from its jobs.
- `openJobs`, `newJobs30d` (first found in the last 30 days), `remotePercent`
  and `duplicatePercent` (open jobs repeating another of its open jobs: the
  same title and country) are counted from its open jobs, refreshed daily.
- `focusCategories`: the roles it mostly hires for, most first.
- `typicalPay`: the median advertised pay, in the currency and unit most of its
  jobs use.
- `changedAt`: when anything here last changed. Counts are refreshed daily, so
  most companies change every day.

Companies are sometimes found to be one and merged. An id you kept from before
a merge still works everywhere: you get the company it became, under its
current `id`. Update your copy to that id.

## A company's months

`GET /companies/{id}/months` lists each finished calendar month (UTC), oldest
first. These are kept for good, even after the jobs behind them are gone.

```json
{
  "month": "2026-11",
  "opened": 3,
  "backlog": 12,
  "closed": 2,
  "openAtEnd": 13,
  "medianDaysOpen": 41.5,
  "daysOpenJobs": 2,
  "openedBy": { "category": { "tech": 2, "sales": 1 }, "country": { "US": 3 } },
  "openBy": {
    "category": { "tech": 10, "sales": 3 },
    "workplace": { "REMOTE": 4, "HYBRID": 9 },
    "country": { "US": 11, "CA": 2 },
    "pay": { "USD/YEAR": { "min": 150000, "max": 210000, "jobs": 6 } }
  }
}
```

- `opened`: new jobs that month. `backlog`: jobs first found that month that
  were already up when we started watching the board (not new hiring).
- `closed`: jobs that went off the board that month. `openAtEnd`: open on its last day.
- `medianDaysOpen`: for the `daysOpenJobs` jobs closed that month whose start we
  know, the median days from start to closing.
- `openedBy` / `openBy`: the opened jobs and the jobs open at month end, counted
  by `category`, `seniority`, `workplace` and `country` (a job in two countries
  counts in both; unknown values aren't counted), and median pay per
  `"<currency>/<unit>"`.

The current month appears once it is over.

## Keeping a copy in sync

Lists are ordered by `changedAt`, then `id`, oldest first, and include closed
jobs. So:

1. **First pull:** page through `GET /jobs` (or `/companies`) to the end, and
   note the latest `changedAt` you received.
2. **Then, as often as you like (daily is typical):** ask
   `GET /jobs?updated_since=<that time>` and page to the end. You get every job
   that is new, edited, closed or reopened since, with its current state.
   Replace your copy of each by `id`. Records at exactly that time come again:
   that is expected.

A change shows up in lists about five minutes after it happens. That delay is
on purpose: it means a page you already read is never filled in behind you.

**Closed jobs are deleted from our side 30 days after they close.** Until then
they appear with `status: "closed"` and `closedAt`, so you learn what went away.
After that, `GET /jobs/{id}` answers `404`. If you want a job's history beyond
that, keep your own copy, and sync at least once every 30 days so you never
miss a closing. A company's monthly figures stay with us for good.

A few fields we work out ourselves (`category`, `seniority`, places, the
company a job belongs to) can be improved without the posting changing, and
that doesn't move `changedAt`. A full pull now and then (monthly, say)
picks those up.
