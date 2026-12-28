# Design philosophy

This action reflects the state of GitHub pull requests in Asana. Its purpose is to show in Asana the current state of a pull request and who acts next.

People act on what they see in Asana. A short delay is fine, but work stops when something wrong stays there. So what matters most is that **Asana eventually matches the current state of GitHub**.

## Principles

```mermaid
flowchart LR
    Event[Event] -->|triggers| Run[Run]
    GitHub[(GitHub)] -->|current state| Run
    Run -->|writes| Asana[(Asana)]
```

- **Only GitHub holds the correct state.** The sync goes one way, from GitHub to Asana. The action keeps no state of its own.
- **An event is only a trigger.** Runs may start in any order, fail, or be re-run. A run takes only its target from the event and writes the current state of GitHub. The final result is then the same in whatever order the runs happen and however often they repeat.
- **Records of what happened are the exception.** A review comment is added from the content of the event and is never updated.
- **A subtask shows whose turn it is.** Each reviewer has one subtask. Its assignee and completion follow the current state of GitHub. The requester is the author of the pull request, or its assignee when the author is a bot.

```mermaid
flowchart TD
    A{Is a review requested?} -->|Yes| R[Reviewer's turn]
    A -->|No| B{Is the latest review an<br>approval without comments?}
    B -->|Yes| D[Complete]
    B -->|No| Q[Requester's turn]
```

These principles assume that runs for the same pull request do not overlap. The workflow ensures it with `concurrency` and `queue: max`.

## Priorities

1. Eventual correctness
2. Simplicity
3. Light processing
4. Immediacy and completeness

The first three come before the fourth, so the action currently accepts these limits. They are trade-offs, not rules. Reconsider one when it causes a real problem.

- A change that a run failed to write is written by a re-run or by the next event for the same target. There is no periodic sync.
- The action trusts the state that GitHub returns. An outdated response right after a change is possible in theory, but it has not been observed.
- Manual changes in Asana are not detected and may be overwritten.
- Some changes, such as a merge, are not reflected in subtasks.
- A re-run adds the same review comment again.

## Questions to ask before a change

- Does the person who acts next need to see it?
- Does the state come from GitHub, not from the event?
- Is the resulting state the same when runs change order or run twice?
- Does it avoid adding rules for rare cases?
