package githubasana

import (
	"fmt"
	"html"
	"log"
	"regexp"
	"sort"
	"strings"

	"bitbucket.org/mikehouston/asana-go"
	"github.com/google/go-github/v74/github"
)

const signature = "#github-asana-request-review"

var taskURLMatcher = regexp.MustCompile(`https://app.asana.com/0/(\d+)/(\d+)`)

func parseAsanaTaskLink(text string) (workspaceID string, projectID string, taskID string) {
	v1 := regexp.MustCompile(`https://app\.asana\.com/1/(\d+)/(?:task/|project/\d+/task/)(\d+)`)
	m := v1.FindStringSubmatch(text)

	if 0 < len(m) {
		return m[1], "", m[2]
	}

	m = taskURLMatcher.FindStringSubmatch(text)
	if 0 < len(m) {
		return "", m[1], m[2]
	}

	return "", "", ""
}

func AddPullRequestCommentToTask(client *asana.Client, taskID string, requester *Account, pr *github.PullRequestEvent) (*asana.Story, error) {
	task := &asana.Task{ID: taskID}
	story := &asana.StoryBase{
		HTMLText: createPullRequestCommentText(requester, pr),
		IsPinned: true,
	}

	return task.CreateComment(client, story)
}

// FindTaskComment finds a story which contains specified string.
// Stories include every activity event (field changes, likes, etc.), not just
// comments, and the API returns them oldest first. Busy tasks easily exceed
// one page, so all pages must be scanned before concluding there is no match.
func FindTaskComment(client *asana.Client, taskID string, findString string) (*asana.Story, error) {
	task := &asana.Task{ID: taskID}
	opts := &asana.Options{Limit: 100}

	for {
		stories, nextPage, err := task.Stories(client, opts)
		if err != nil {
			return nil, err
		}

		for _, s := range stories {
			if strings.Contains(s.Text, findString) {
				return s, nil
			}
		}

		if nextPage == nil || nextPage.Offset == "" {
			return nil, nil
		}

		opts.Offset = nextPage.Offset
	}
}

func UpdateTaskComment(client *asana.Client, storyID string, requester *Account, pr *github.PullRequestEvent) (*asana.Story, error) {
	story := &asana.Story{ID: storyID}
	newStory := &asana.StoryBase{
		HTMLText: createPullRequestCommentText(requester, pr),
		IsPinned: true,
	}

	return story.UpdateStory(client, newStory)
}

func AddCodeReviewSubtask(client *asana.Client, taskID string, prID int, requester *Account, reviewer *Account, dueDate asana.Date, pr *github.PullRequestEvent) (*asana.Task, error) {
	req := &asana.CreateTaskRequest{
		Parent:    taskID,
		Assignee:  reviewer.AsanaUserGID,
		Followers: []string{requester.AsanaUserGID},
		TaskBase: asana.TaskBase{
			Name:      fmt.Sprintf(`✍️ Code review: #%d %s`, prID, reviewer),
			HTMLNotes: createReviewRequestDescText(requester, pr),
			DueOn:     &dueDate,
		},
	}

	return client.CreateTask(req)
}

func UpdateCodeReviewSubtask(client *asana.Client, subtask *asana.Task, requester *Account, reviewer *Account, pr *github.PullRequestEvent) error {
	update := &asana.UpdateTaskRequest{
		TaskBase: asana.TaskBase{
			HTMLNotes: createReviewRequestDescText(requester, pr),
		},
	}

	// reassign to reviewer when the review is re-requested.
	if pr.GetAction() == prEventActionReviewRequested && pr.GetRequestedReviewer().GetLogin() == reviewer.GitHubLogin {
		update.Assignee = reviewer.AsanaUserGID
	}

	return subtask.Update(client, update)
}

// FindCodeReviewSubtask finds the unique subtask for a PR and reviewer.
// Subtasks are paginated the same way as stories, so scan all pages.
func FindCodeReviewSubtask(client *asana.Client, taskID string, prNumber int, reviewerLogin string) (*asana.Task, error) {
	prefix := fmt.Sprintf("✍️ Code review: #%d ", prNumber)
	suffix := " (@" + reviewerLogin + ")"

	var match *asana.Task

	task := &asana.Task{ID: taskID}
	opts := &asana.Options{Limit: 100}

	for {
		subtasks, nextPage, err := task.Subtasks(client, opts)
		if err != nil {
			return nil, err
		}

		for _, s := range subtasks {
			if !strings.HasPrefix(s.Name, prefix) || !strings.HasSuffix(s.Name, suffix) {
				continue
			}

			if match != nil {
				return nil, fmt.Errorf("multiple review subtasks for PR #%d and @%s under Asana task %s", prNumber, reviewerLogin, taskID)
			}

			match = s
		}

		if nextPage == nil || nextPage.Offset == "" {
			return match, nil
		}

		opts.Offset = nextPage.Offset
	}
}

