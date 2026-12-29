---
name: phase-review
description: Use when an implementation phase is finished and the owner wants evidence before accepting it.
argument-hint: "[base-commit]"
disable-model-invocation: true
---

# Phase review

Collect evidence that lets the owner accept or reject the phase. `AGENTS.md` holds the rules and `docs/ARCHITECTURE.md` the design. This file only describes the review, and `AGENTS.md` wins if they disagree.

The result is a report. Findings stay unfixed, and the next phase stays unstarted, until the owner decides.

## 1. Fix the scope

The phase is `<base-commit>..<head>`, where `<head>` is the commit that is current when the review starts. Without an argument, derive the base from the git log and the current state in `AGENTS.md`, and say which commit you chose. List uncommitted changes as not reviewed.

Other sessions may commit during the review. Pin `<head>` first, then read, run and change code only in a temporary clone of that commit:

```bash
head=$(git rev-parse HEAD) && review=$(mktemp -d) && git clone -q . "$review/repo" &&
  git -C "$review/repo" checkout -q --detach "$head" &&
  echo "pinned $head" && echo "clone  $(git -C "$review/repo" rev-parse HEAD)" && echo "$review/repo"
```

Stop if the two hashes differ. Use the printed path for every later command, and delete the clone at the end.

Run the full test suite there once, before anything else. If it fails, report the failing tests and their output as the baseline failure, delete the clone and stop. Skip all later steps, because a mutation proves nothing when the suite already fails.

## 2. Map rules to evidence

For each rule in `AGENTS.md` that this phase implements or could break, find the code that enforces it and the test that would fail without it. Read the test. Its name is not evidence.

## 3. Check the architecture

Compare the diff with the sections of `docs/ARCHITECTURE.md` and the entries of `DECISIONS.md` that it touches, in both directions: documented but missing or different, and built but not documented.

## 4. Look for missing failure cases

Start from the critical scenarios in `docs/ARCHITECTURE.md` that this phase makes testable. Then follow each state change and external call in the diff: what if it fails, times out, happens twice, happens at the same time as another, or the process dies right after it? Report a case when a rule or document promises a behaviour and no test covers it. Reproduce a suspected bug with a temporary test in the clone.

## 5. Mutate the critical invariants

Choose at most five invariants from step 2 where a silent break would do the most harm. Start with those whose test is missing or looks weak. Skip input limits, formatting and anything the phase did not touch. For each one, in the clone:

1. Make the smallest change that breaks the invariant and still builds.
2. Run only the test from step 2. It must fail on its assertion. A build, format or setup error proves nothing.
3. If there is no such test, or it passes, run the full suite. If that passes too, the mutation survived, and that is a finding.
4. Restore the clone with `git checkout -- . && git clean -fdq` before the next one.

## 6. Report

Reply with these parts, in this order:

1. **Verdict:** ready to accept, or not, with the reason in one sentence. It is not ready if the suite fails, a rule is broken or a mutation survived. Name the pinned commit range and the test result.
2. **Evidence:** one row per rule from step 2.

   | Rule | Enforced at | Test | Proof |
   |---|---|---|---|
   | short name | `file:line` | test name, or none | mutation caught, mutation survived, read only, or no test |

3. **Findings:** most severe first. Each has a `file:line`, the rule or document section, a concrete failure, and the smallest fix.
4. **Not verified:** what you did not run or could not check.
