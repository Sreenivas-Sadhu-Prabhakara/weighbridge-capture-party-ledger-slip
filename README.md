# Weighbridge Capture &amp; Party-Ledger Slip

A free, single-binary tool for foundries, forge shops and scrap-handling units that bill by weighbridge weight. It captures **gross, tare and net per vehicle** against a party and a job, prints a **weight slip**, and keeps an **append-only, tamper-evident party-wise weight ledger** reconciled day by day.

It runs on your own machine, serves a small web interface from the binary itself, and stores everything in one local JSON file. It makes no outbound network call of any kind.

Part of [Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/) — free, single-purpose, offline tools for micro and small businesses in India and the Philippines.

## What it does

A weighbridge books a lorry loaded and empty; the difference is the net weight a party is billed on and a regulator can ask you to reconcile. Written on paper slips, these are a nightmare to tie back to parties, vehicles and jobs. This tool:

- **Captures a weighing once** — party, vehicle, material/job, gross, tare. Net is gross minus tare, in whole kilograms, computed as integers and never as a binary float.
- **Prints a weight slip** for the vehicle at the gate.
- **Keeps a party-wise weight ledger** — each party's net total, in and out, replayed from the weighings still in force.
- **Reconciles a day** — the day's total net, split by direction and party, to check against the paper.

### The log is append-only and tamper-evident

- **Nothing is edited or deleted.** A mistake is fixed by a *correction* (a new entry that supersedes the old one, with a reason) or a *cancellation*. Both entries stay on the log; the original is struck through.
- **Every total is replayed, never stored**, so a correction recorded late gives the same figure as one recorded in order.
- **Each entry is sealed into a SHA-256 hash chain** (canonical form tagged `weighment-v1`). A quiet edit to a past weighing, or an entry removed from the middle, no longer matches, and the *Check the log* button re-walks the chain and names the first entry where it breaks.

## Who it's for

Foundries, forge shops and scrap-handling units in **India** and the **Philippines** that bill by weighbridge weight — where the weight is read off the indicator and written on a slip, with no computerised integration.

## The named rules it implements

Statements of law here were looked up against the sources below; confirm them against the current rules and your own certificate before you rely on them.

| Rule the tool implements | Instrument | Source (date) |
| --- | --- | --- |
| A weighbridge used for trade must carry a current Legal Metrology verification stamp; reverification is due on a fixed interval and after any repair or reinstallation | Legal Metrology (General) Rules, 2011, rule 27(2) | [ssrana.in note on verification of weights &amp; measures](https://ssrana.in/articles/verification-of-weights-measures-legal-metrology-act/) (accessed, law_check verified 22 Dec 2026) |
| Reverification intervals: 24 months for weights, capacity and length measures, tapes, beam scales, counter machines and petrol/diesel dispensers; 60 months for storage tanks; **12 months for everything else, which this tool reads as the interval for an electronic weighbridge** | Legal Metrology (General) Seventh Amendment Rules, 2025 (G.S.R. 905(E)) | [Gazette notification, 18 December 2025](https://www.simpliance.in/download/file/dXBsb2Fkcy9nb3Z0bm90aWZpY2F0aW9uL05vdGlmaWNhdGlvbiBvbiB0aGUgTGVnYWwgTWV0cm9sb2d5IChHZW5lcmFsKSBTZXZlbnRoIEFtZW5kbWVudCBSdWxlcywgMjAyNS5wZGY=) (18 Dec 2025) |

The verification interval is a **user-editable parameter** (`internal/weighbridge/params.go`, `DefaultVerificationIntervalMonths`), shown in the interface as "check current rules", because the figure for an electronic weighbridge is this tool's reading of the amendment rather than a line naming weighbridges, and it may be revised.

### Figures this tool deliberately does not ship

- **No penalty amounts.** The Jan Vishwas (Amendment of Provisions) Act 2026 replaced many first-time Legal Metrology penalties with an *improvement notice* from 1 May 2026 and changed the rest; printing a figure would be asserting something that is better read off the current notice. Verdicts are not this tool's job.
- **No money and no tax.** This tool records weights, not rupees. It computes no invoice and no GST — including the 2% GST TDS on scrap supplies in force from 1 November 2026 — because that is an invoicing tool's job and a wrong figure there would be worse than none.
- **No test-weight percentage for a verification.** The standard weights a verifier needs (one half of capacity, falling to one third or one fifth on a repeatability test, per G.S.R. 568(E) of 3 July 2026) are the verifier's calculation, not this tool's.

## Install and run

One binary, nothing outside the Go standard library. With Go 1.25 or later:

```sh
# build it once, then run the binary anywhere
go build -o weighbridge-capture-party-ledger-slip .
./weighbridge-capture-party-ledger-slip

# or run it straight from the source directory
go run .

# choose a different port or data file
./weighbridge-capture-party-ledger-slip -addr 127.0.0.1:8137 -data ~/weighbridge.json
```

Then open <http://127.0.0.1:8080/>.

| Flag | Default | Meaning |
| --- | --- | --- |
| `-addr` | `127.0.0.1:8080` | Address to listen on. Loopback only, so the tool is not reachable from your network. |
| `-data` | `./weighbridge-capture-party-ledger-slip-data.json` | Path to the local data file. |

Run the tests with `go test ./...`.

Start under **Weighbridge &amp; settings**: your business name, the weighbridge's capacity and scale division, and the date on your Legal Metrology certificate. Then record weighings.

## Where your data is stored

In the single JSON file named by `-data`, holding your settings and the whole append-only log. The path is printed when the tool starts and shown in the interface. Back it up by copying that one file.

It is written with owner-only permissions (0600) and written atomically — to a temporary file in the same directory, then renamed into place — so an interrupted write cannot corrupt what you already had. An **empty or unreadable file is refused** rather than opened as a new, empty log, so a truncated file never silently loses your weighings.

**The log holds a business's own records: who weighed what, in what vehicle, when.** The file is readable by its owner and nobody else; identifiers never appear in any log line or exported filename beyond the data file itself. Nothing leaves your machine — the interface is embedded in the binary, the tool binds to loopback, and it makes **no outbound network call of any kind**.

## Scope and accuracy

- **This tool records weights; it does not verify them, bill them or make anyone compliant.** It is a capture and reconciliation aid, not a legal-metrology instrument and not an invoicing or tax tool.
- **The weight slip is this tool's own working layout, not a statutory form.** The field layout is defined in one place (the slip renderer in `web/assets/app.js`). Before using a printed slip for a tax invoice, a dispatch document or a dispute, check what your State Legal Metrology rules and your GST invoicing require, and add the fields they prescribe.
- **The verification interval is a figure to confirm.** The 12-month default is this tool's reading of the 2025 amendment for an electronic weighbridge; your inspector's certificate governs, and the interval is editable.
- It knows only what you typed in: a weighing you did not record cannot appear, and a weight typed wrongly stays wrong until you correct it — which leaves a trace, never a silent change.

MIT licensed.
