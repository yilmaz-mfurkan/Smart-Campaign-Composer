---
name: phase-review
description: Use when an implementation phase is finished and the owner wants evidence before accepting it.
argument-hint: "[base-commit] [previous-review]"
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

Stop if the two hashes differ. Use the printed path for every later command.

Run the full test suite there once, before anything else. If it fails without a failed test, for example because of Docker or the network, run it once more. If it still fails, or a test failed, report the output as the baseline failure, delete the temporary folder and stop. Skip all later steps, because a mutation proves nothing when the suite already fails.

## 2. Map rules to evidence

For each rule in `AGENTS.md` that this phase implements or could break, find the code that enforces it and the test that would fail without it. Read the test. Its name is not evidence. Only tests committed at `<head>` count.

If the owner supplied a previous review, recheck each of its findings at `<head>` and give it one status: resolved, still open, no longer applicable, or not verified. A commit message or a new test's name does not resolve a finding. A surviving mutation is resolved only when its replay in step 5 is caught. List commits after the end of that review, up to and including `<base-commit>`, as not reviewed.

## 3. Check the architecture and the contracts

Compare the diff with the sections of `docs/ARCHITECTURE.md` and the entries of `DECISIONS.md` that it touches, in both directions: documented but missing or different, and built but not documented.

Then check each contract between components that this phase uses or changes, including the side built in an earlier phase. Read both sides and compare what one assumes with what the other does: status codes and their meaning, formats and limits, timeouts and their order, retries, shared tables, and who cleans up. A test against a stand-in proves only one side.

## 4. Look for missing failure cases

Start from the critical scenarios in `docs/ARCHITECTURE.md` that this phase makes testable. Then follow each state change and external call in the diff: what if it fails, times out, happens twice, happens at the same time as another, or the process dies right after it? Report a case when a rule or document promises a behaviour and no test covers it. Reproduce a suspected bug with a temporary test in the clone. It can prove a finding, but never that a rule is tested.

## 5. Mutate the critical invariants

Choose at most five invariants from step 2 where a silent break would do the most harm. Start with those whose test is missing or looks weak. Include limits that enforce a business rule, a safety guarantee or a documented contract, and move them just past the point where the guarantee fails. Skip formatting and anything the phase neither touched nor relies on. Replays of surviving mutations from a previous review come first and do not count towards the five.

For each mutation, in the clone:

1. Start from the pinned commit. This also removes temporary tests, even staged, committed or ignored ones:

   ```bash
   git reset -q --hard <head> && git clean -fdxq && git status --short && git rev-parse HEAD
   ```

2. Make the smallest change to non-test code that breaks the invariant and still builds. `git status --short` and `git diff` must show only this change.
3. Run the test from step 2. If there is none, or it passes, run the full suite.
4. Classify the result:
   - **Caught:** a committed test failed on an assertion about this invariant. Quote the test and its message.
   - **Survived:** the full suite ran and passed, and the change really breaks the invariant.
   - **Inconclusive:** anything else, such as a build, format, setup or network error, a timeout or crash outside the assertion, an unrelated failure, a failure only in a temporary test, a run that matched no test, or a change that does not really break the invariant, for example because another layer still enforces it.

An inconclusive mutation is neither evidence nor a finding. Correct the cause, or mutate the layer that enforces the invariant, and try once more. If the failure may be chance, run the same test on the clean commit. If the second try is inconclusive too, list it under "Not verified".

After the last mutation, delete the temporary folder that holds the clone.

## 6. Report

Reply with these parts, in this order:

1. **Verdict:** ready to accept, or not, with the reason in one sentence. It is not ready if the suite fails, a rule is broken or a mutation survived, now or in a replay. Name the pinned commit range, the test result and any inconclusive mutation.
2. **Evidence:** one row per rule from step 2.

   | Rule | Enforced at | Test | Proof |
   |---|---|---|---|
   | short name | `file:line` | test name, or none | mutation caught, survived or inconclusive, read only, or no test |

3. **Previous findings:** if a review was supplied, one row per finding with its status and the proof.
4. **Findings:** most severe first. Each has a type, a severity (high, medium or low, by the harm it can do), a `file:line`, the rule or document section, a concrete failure, and the smallest fix. The type does not decide the severity:
   - **BUG:** the code breaks a rule or a documented behaviour.
   - **TEST GAP:** the code is correct, but no committed test fails when it breaks.
   - **DESIGN GAP:** the code follows the documents, but they miss or allow a harmful case.
   - **DOC DRIFT:** the code does what was decided, but a document says something else.
   - **UNVERIFIED:** a concrete suspicion you could not prove or rule out, with what would settle it.
5. **Not verified:** what you did not examine or run.
