# GitHub Asana Request Review Action

[![CI](https://github.com/keitap/github-asana-request-review-action/actions/workflows/test.yml/badge.svg)](https://github.com/keitap/github-asana-request-review-action/actions/workflows/test.yml)

This GitHub Action integrates your GitHub pull requests with Asana. When a reviewer is assigned to a pull request, this action creates a corresponding code review subtask in an Asana task. The Asana task is specified in the pull request description.

## Features

- **Automatic Subtask Creation**: Creates an Asana subtask for code reviews when a reviewer is assigned on GitHub.
- **User Mapping**: Maps GitHub users to Asana users.
- **Task Updates**: Adds a separate comment for each PR to the Asana task, with a link to the PR, changed file counts, and labels, and keeps it in sync with the PR's current state on GitHub. The comment starts with the PR's state in GitHub's colors: 🟢 Open, ⚪ Draft, 🟣 Merged, or 🔴 Closed. The comment is pinned while the PR is open. Merging or closing the PR unpins it and keeps it in the activity feed. Reopening the PR pins it again.
- **Review Updates**: Posts each submitted review on the reviewer's subtask and assigns the subtask back to the requester, unless GitHub still requests a review from that reviewer. An approval without a review body or line comments completes the subtask; any other review reopens it, and re-requesting the review reopens it and assigns it to the reviewer again. Set `complete_subtask_on_approve: false` to leave the subtask open.
- **Business Day Calculation**: Sets a due date for the review subtask, skipping weekends and holidays.

## Workflow

1.  **Create an Asana Task**: Before creating a pull request, you should have an Asana task for the feature or bug fix.

    ![](./res/feature_task.png)

2.  **Create a Pull Request**: When you create a pull request on GitHub, paste the URL of the Asana task into the pull request description.

    ![](./res/pull_request.png)

3.  **Assign a Reviewer**: Assign one or more reviewers to the pull request.

4.  **Subtask Created in Asana**: The action will automatically create a subtask in the Asana task for each reviewer. The subtask will be assigned to the corresponding Asana user and will contain details about the pull request.

    ![](./res/feature_task_assigned.png)
    ![](./res/codereview_subtask.png)

## Usage

To use this action in your workflow, you need to add a step to your workflow file (e.g., `.github/workflows/main.yml`).

### Inputs

-   `config` (optional): Settings shared by several repositories, as YAML in the format of the configuration file. The configuration file is merged over them. See [Sharing Settings Across Repositories](#sharing-settings-across-repositories).
-   `config_path` (optional): The path to the configuration file. Defaults to `.github/github-asana-request-review.yml`.

### Secrets

-   `ASANA_TOKEN`: Your Asana Personal Access Token.
-   `GITHUB_TOKEN`: The default GitHub token provided by GitHub Actions.

### Example Workflow

```yaml
name: Asana Integration

on:
  pull_request:
    types:
      - opened
      - closed
      - reopened
      - converted_to_draft
      - ready_for_review
      - edited
      - synchronize
      - review_requested
      - review_request_removed
      - labeled
      - unlabeled
  pull_request_review:
    types:
      - submitted

concurrency:
  group: ${{ github.workflow }}-${{ github.event.pull_request.number }}
  cancel-in-progress: false
  queue: max

jobs:
  asana-integration:
    runs-on: ubuntu-latest
    permissions:
      contents: read
      pull-requests: read
    steps:
      - name: GitHub Asana Request Review Action
        uses: keitap/github-asana-request-review-action@v2
        with:
          config_path: '.github/github-asana-request-review.yml'
        env:
          ASANA_TOKEN: ${{ secrets.ASANA_TOKEN }}
          GITHUB_TOKEN: ${{ secrets.GITHUB_TOKEN }}
```

The action needs `contents: read` to read the configuration file, and `pull-requests: read` to read the pull request and its reviews.

### Running Events One at a Time

Keep the `concurrency` setting of the example. It queues the runs for each pull request, and the action relies on it: see [Design philosophy](docs/design.md). When runs for the same pull request overlap, the action may create two comments or two review subtasks. It unpins the extra comment at the next event. With two review subtasks for one reviewer, later runs fail until you delete one of them.

Keep `queue: max` too. With the default `queue: single`, a new run cancels the run that is waiting, and the event of the canceled run, such as a submitted review, is lost. Queued runs may start in any order. The action reads the current state of the pull request, so a run that starts late does not overwrite a newer state.

### Limitations

The action finds the comment for a pull request on the Asana task linked in the current description, by the pull request's URL. The comment stays pinned in these cases; unpin it in Asana:

-   The description no longer links the Asana task, or links another task. The comment on the previously linked task is not updated.
-   The repository is renamed or transferred. The pull request's URL changes, so the action creates a new comment and new review subtasks.
-   A pull request with a merge conflict is closed without merging. GitHub does not run `pull_request` workflows for such a pull request.

## Configuration File

The action is configured via a YAML file. By default, it looks for `.github/github-asana-request-review.yml`. The file is optional when the `config` input is given and `config_path` is left at its default. A key written without a value, such as `due_date:`, is ignored, and so is an entry of `accounts` or `holidays` without one. A key written twice is an error.

Here is an example of the configuration file:

```yaml
# Number of business days until the review is due.
due_date: 1

# Complete the review subtask when the reviewer approves without a review body or line comments.
complete_subtask_on_approve: true

# A list of holidays to exclude from due date calculations.
# Format is YYYY-MM-DD.
holidays:
  "2024-01-01": true
  "2024-12-25": true

# Mapping of GitHub usernames to Asana User GIDs.
# You can get the GID of an Asana user from the Asana API or by looking at the URL in Asana.
accounts:
  github-username1: "1234567890123456"
  github-username2: "2345678901234567"
```

### Configuration Options

-   `due_date` (integer): The number of business days to add to the current date to set the due date for the review subtask. Defaults to `1`.
-   `complete_subtask_on_approve` (boolean): Completes the review subtask when the reviewer approves without a review body or line comments, and reopens it on any other review. Defaults to `true`. When `false`, the action does not change whether a subtask is complete, except that re-requesting a review reopens it.
-   `holidays` (map): A map of dates in `YYYY-MM-DD` format to `true` (a holiday) or `false` (a business day, even on a weekend). Holidays are excluded when calculating the due date.
-   `accounts` (map): A map where the keys are GitHub usernames and the values are the corresponding Asana User GIDs. This is used to assign the subtask to the correct user in Asana. A user mapped to `""` is treated like a user who is not listed, as one without an Asana account.

### Sharing Settings Across Repositories

To keep one set of settings for many repositories, put them in a reusable workflow in one repository and pass them in the `config` input. Each repository calls that workflow and keeps only its differences in its own configuration file.

The reusable workflow, for example `.github/workflows/asana-request-review.yml` in `your-org/shared-workflows`:

```yaml
name: Asana Integration

on:
  workflow_call:

jobs:
  asana-integration:
    runs-on: ubuntu-latest
    concurrency:
      group: asana-integration-${{ github.repository }}-${{ github.event.pull_request.number }}
      cancel-in-progress: false
      queue: max
    steps:
      - name: GitHub Asana Request Review Action
        uses: keitap/github-asana-request-review-action@v2
        with:
          config: |
            due_date: 1
            holidays:
              "2027-01-01": true
              "2027-01-04": true
            accounts:
              alice: "1234567890123456"
              bob: "2345678901234567"
        env:
          ASANA_TOKEN: ${{ secrets.ASANA_TOKEN }}
          GITHUB_TOKEN: ${{ secrets.GITHUB_TOKEN }}
```

The workflow in each repository:

```yaml
name: Asana Integration

on:
  pull_request:
    types:
      - opened
      - closed
      - reopened
      - converted_to_draft
      - ready_for_review
      - edited
      - synchronize
      - review_requested
      - review_request_removed
      - labeled
      - unlabeled
  pull_request_review:
    types:
      - submitted

jobs:
  asana-integration:
    permissions:
      contents: read
      pull-requests: read
    uses: your-org/shared-workflows/.github/workflows/asana-request-review.yml@main
    secrets: inherit
```

-   A reusable workflow cannot declare the events that trigger it, so each repository lists them.
-   `secrets: inherit` passes `ASANA_TOKEN` to the reusable workflow.
-   Each repository sets `permissions`, because a reusable workflow cannot raise the permissions that its caller gives it.
-   If the repository that holds the reusable workflow is private, allow other repositories to use it under **Settings** > **Actions** > **General** > **Access**. See [Sharing actions and workflows with your organization](https://docs.github.com/en/actions/how-tos/reuse-automations/share-with-your-organization).
-   An organization variable can hold the settings instead: `config: ${{ vars.ASANA_REQUEST_REVIEW_CONFIG }}`.
-   The values passed in `with:` appear in the workflow run logs, so anyone who can read the logs can see the shared settings.

`.github/github-asana-request-review.yml` in one of the repositories:

```yaml
due_date: 2
holidays:
  "2027-01-04": false
accounts:
  bob: ""
  carol: "3456789012345678"
```

The configuration file is merged over the `config` input:

-   A setting in the file replaces the one in the input, even when it is `false` or `0`. A setting the file leaves out, or writes without a value, keeps its value from the input.
-   `accounts` and `holidays` merge entry by entry. The file adds entries and replaces the entries it shares with the input.
-   To drop a shared entry in one repository, map the user to `""` (no Asana account) or the date to `false` (not a holiday). An entry without a value, such as `bob:`, does not drop it.

In the repository above, reviews are due in 2 business days, 2027-01-01 is the only holiday, alice and carol have Asana accounts, and bob has none.

The action logs the settings that the file replaces, such as `repository config overrides: ["accounts.bob" "due_date" "holidays.2027-01-04"]`, and warns about keys it does not know in the input or the file.

## Contributing

Contributions are welcome! If you find a bug or have a feature request, please open an issue. If you want to contribute code, please open a pull request.

For more details on the project architecture and development, please see the [DeepWiki page](https://deepwiki.com/keitap/github-asana-request-review-action).

To build the action locally, you will need Go installed. You can run the tests with `make test`.

## License

This project is licensed under the [MIT License](LICENSE).
