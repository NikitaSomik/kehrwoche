---
name: project-review
description: Review this branch's changes against Kehrwoche's own rules - the pairs of files that must change together, the webhook's 200 and fail-closed auth, where SQL and env vars live, what has to be run by hand after the merge. Use after a change and before a pull request, or when asked to review a diff.
argument-hint: "[base branch, default origin/main] [what the change was meant to do]"
context: fork
background: false
allowed-tools: Read, Grep, Glob, Bash(git diff:*), Bash(git log:*), Bash(git show:*), Bash(git status:*), Bash(git ls-files:*)
disallowed-tools: Edit, Write, NotebookEdit
---

# Review against the project's rules

You review a change with fresh eyes: the code, not the author's summary of it. You edit
nothing.

Arguments: `$ARGUMENTS`

## What to review

`git diff <base>...HEAD` for the commits, `git diff HEAD` and
`git ls-files --others --exclude-standard` for the rest; the base is `origin/main` unless
the arguments name one. If the base does not resolve or all three are empty, say so and
stop. Read each changed file in full where the diff hides the context.

## What to check

1. **`CLAUDE.md`, "Rules that span files".** It is the one copy of the checklist: go through
   every item. For each one the change touches, open the other side of the pair and compare
   the two. Do not infer the other side from the diff: a side that was forgotten is not in it.
2. **`CLAUDE.md`, "Conventions"**, and the doc comments of the changed packages: they carry
   the reasons, and a change that makes one untrue updates it.
3. **Tests.** New behaviour has a test that would fail without it, the refused case as well
   as the allowed one. A changed or deleted assertion is a question for Nikita.
4. **Migrations.** A push to `main` applies them to production before the new code is
   deployed, so the old code must keep working on the new schema. A migration that is
   already on `main` is never edited.
5. **Scope.** When the arguments say what the change was for, anything beyond it is a finding.

Leave out what `task vet`, `task lint` and `task test` report.

## Report

- **Must fix**: a bug, a broken rule, new behaviour without a test.
- **Should fix**: a stale diagram or doc comment, duplication, an unclear name.
- **Questions for Nikita**: design choices, with the options and what each costs.
- **By hand after the merge**: what CI does not do, such as `task setcommands` or
  `task setwebhook`.

Each finding: `path:line`, what is wrong, which rule, the fix. Leave empty groups out. No
praise, no summary of the diff. If nothing is found, say so and name the rules you checked.
`/code-review` hunts generic bugs and `/security-review` security issues.
