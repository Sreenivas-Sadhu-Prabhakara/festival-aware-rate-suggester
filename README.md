# Festival-Aware Rate Suggester

Part of [Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/) — free, open-source tools for micro and small businesses in India and the Philippines.

A single Go binary for homestays and small hotels in festival and pilgrimage towns. It overlays your own festival, fiesta, mela and public-holiday calendar — and the long weekends they make — on your base nightly rate, and for any range of nights suggests a date-specific rate and minimum stay. Everything runs on your machine; nothing is sent anywhere.

## What it does

- Keeps a calendar of your town's **demand events** — festivals and fiestas (busy days) and public holidays (days off) — each with its dates, a suggested uplift percentage, and a suggested minimum stay.
- For any stretch of nights, suggests for each night a **rate** (your base lifted by the strongest applicable uplift, rounded your way), a **minimum stay**, and the **reasons** that applied.
- **Never stacks uplifts.** When a fiesta falls on a long weekend, the suggestion takes the single strongest uplift, not the sum, and lists every reason.
- **Finds long weekends.** A public holiday bridging into your weekend makes a run of days off; runs of three or more (your threshold) are suggested as a longer minimum stay. Only holidays count — a festival is a busy working day.
- **Is honest about an empty answer.** "No event covers these nights" and "your calendar is empty" are different messages. An empty calendar never reads as an all-clear.
- Exports the suggestions and the calendar as CSV; imports a calendar CSV back through the same validation.

## Who it's for

Homestays, guesthouses and small hotels in India and the Philippines, especially in festival and pilgrimage destinations, where the person setting the rate is also the person at the desk.

## The rules it implements

The pricing rules — uplifts, minimum stays, rounding, the long-weekend threshold — are **yours**. The tool holds no statutory rate and ships no festival date. The one law it names is a scope boundary, not a calculation.

| What | Rule / source | Effective / checked | In this tool |
|------|---------------|---------------------|--------------|
| Senior-citizen room discount (PH) | 20% discount + VAT exemption on hotel/restaurant services for senior citizens — Republic Act No. 9994, Expanded Senior Citizens Act of 2010. [lawphil.net RA 9994](https://lawphil.net/statutes/repacts/ra2010/ra_9994_2010.html) | Law of 2010; cited here, not computed | **Out of scope.** The suggested rate is a published rate *before* this discount. See the [Senior/PWD Discount Compliance Till](https://sreenivas-sadhu-prabhakara.github.io/senior-pwd-discount-compliance-till/) (Open MSME MSME-047). |
| No stacking a promo rate with the senior discount | *Ong v. Alcazaren*, G.R. No. E-00464, Supreme Court En Banc, 14 Oct 2026: a hotel that already gave a 20% negotiated/promotional rate need not give another 20% senior discount; the guest gets whichever is higher. [aureadalaw.com summary](https://www.aureadalaw.com/post/sc-clarifies-senior-citizen-discounts-promotional-discounts-cannot-be-stacked-with-the-20-statutor) | Ruling 14 Oct 2026; summary read 29 Dec 2026 | **Noted, not computed.** A festival uplift raises the published rate; it is not a promotional discount. This tool computes neither discount. |

The second ruling is reported from the Supreme Court's press briefer; the full decision was not yet released when this was written, so treat the holding as indicative and verify against the released decision before relying on it.

No other rate, threshold or deadline is asserted by this tool: the uplifts and stays are the operator's own numbers.

## Install and run

Requires Go 1.25+. Standard library only — no other dependencies.

```sh
git clone https://github.com/sreenivas-sadhu-prabhakara/festival-aware-rate-suggester
cd festival-aware-rate-suggester
go run . -addr 127.0.0.1:8080 -data ./festival-aware-rate-suggester-data.json
```

Open `http://127.0.0.1:8080`. Flags:

- `-addr` — address to listen on (default `127.0.0.1:8080`, loopback only).
- `-data` — path to your JSON data file (created on first save).

Run the tests with `go test ./...`.

## Data, privacy and scope — what it does NOT do

- **Your data stays local.** The whole calendar is one JSON file at the `-data` path, readable only by its owner (written with `0600` permissions). Back it up by copying the file. The tool makes **no outbound network request of any kind** — no telemetry, no update check, no call to any booking site or channel manager.
- **It ships no festival dates.** They move every year; the calendar is yours to fill from your own sources.
- **It is a suggestion, not a price.** Judge every figure against your own occupancy, competitors and costs. It sets, publishes and pushes nothing.
- **It applies no statutory discount or tax** (senior/PWD discount, VAT, GST, local taxes). See the table and the sibling tools.
- **It does not sync between devices.** One file, one machine; move it by copying the file or exporting the CSV.
- Money is held in integer minor units (centavos/paise), never binary floats; rounding is half-away-from-zero and shown in the interface.

## Licence

MIT — see [LICENSE](LICENSE).
