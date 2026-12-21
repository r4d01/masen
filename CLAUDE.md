# masen

masen uses the dev-team plugin. This file tells you how to work with its agents. The product, its rules and the test commands are in the documents below.

## Documents and owners

| Document | Owner | Content |
|---|---|---|
| `docs/VISION.md` | product-manager | Problem, users, goals, non-goals, product decisions |
| `docs/ARCHITECTURE.md` | architect | Tech stack, components, project rules, test commands |
| `docs/IDEAS.md` | planner | Ideas for later features |
| `docs/feature-<name>/PLAN.md` | planner | The tasks of one feature |
| `docs/FEEDBACK.md` | none | Review findings for the product-manager and the planner |

- Change a document only through its owner.
- Read `docs/ARCHITECTURE.md` before you change code. Obey its rules and run its test commands.

## Workflow

1. **product-manager:** changes the vision.
2. **architect:** changes the architecture when a decision changes how masen is built.
3. **planner:** plans a feature on the branch `feature/<name>`.
4. **developer:** does one task on `task/<name>/<task-id>` in a worktree under `../masen-worktrees/`. It merges the task into the feature branch after the user agrees.
5. **planner:** finishes the feature. Merge features into `main` one at a time with `git merge --no-ff`. Run `git pull --ff-only` before the merge and the tests after it.
6. **release-manager:** makes a release only when the user asks.

- Use **devils-advocate** to test a document or an idea, **rubber-duck** to think a problem through and **workflow-guide** to find the next step.
- Push or release only when the user asks.

## Language

Write in ASD-STE100 Simplified Technical English. This applies to the documents, the README, the `manual/` pages, messages to the user, error messages and code comments.

- Use the approved words of the STE dictionary with their approved meaning. Use technical names and technical verbs for the domain (for example, `mount`, `sandbox`, `profile`).
- Use one word for one meaning, and one meaning for one word.
- Write procedures in the imperative, with one instruction in each sentence. A sentence in a procedure has a maximum of 20 words.
- A descriptive sentence has a maximum of 25 words. A paragraph has a maximum of six sentences and one topic.
- Use the active voice and simple verb tenses: past, present and future.
- Use articles (`a`, `the`) where possible. Do not use a noun cluster of more than three words.
- Apply these rules to new and changed text. Change an error message only with its quote in the README or `manual/` and its test.
