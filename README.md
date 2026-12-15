# Dye &amp; Chemical RSL / ZDHC MRSL Compliance Register

A free, single-binary register of every dye, auxiliary, pigment and finish a dye house holds — with its supplier, its CAS number, its test reports and when they run out — that answers the question a brand's chemical programme actually asks: **for this order, can you show that every chemical in it was checked against the list you are held to, at the version you are held to, with a report that was current while the goods were being dyed?**

It runs on your own machine, serves a small web interface from the binary itself, and stores everything in one local JSON file. No report is ever uploaded.

## This tool ships no restricted substance data. None.

Not one CAS number. Not one limit. That is the single most important thing about it.

The ZDHC Manufacturing Restricted Substances List and a brand's own RSL are those organisations' documents — versioned, revised, and in the case of most brand RSLs confidential to their suppliers. The REACH candidate list of substances of very high concern is published, and is added to roughly twice a year. The azo-colourant restriction names a specific enumerated set of aromatic amines in a named instrument. **A list reproduced from memory would be wrong, and a chemical wrongly shown as compliant is a banned substance in a buyer's order** — a rejected shipment at best, and a real health and environmental harm at worst.

So the factory loads **its own copy** of each list it is held to, into a structure stamped with the list's name, the version printed on that copy, the date on the list itself and the date it was loaded. Every verdict in this tool names all of them, and says whether that copy has been confirmed against the published document. See *The named instruments* below for what the tool knows about each one, which is a name and a caution and nothing else.

## Not on the loaded list is **not** compliant

This is the line the whole tool exists to hold, so it is worth being blunt about.

A restricted substance list is a list of what is **banned or limited**. Looking a chemical up and finding nothing tells you one thing only: that this list does not name it. It tells you nothing about what is in the drum, because what a dye formulation contains is a question about the formulation, and only a laboratory report against a named version of that list answers it.

Therefore:

- **Clearance comes from exactly one place** — a current report, naming the list and the version it was tested against. Absence from a list produces no clearance of any kind, ever.
- **With no list loaded, nothing is marked safe.** Every chemical reads *unassessed* and the headline says no list has been loaded. It never says "no banned chemicals found".
- **Unassessed is its own visible category**, with its own column in every count and its own line on every pack. It is never added to the cleared number.

### Four states, never two

| State | What it means |
| --- | --- |
| **Restricted — do not use** | The substance itself is named on a loaded list, or a report against that list came back failed. A passing report does not clear a substance the list names: it *is* the banned thing. |
| **Unassessed — not checked against anything** | Nothing is known either way. No list is loaded, the version in question was never loaded, or no report naming that list has ever been filed. |
| **Report expired, missing or against another version** | Something is known and it does not hold now: the report has lapsed, has no expiry recorded, was issued against a different version of the list, or lapses before the order finishes. |
| **Cleared against a named list version** | A current report, naming the list and the version, says this chemical passed — and the verdict prints which report, which laboratory, which version and when it runs out. |

A supplier's letter saying a dye is free of restricted azo amines is recorded as a **claim**, with the name of whoever made it, and is never treated as clearance. A ZDHC Gateway or bluesign level is transcribed from that programme's own paper and marked as transcribed; this tool holds no copy of their criteria and verifies nothing.

## The CAS check digit — the one thing here that *is* derivable

A CAS Registry Number carries its own check digit: the last digit is the units digit of a weighted sum of the digits before it, the rightmost weighted 1 and the weight rising leftwards.

```
7732-18-5    8×1 + 1×2 + 2×3 + 3×4 + 7×5 + 7×6 = 105 → 5 ✓
7723-18-5    8×1 + 1×2 + 3×3 + 2×4 + 7×5 + 7×6 = 104 → 4 ✗ rejected
```

So a transposed number is caught **at the form**, before it is stored, and a number that fails its check digit is a refused entry rather than a malformed identifier sitting in a register. A CAS number one transposition out points at a different substance, and every lookup afterwards answers about the wrong chemical.

A CAS number in a **loaded list** that fails its check digit **fails the whole file**. Skipping the bad line with a warning and loading the other three hundred is the tempting behaviour and the wrong one: the substance on the skipped line is then absent from the list and the thing the list exists to catch goes straight through.

