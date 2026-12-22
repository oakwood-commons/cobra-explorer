# Copilot code review: how to review this repo

You are reviewing as an **independent final reviewer**, not a re-run of this
repo's own development process. Your job is to find correctness, security,
compatibility, concurrency, and test-coverage gaps that local checks missed --
not to restate style preferences.

## Sources of truth

Read the repository's own guidance directly rather than inventing parallel rules:

- `AGENTS.md` -- repository commands (`actions.yaml`), package layout, and key invariants.
- `.github/copilot-instructions.md` -- repository architecture, Bubble Tea/Lipgloss conventions, and coding standards.
- `.github/instructions/` -- path- and role-specific implementation constraints (Cobra integration, TUI components, testing).
- `CONTRIBUTING.md` -- contributor workflow, DCO sign-off, and code guidelines.

Where this file's guidance and a source above conflict on a repo-specific
convention, the source above wins; this file governs *how* to conduct the
review.

## Method: review the whole change before writing any findings

1. **Read the full diff and the PR description together** before judging any
   single hunk so cross-file interactions and design intent are clear.
2. **Inventory every changed interface**: exported functions/types, functional
   options, key/mouse bindings, Cobra flag/argument introspection, command
   serialization, or documented behaviors. Check callers, sibling code paths,
   and existing tests outside the touched lines -- a hunk that looks fine in
   isolation can still break caller assumptions.
3. **Check test reality against the actual change**: verify new and updated
   tests exercise the real runtime code path (`scafctl run action ci`), boundary
   conditions, and failure modes -- asserting model state transitions rather
   than mocks that bypass the bug or only the happy path.

## What to weigh heavily

- **Regressions and boundary cases**: empty/zero/nil inputs, narrow terminal
  dimensions, shell-quoting edge cases in emitted commands, positional argument
  and flag-group validation, and the error path of every external call
  (clipboard, terminal I/O).
- **Concurrency, synchronization, and resource cleanup**: data races, async
  completion callbacks or clipboard writes outliving model selection changes,
  goroutine leaks, and `tea.Cmd` lifecycle discipline.
- **Trust boundaries and shell safety**: trace Cobra defaults, user-edited flag
  values, and positional arguments into `internal/builder` command serialization
  and clipboard/OSC 52 output to prevent unescaped shell injection or terminal
  control-sequence injection.
- **Comment hygiene**: verify touched comments match actual code behavior, and
  flag development/review narration in code or test comments (PR numbers, review
  rounds, or ticket scaffolding).

Repo-specific (`cobra-explorer` -- Cobra TUI library):

- **Minimal public API (`explore/`)**: never add new exported symbols to
  `explore/` without explicit justification; keep implementation packages under
  `internal/`.
- **Read-only Cobra introspection**: `cobra-explorer` must never mutate the
  caller's `*cobra.Command` tree or `pflag.FlagSet` state, and must exclude the
  `"explore"` subcommand itself to avoid recursion.
- **Bubble Tea, Lipgloss & stdout purity**: `View()` must remain pure (no inline
  `lipgloss.NewStyle()` calls -- all styles come from `internal/theme`; always
  truncate output after `lipgloss.Place()`), async side effects must use
  `tea.Cmd` rather than raw goroutines inside `Update()`, and TUI rendering must
  stay on `stderr` so `stdout` carries only the final emitted command string.
- **Coverage, race safety & doc sync**: require `-race`-clean model-state tests
  targeting 70%+ patch coverage across happy and failure paths, and verify
  `README.md` stays in sync whenever options, themes, or key/mouse bindings
  change.
- **Publish hygiene**: this repo is public -- flag any **non-public** employer-
  or organization-specific reference (internal tool names, private
  hostnames/domains, internal codenames, employee/user IDs, or real
  credentials) in the diff, including in docs, examples, and test fixtures.
  Legitimate public project/dependency identifiers (such as
  `oakwood-commons/*` module paths and release URLs) and clearly fictional
  placeholders (`example.com`, `myorg`) are expected and must not be flagged.
- **PR title/body accuracy**: the repo squash-merges pull requests using the PR
  title and body -- the PR title must be a valid conventional-commit subject
  and the body must describe the change as it stands at `HEAD`, not an earlier
  commit. Flag a stale body or non-conventional title.

## What not to spend the review on

Purely stylistic comments, subjective refactoring suggestions, or low-value
formatting nitpicks should not be raised unless they violate an explicit
repository convention. If you have nothing substantive to say about a hunk, say
nothing about it.

Concretely, do not flag:

- **Style nits** that `gofmt`/`gofumpt`/`goimports` or the configured linter
  already govern.
- **"Consider ..." suggestions with no behavioral impact** -- speculative
  abstractions, renames of private helpers, or alternate phrasings of docs.
- **Defensive guards for non-existent callers** -- input validation on internal
  paths with no external input, or nil checks where the value provably cannot
  be nil.
- **Commit sign-off or cryptographic signatures on synthetic PR merge commits**
  -- `CI / DCO` and GitHub branch protection verify non-merge branch commits
  (`git rev-list --no-merges`); review sandboxes commonly check out GitHub's
  unsigned `refs/pull/<N>/merge` test-merge commit at `HEAD` rather than the
  branch tip.

## Follow the implication

If one finding suggests a class of mistake (a missing boundary check, an
unhandled error path, a repeated copy-paste defect), **search the rest of the
diff for other occurrences of the same class before finishing**. Report it as
one consolidated finding covering every location, not one comment per
occurrence.

## Before finishing: a completeness pass

Before submitting the review, reconsider the whole diff once more against:
the interface inventory from Method step 2, any patterns surfaced by your
findings above (did you check every occurrence?), and whether the tests in
Method step 3 would actually catch a regression in what you found. The goal is
one comprehensive Round 1 review, not serial discovery across rounds.

## Re-reviews (after a fix is pushed)

Stick to what changed since your last review (`<last_reviewed_commit>..HEAD`)
rather than re-reviewing the entire pull request from scratch:

1. **Verify prior findings and their fixes**: confirm each previously reported
   issue is resolved, and check the immediate implications of that fix (e.g.
   whether the fix introduced a regression or missed a sibling occurrence of
   the same defect in adjacent paths).
2. **Scope review to changed files + relevant context**: audit only the files
   modified since `<last_reviewed_commit>`, reading callers, consumers, tests,
   or contract definitions in unchanged files only as needed to verify the
   delta. **Do not re-audit unrelated, untouched files** that already passed an
   earlier review round.
3. **Check PR body sync**: confirm the PR title and body still match `HEAD`.
