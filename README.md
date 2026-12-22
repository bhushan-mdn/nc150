# nc150 local tracker

A small, local-only Go app for tracking practice progress and printing the same catalog as a compact review sheet.

## Run

```sh
go run .
```

Open <http://127.0.0.1:8080>. The server binds to loopback by default and does not expose itself to your LAN or the internet.

## Data and backup

Progress is saved to `~/.local/share/nc150/progress.json` on macOS/Linux. Override the directory with `NC150_DATA_DIR` if you want to keep it somewhere else. Use **Export progress** in the app to download a JSON backup.

The app embeds the existing problem catalog and its LeetCode ID cross-reference. Progress records are stored separately, so updating statuses does not modify the catalog.

## Printing

- **Print full list** shows all catalog problems and current statuses.
- **Print review queue** shows only problems currently marked Review.
- The nc150 print view is split into two landscape pages with left and right tables for duplex printing; shorter selected lists fit onto one page when possible. In the print dialog, enable two-sided printing and verify the flip setting with a test sheet.
- **Print all prep** combines the 150 DSA problems, two supplemental DSA exercises, and all 20 LLD/HLD/behavioral exercises into a compact two-page landscape packet.

Both views use the same catalog and progress file as the app.

## Notes

- Statuses: New, Attempted, Solved, Review. Changing a status saves it immediately.
- The 28 supplied core problems are pre-marked Solved. The five Block B additions are pre-marked Solved and starred; all Focus 70 members are starred as well. Stars remain editable per problem.
- The general Binary Tree LCA (#236) is shown as a solved supplemental item; it is outside the canonical 150 count.
- The Interview Prep area includes 5 Go LLD, 8 HLD, and 7 behavioral prompts, with separate track views and printing. Their status/history is stored alongside DSA progress but counted separately; the source list is `design-checklists.json`.
- Use **+ attempt** to log an attempt without writing a note. Solving an item schedules a first review for the next day; completed reviews advance through 3, 7, 14, and 30-day intervals. Attempts, status changes, and completed reviews appear in each item’s recent history.
- Star controls add/remove problems from Focus 70, so its membership can be edited directly in the DSA list.
- The DSA view defaults to the starred `Focus 70`; `nc150 context` shows the full list. Progress is shared across views. `practice-lists.json` defines list memberships (the Blind 75 definition is retained but no longer shown in navigation).
- Problem names link to LeetCode. Known Premium items also show a link to Walkccc, a community-maintained solution reference that does not require a LeetCode account; it is a reference, not an online judge.
- The web theme defaults to dark and can be toggled. The dedicated print page remains light and monochrome.
- The DSA view has a topic sidebar with per-topic completion bars, anchor navigation, compact problem rows, and inline icons.
- Tailwind CSS and daisyUI are compiled locally; the app serves the generated stylesheet without a CDN.
- Rebuild the stylesheet after changing template classes with `npm install && npm run build:css`. Node is only needed for development; the Go app embeds the generated CSS.
- No external services or runtime dependencies are required.
- The app has no authentication because it is intended for local use. Do not bind it to a public interface or expose it through a tunnel without adding appropriate access controls.
- Run tests with `go test ./...`.