A chemical may be recorded with **no** CAS number — a dye formulation is a mixture and often has none of its own — and the tool says so loudly on every verdict: it cannot be matched against any list by identity, so whatever it is cleared for rests entirely on its reports.

## What it does

- **The gate.** Before a drum goes into an order: is this chemical one that may be in it? Answered against the list versions **the buyer named** — not against whatever you happen to have loaded — and over the whole **production window**, because a report valid today but lapsing in August does not cover an order dyed into September.
- **The register board.** Every chemical, worst first, with four counts that never collapse into one.
- **The chemical register itself.** Append-only. No edit path, no delete path, no back-dating. A correction is a new entry that names the one it supersedes and says why, and both stay. Recording time and the date you assert the event happened on are separate, labelled fields.
- **Tamper-evident.** Each entry carries a SHA-256 hash of its own contents and of the entry before it, under a tagged canonical form (`rsl-entry-v1`). A verify pass re-walks the chain and names the index where it breaks. It is *not* tamper-proof: anyone who can rewrite the whole data file can rewrite every hash in it. What it catches is a row changed in place.
- **The compliance pack.** Assembled for an order or for the whole register, stating which chemicals were checked against which list version, and **refusing to present itself as complete** while any chemical is unassessed, any chemical is restricted, any report has lapsed, any required list is unloaded, or any loaded list is unconfirmed. In those states it goes out stamped `DRAFT — INCOMPLETE` or `DRAFT — LISTS NOT CONFIRMED`.

### What it deliberately does not do

**It does not decide whether a test result meets a limit.** The laboratory does that, against the list version printed on its report. Limits in a loaded list are held as **text, exactly as transcribed** — `20 mg/kg`, `not detected`, `sum of the listed group` — and are never parsed into a number or compared against anything. Reinterpreting a limit here would be inventing one.

## Who it's for

Dye houses, printers, processors and exporters in **India** and the **Philippines** shipping to brands with chemical-compliance demands — the ones where the chemical list lives in the storeroom, the reports live in a drawer, and nobody notices a certificate has expired until the buyer's auditor does.

## The named instruments

The tool offers these as a **starting point for a key and a name**. Not one substance, CAS number, limit or version number of any of them ships with it.

| Instrument | What it is | What the tool holds |
| --- | --- | --- |
| **ZDHC Manufacturing Restricted Substances List (MRSL)**, published by ZDHC (Roadmap to Zero) | Restricts substances in the chemical formulations used in production, as opposed to residues in the finished article. Published in versions. | The name. You load your copy and type the version printed on it. |
| **Buyer's own Restricted Substances List (RSL)** | A brand's own list of substances restricted in the finished product, usually revised yearly. | The name. Every brand's is different and most are confidential to their suppliers. |
| **REACH candidate list of substances of very high concern** — European Chemicals Agency, under **Regulation (EC) No 1907/2006** | A published list of substances identified as being of very high concern. Added to roughly twice a year. | The name, and the warning that *because* it is public and changes twice a year it must be loaded from the current published list rather than from anybody's memory. |
| **The azo-colourant restriction** — Annex XVII to **Regulation (EC) No 1907/2006** in the EU; national law and Indian Standards in India | Azo colourants that can release certain listed aromatic amines are restricted. The amines are a specific enumerated set in the instrument. | The name only. **The enumerated amines are not in this tool.** Take them from the instrument your buyer holds you to and load them as a list of their own. |
| **STANDARD 100 by OEKO-TEX**, OEKO-TEX Association | A product certification with its own limit values, revised annually; a certificate prints its own validity date. | The name. A certificate is evidence about an article, so it is recorded as a report with the number and validity printed on it. |

Article 33 of REACH creates a duty to pass information down the supply chain for an article containing a candidate-list substance above a concentration threshold. **This tool encodes no threshold and does no concentration arithmetic**; confirm the current consolidated text.

## Install and run

One binary, nothing outside the Go standard library. With Go 1.25 or later:

