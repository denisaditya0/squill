# Release notes template

Copy this to `docs/release-notes/<tag>.md` when preparing a release, then publish
it as the GitHub release body for that tag. The file and the published body are
kept **byte-identical** (stored with LF line endings and one trailing newline), so
either can be diffed against the other.

```markdown
<One or two sentences: what shipped and why it matters. No heading - the release
is already titled with the tag. State the compatibility guarantee here.>

## Added

- **`Symbol`** - what it does, and why it matters.

## Changed

- **`Symbol`** - what changed, and what the reader has to do about it.

## Fixed

- **`Symptom`** - the bug and what it looked like from the outside.

## Internal

- Tests, docs, refactors, CI - only what a consumer might notice.
- **Diff** - [`v0.2.9...v0.2.10`](https://github.com/denisaditya0/squill/compare/v0.2.9...v0.2.10) (7 commits).

## Upgrade notes

- The one action a reader must take before upgrading.
```

## Rules

1. **No version heading.** The GitHub Release title is the tag, so do not start the
   body with `# v0.2.10` or `## v0.2.10`.
2. **No hard wrapping.** One entry per line, however long. Wrapping prose at 80
   columns puts line breaks in the middle of sentences, and GitHub renders a lone
   newline inside a paragraph as `<br>`, so the published text breaks mid-sentence.
3. **Sections in this order:** `Added`, `Changed`, `Fixed`, `Security`,
   `Performance`, `Internal`, `Upgrade notes`. Delete the ones you do not need.
   Releases whose changelog groups changes by area (for example `0.2.0` and
   `0.1.0`) keep the grouping as `## Added: core` / `## Added: exec`.
4. **One line per change.** Bold the symbol or symptom, then ` - `, then the *why*.
   Put the detail in the clause, not in a sub-list; nested bullets are only for
   dialect helper families (`pg`, `mysql`, `sqlite`, `oracle`).
5. **Link the release, not every bullet.** A squill release is usually several
   commits and a bullet cannot be attributed to one commit reliably, so `##
   Internal` ends with a `**Diff**` entry pointing at the compare range and its
   commit count. Never invent a commit link.
6. **`## Upgrade notes` is the action, not a changelog copy.** Keep it when the
   release changes behaviour, a default, a requirement or the public API. For a
   purely additive release a single line saying so is enough: compatibility is part
   of the promise for a SQL builder.
7. **Real-engine verification is content, not a status line.** "Verified against
   PostgreSQL 16.16" belongs in `## Internal` when it backs a claim about generated
   SQL; `gofmt` / `go vet` / "tests pass" do not belong in the notes.
8. **No commit list at the bottom.** The `**Diff**` link is the reference.

## Publishing

The release object is created through the GitHub REST API (`tag_name`, `name` =
tag, `body` = this file). There is no auto-release: each release is prepared on
`main`, reviewed, and only then tagged and published.
