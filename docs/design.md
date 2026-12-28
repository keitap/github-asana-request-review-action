# Design philosophy

This action shows in Asana the current state of a GitHub pull request and who acts next.

People act on what they see in Asana. A short delay is fine, but work stops when something wrong stays there. So what matters most is that **Asana eventually matches the current state of GitHub**.

## Principles

- **Only GitHub holds the correct state.** The sync goes one way, from GitHub to Asana. The action keeps no state of its own.
- **An event is only a trigger.** Runs may start in any order, fail, or be re-run. A run uses the event only to decide what to update, and writes the current state of GitHub. A run that starts late or is repeated then does not overwrite a newer state.
- **Records of what happened are the exception.** The comment that records a review is added from the content of the event and is never updated.
- **A subtask shows whose turn it is.** Each reviewer has one subtask. Its assignee and completion follow the current state of GitHub. The requester is the author of the pull request, or the person assigned to it when the author is a bot.

```mermaid
flowchart TD
    A{Is a review requested?} -->|Yes| R[Reviewer's turn]
    A -->|No| B{Is the latest review an<br>approval without comments?}
    B -->|Yes| D[Complete]
    B -->|No| Q[Requester's turn]
```

These principles assume that runs for the same pull request do not overlap. The action relies on the `concurrency` setting of the workflow for this: see [Running Events One at a Time](../README.md#running-events-one-at-a-time).

## Priorities

1. Eventual correctness
2. Simplicity
3. Light processing
4. Immediacy and completeness

The first three come before the fourth, so the action currently accepts these limits. They are trade-offs, not rules. Reconsider one when it causes a real problem.

- A change that a run failed to write stays missing until a re-run or a later event writes it. There is no periodic sync.
- The action trusts the state that GitHub returns. An outdated response right after a change is possible in theory, but it has not been observed.
- Manual changes in Asana are not detected and may be overwritten.
- Some changes, such as a merge, are not reflected in subtasks.
- A re-run adds the comment that records the review again.

## Questions to ask before a change

- Does the person who acts next need to see it?
- Does the state come from GitHub, not from the event?
- Is the resulting state the same when runs change order or run twice?
- Does it avoid adding rules for rare cases?