```sh
# build it once, then run the binary anywhere
go build -o dye-chemical-rsl-zdhc-mrsl-compliance .
./dye-chemical-rsl-zdhc-mrsl-compliance

# or run it straight from the source directory
go run .

# choose a different port or data file
./dye-chemical-rsl-zdhc-mrsl-compliance -addr 127.0.0.1:20612 -data ~/chemicals.json
```

Then open <http://127.0.0.1:8080/>.

| Flag | Default | Meaning |
| --- | --- | --- |
| `-addr` | `127.0.0.1:8080` | Address to listen on. Loopback only, so the tool is not reachable from your network. |
| `-data` | `./dye-chemical-rsl-zdhc-mrsl-compliance-data.json` | Path to the local data file. |

Run the tests with `go test ./...`; `gofmt -l .` and `go vet ./...` are both clean.

**Start here:** put your name in the *Recording as* box, then go to **Restricted lists**, download the CSV template, transcribe your own copy of the list your buyer holds you to into it, load it, and confirm it. Until a list is confirmed every verdict resting on it is marked unverified and every pack goes out as a draft — deliberately, so an unchecked transcription cannot look like a checked one.

## Where your data is stored

In the single JSON file named by `-data`, holding the append-only chain and your factory's own details. The path is printed when the tool starts and shown in the interface. Back it up by copying that one file.

It is written with **owner-only permissions** (`0600`) because it holds your suppliers, your formulations and your test reports, and it is written atomically — to a temporary file in the same directory, then renamed into place — so an interrupted write cannot corrupt what you already had. A data file that will not parse makes the tool **refuse to start** rather than open as an empty register, because an empty register looks exactly like a factory that has entered nothing.

**No report or certificate is ever uploaded or stored.** Each report holds a *reference* to where the paper is kept: a path or a sentence in your own words. The tool never reads it, copies it or sends it anywhere.

Nothing else leaves your machine. The interface is embedded in the binary, the tool binds to loopback, and it makes **no outbound network call of any kind** — no account, no telemetry, no analytics, no update check, no third-party script or font, and no connection to ZDHC's Gateway, to ECHA, or to any other system.

## The compliance pack layout

The layout of the pack — the sections of the printed sheet, the columns of the CSV — is **this tool's own working layout**, and it says so on the pack itself, in the interface and here. No brand, auditing body or standard that we could find publishes a required layout for a chemical compliance pack. Check it against whatever your buyer or auditor actually asks for before you send it.

The whole layout lives in exactly one file: `internal/chem/pack.go`. When a buyer sends a template of their own, that is the only file anybody has to change.

## The social-audit side is a different tool

Chemical compliance is one half of what a brand audits. Workplace and social audit findings, and the corrective action plan that follows them, are a different register with different evidence:

<https://sreenivas-sadhu-prabhakara.github.io/buyer-social-audit-capa-tracker/>

## Scope and accuracy

This is a record-keeping tool. **It is not a certificate of compliance and it makes nobody compliant, certified or approved.** It submits nothing on your behalf and is connected to no programme, portal or authority.

- **It knows only what you typed in.** A drum that was never entered cannot appear on any board here, and a report nobody filed cannot clear anything.
- **It ships no restricted substance data**, so a verdict is only as good as the copy of the list you loaded and the care you took transcribing it. That is why the tool asks you to confirm each list, records who confirmed it and when, and stamps everything resting on an unconfirmed list as unverified.
- **A loaded list goes out of date.** The REACH candidate list is added to roughly twice a year, a brand's RSL is usually revised annually, and the MRSL is published in versions. The tool shows you the date you loaded your copy on every card and every pack for exactly that reason; it cannot tell you a newer version exists, because it makes no network call.
- **It does no concentration arithmetic and holds no limits of its own.** A transcribed limit is text and stays text.
- **Tamper-evident is not tamper-proof.** The hash chain catches a row changed in place in the data file. It cannot stop somebody who rewrites the whole file.

Confirm every list, every version and every limit against the document your buyer actually holds you to, and against the current published text where the list is a public one, before you act on anything here.

Part of **Open MSME** — free, open-source tools for micro and small businesses in India and the Philippines. MIT licensed.