func buildReviewCommentHTML(reviewURL string, reviewState string, reviewerPermalink string, reviewBody string, commentCount int) string {
	var stateEmoji, stateText string

	switch reviewState {
	case "approved":
		stateEmoji = "✅"
		stateText = "Approved"
	case "commented":
		stateEmoji = "💬"
		stateText = "Commented"
	case "changes_requested":
		stateEmoji = "❗️"
		stateText = "Changes Requested"
	}

	statusLine := fmt.Sprintf("%s %s", stateEmoji, stateText)
	if commentCount > 0 {
		label := "comments"
		if commentCount == 1 {
			label = "comment"
		}

		// avoid doubling the comment emoji when the state itself is "commented".
		commentEmoji := "💬"
		if stateEmoji == commentEmoji {
			commentEmoji = ""
		}

		statusLine = fmt.Sprintf("%s%s %s with %d %s", stateEmoji, commentEmoji, stateText, commentCount, label)
	}

	htmlText := fmt.Sprintf(`<body><a href="%s"><b>%s</b></a>: reviewed by %s`,
		html.EscapeString(reviewURL), statusLine, reviewerPermalink)

	if body := strings.TrimSpace(reviewBody); body != "" {
		htmlText += "\n" + html.EscapeString(body)
	}

	htmlText += `</body>`

	return htmlText
}

func AddCodeReviewSubtaskComment(client *asana.Client, subtask *asana.Task, requester *Account, reviewer *Account, pr *github.PullRequestReviewEvent, commentCount int) (*asana.Story, error) {
	htmlText := buildReviewCommentHTML(
		pr.Review.GetHTMLURL(),
		pr.Review.GetState(),
		reviewer.GetUserPermalink(),
		pr.Review.GetBody(),
		commentCount,
	)

	story, err := subtask.CreateComment(client, &asana.StoryBase{
		HTMLText: htmlText,
	})
	if err != nil {
		return nil, err
	}

	// reassign to requester.
	err = subtask.Update(client, &asana.UpdateTaskRequest{
		Assignee: requester.AsanaUserGID,
	})
	if err != nil {
		return nil, err
	}

	log.Printf("subtask is updated to assignee:%s, status:%s", requester.Name, pr.Review.GetState())

	return story, nil
}

func createPullRequestCommentText(requester *Account, pr *github.PullRequestEvent) string {
	return fmt.Sprintf(`<body>📋 <code>[<b>%s</b>] <a href="%s">Pull request #%d: %s</a> by %s

<b>%d</b> changed files (<b>+%d -%d</b>)
%s

%s
</code></body>`,
		pr.PullRequest.GetState(),
		html.EscapeString(pr.PullRequest.GetHTMLURL()), pr.PullRequest.GetNumber(), html.EscapeString(pr.PullRequest.GetTitle()), requester.GetUserPermalink(),
		pr.PullRequest.GetChangedFiles(), pr.PullRequest.GetAdditions(), pr.PullRequest.GetDeletions(),
		getLabelsText(pr),
		signature,
	)
}

func createReviewRequestDescText(requester *Account, pr *github.PullRequestEvent) string {
	return fmt.Sprintf(`<body><a href="%s">#%d: %s</a> by %s

<b>%d</b> changed files (<b>+%d -%d</b>)
%s

Could you please review a pull request ❤️
</body>`,
		html.EscapeString(pr.PullRequest.GetHTMLURL()), pr.PullRequest.GetNumber(), html.EscapeString(pr.PullRequest.GetTitle()), requester.GetUserPermalink(),
		pr.PullRequest.GetChangedFiles(), pr.PullRequest.GetAdditions(), pr.PullRequest.GetDeletions(),
		getLabelsText(pr),
	)
}

func getLabelsText(pr *github.PullRequestEvent) string {
	labels := make([]string, 0, len(pr.PullRequest.Labels))
	for _, l := range pr.PullRequest.Labels {
		labels = append(labels, fmt.Sprintf("#<b>%s</b>", html.EscapeString(l.GetName())))
	}

	if len(labels) == 0 {
		return ""
	}

	sort.Strings(labels)

	return "Labels: " + strings.Join(labels, ", ")
}
