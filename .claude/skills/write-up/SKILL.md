---
name: write-up
description: Draft a public write-up in docs/ from the notes and numbers of a drill, a migration or a finished phase. Use when the user wants to write up, document or publish what a drill or experiment showed, or to revise an existing write-up.
---

# Write up a result

**You draft from recorded evidence; the user edits and publishes.** The write-up is part of a public portfolio, under the user's name.

## 1. Collect the evidence

- Read `docs/drills/<date>-<slug>/notes.md` and the CSV files next to it, and the scenario and the outcome expected from it in `docs/00-plan.md`.
- Recompute every outage with `.claude/skills/run-drill/probe.sh report <file.csv>`. If it disagrees with the notes, find out why before writing.
- List what is missing: a number the plan asks for, an expected result that was never written down, a surprise without an explanation. Show the user the list. Measure again or write "not measured"; never estimate, and never fill a gap from memory or from what such systems usually do.
- Ask the user what surprised them and what they would do differently, unless the notes say so. Do not invent opinions or experience for them.

## 2. Find the point

Write one sentence that says what a reader learns, with a number in it. Get the user's OK on that sentence and on the outline before drafting. If no such sentence exists, the drill may need another run rather than a write-up.

The reader runs data or AI platforms, probably on managed services, and has never seen this repo. Prefer what carries over to their systems to what is specific to k3s or these machines.

## 3. Draft

File: `docs/<NN>-<slug>.md`, with the next free number (the first is `docs/01-foundation.md`). Aim for 800 to 1,200 words:

1. **Title and result**: the finding and its main numbers, in the first paragraph.
2. **Setup**: only what is needed to judge the numbers (nodes, disks, versions, how it was measured), with a link to the config at the commit that was tested.
3. **What was broken, and what happened**: one section per step. A table of expected against measured, then the explanation.
4. **What surprised us**: including wrong expectations and mistakes. This is the part readers cannot get from documentation, so do not smooth it over.
5. **What changed**: fixes made because of the drill, linked to their commits or PRs.
6. **What carries over**, and **limits**: what this does not show.

Rules for numbers:

- Each one comes from the notes, a CSV file or a query. Link the drill folder once as the source.
- Quote no more precision than the measurement has: the probe is accurate to about 3 s.
- Say how many runs there were. One run is "in one run", not "typically".
- Keep measured results apart from explanations. If the cause was not confirmed, write "probably" and say what would confirm it.
- Check any claim about how a product behaves against its documentation, and link it.

Write plainly, in short sentences, without marketing words. Use a table for comparisons and a diagram only when the order of events is hard to follow in text.

## 4. Check

Reread the draft as someone who wants to prove it wrong, then:

- Trace every number to its source and give the user that list (number, source) in the chat, not in the document.
- No employer-internal names, systems or incidents, including "at work we…" comparisons. No secrets, tokens, tailnet name or Tailscale addresses: `grep -rnE '\.ts\.net|\b100\.(6[4-9]|[7-9][0-9]|1[01][0-9]|12[0-7])\.' docs/<NN>-<slug>.md docs/drills/<drill>` finds nothing.
- Every link works, and links to code point at a commit, not at `main`.
- `mise exec -- make ci` passes.

## 5. Publish

In the same PR as the write-up:

- `README.md`: link it, and update "Where it stands" and "Measured so far".
- `docs/00-plan.md`: tick what it completes and add a dated Status line.
- Correct any runbook that the drill proved wrong, if that is not done yet.

Merging makes it public, so the user reads the final text and merges. Posting it anywhere else is theirs too; offer a short summary for that if they want one.

Finish by telling the user: the finding in one sentence, the open gaps, and what needs their own words.
