package githubasana

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"

	"bitbucket.org/mikehouston/asana-go"
	"github.com/google/go-github/v74/github"
)

const signature = "#github-asana-request-review"

var pullRequestLink = regexp.MustCompile(`<a\s[^>]*?\bhref="([^"]+/pull/[0-9]+)"`)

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

func AddPullRequestCommentToTask(client *asana.Client, taskID string, requester *Account, pr *github.PullRequestEvent, pinned bool) (*asana.Story, error) {
	task := &asana.Task{ID: taskID}
	story := &asana.StoryBase{
		HTMLText: createPullRequestCommentText(requester, pr),
		IsPinned: pinned,
	}

	return task.CreateComment(client, story)
}

// findPullRequestComments returns the parent task comments for the pull request, oldest first.
// Stories include every activity event (field changes, likes, etc.), not just
// comments, and busy tasks easily exceed one page, so all pages are scanned.
func findPullRequestComments(client *asana.Client, taskID, prURL string) ([]*asana.Story, error) {
	task := &asana.Task{ID: taskID}
	opts := &asana.Options{Limit: 100, Fields: []string{"text", "html_text", "is_pinned"}}

	var comments []*asana.Story

	for {
		stories, nextPage, err := task.Stories(client, opts)
		if err != nil {
			return nil, err
		}

		for _, s := range stories {
			// Every pull request's comment carries the same signature, and comments
			// from older versions have no other marker than the PR link.
			if strings.Contains(s.Text, signature) && linkedPullRequest(s.HTMLText) == prURL {
				comments = append(comments, s)
			}
		}

		if nextPage == nil || nextPage.Offset == "" {
			return comments, nil
		}

		opts.Offset = nextPage.Offset
	}
}

func linkedPullRequest(markup string) string {
	// The generated PR link precedes any links in the title or attribution.
	match := pullRequestLink.FindStringSubmatch(markup)
	if match == nil {
		return ""
	}

	return html.UnescapeString(match[1])
}

// The SDK cannot unpin: StoryBase drops is_pinned from the JSON when it is false.
func updatePullRequestComment(client *asana.Client, storyID, htmlText string, pinned bool) error {
	body, err := json.Marshal(map[string]any{"data": map[string]any{"html_text": htmlText, "is_pinned": pinned}})
	if err != nil {
		return err
	}

	endpoint := client.BaseURL.JoinPath("stories", url.PathEscape(storyID))

	req, err := http.NewRequestWithContext(context.Background(), http.MethodPut, endpoint.String(), bytes.NewReader(body))
	if err != nil {
		return err
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := client.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// Asana's error body explains the failure (e.g. a missing permission) and holds no credentials.
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))

		return fmt.Errorf("update Asana story %s: %s: %s", storyID, resp.Status, bytes.TrimSpace(msg))
	}

	return nil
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

func UpdateCodeReviewSubtask(client *asana.Client, subtask *asana.Task, requester *Account, assigneeGID string, pr *github.PullRequestEvent) error {
	update := &asana.UpdateTaskRequest{
		Assignee: assigneeGID,
		TaskBase: asana.TaskBase{
			HTMLNotes: createReviewRequestDescText(requester, pr),
		},
	}

	if assigneeGID != "" {
		update.Completed = new(false)
	}

	return subtask.Update(client, update)
}

// FindCodeReviewSubtask finds the unique subtask for a PR and reviewer.
// Subtasks are paginated the same way as stories, so scan all pages.
func FindCodeReviewSubtask(client *asana.Client, taskID string, prNumber int, reviewerLogin, prURL string) (*asana.Task, error) {
	prefix := fmt.Sprintf("✍️ Code review: #%d ", prNumber)
	suffix := " (@" + reviewerLogin + ")"

	var match *asana.Task

	task := &asana.Task{ID: taskID}
	opts := &asana.Options{Limit: 100, Fields: []string{"name", "html_notes"}}

	for {
		subtasks, nextPage, err := task.Subtasks(client, opts)
		if err != nil {
			return nil, err
		}

		for _, s := range subtasks {
			if !strings.HasPrefix(s.Name, prefix) || !strings.HasSuffix(s.Name, suffix) {
				continue
			}

			// Manually edited subtasks may have lost the PR link; keep matching them by name.
			if link := linkedPullRequest(s.HTMLNotes); link != "" && link != prURL {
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
		stateText = "Changes requested"
	}

	link := escapeAsanaURL(reviewURL)
	htmlText := fmt.Sprintf(`<body>%s <strong>%s</strong>`, stateEmoji, stateText)

	// Not at the end of the line: an approval with comments must not read as a plain approval at a glance.
	if commentCount > 0 {
		comments := fmt.Sprintf("%d comments", commentCount)
		if commentCount == 1 {
			comments = "1 comment"
		}

		// avoid doubling the comment emoji when the state itself is "commented".
		if reviewState != "commented" {
			comments = "💬 " + comments
		}

		htmlText += fmt.Sprintf(` · <a href="%s">%s</a> by %s`, link, comments, reviewerPermalink)
	} else {
		htmlText += fmt.Sprintf(` by %s · <a href="%s">View review</a>`, reviewerPermalink, link)
	}

	if body := strings.TrimSpace(reviewBody); body != "" {
		htmlText += "<blockquote>" + escapeAsanaText(body) + "</blockquote>"
	}

	return htmlText + `</body>`
}

func AddCodeReviewSubtaskComment(client *asana.Client, subtask *asana.Task, reviewer *Account, pr *github.PullRequestReviewEvent, commentCount int) (*asana.Story, error) {
	htmlText := buildReviewCommentHTML(
		pr.Review.GetHTMLURL(),
		pr.Review.GetState(),
		reviewer.GetUserPermalink(),
		pr.Review.GetBody(),
		commentCount,
	)

	return subtask.CreateComment(client, &asana.StoryBase{
		HTMLText: htmlText,
	})
}

// UpdateCodeReviewSubtaskState leaves the completion as it is when completed is nil.
func UpdateCodeReviewSubtaskState(client *asana.Client, subtask *asana.Task, assignee *Account, completed *bool) error {
	err := subtask.Update(client, &asana.UpdateTaskRequest{
		Assignee: assignee.AsanaUserGID,
		TaskBase: asana.TaskBase{Completed: completed},
	})
	if err != nil {
		return err
	}

	log.Printf("subtask is updated to assignee:%s", assignee.Name)

	if completed != nil {
		log.Printf("subtask is updated to completed:%t", *completed)
	}

	return nil
}

func createPullRequestCommentText(requester *Account, pr *github.PullRequestEvent) string {
	details := fmt.Sprintf(`by %s · <strong>%d</strong> changed files (+%d -%d)`,
		requester.GetUserPermalink(), pr.PullRequest.GetChangedFiles(), pr.PullRequest.GetAdditions(), pr.PullRequest.GetDeletions())

	if names := labelNames(pr); len(names) > 0 {
		details += " · #<strong>" + strings.Join(names, "</strong> #<strong>") + "</strong>"
	}

	return fmt.Sprintf(`<body>%s: <a href="%s">#%d %s</a>
%s
%s</body>`,
		pullRequestBadge(pr.PullRequest),
		escapeAsanaURL(pr.PullRequest.GetHTMLURL()), pr.PullRequest.GetNumber(), escapeAsanaText(pr.PullRequest.GetTitle()),
		details,
		signature,
	)
}

// html.EscapeString is not used: it writes quotes as &#34; and &#39;, which Asana stores and shows as literal text.
var asanaTextEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

func escapeAsanaText(s string) string {
	return asanaTextEscaper.Replace(s)
}

// A quote is percent-encoded rather than written as an entity, for the same reason as escapeAsanaText.
func escapeAsanaURL(u string) string {
	return strings.ReplaceAll(escapeAsanaText(u), `"`, "%22")
}

// pullRequestBadge uses the colors GitHub gives each pull request state.
func pullRequestBadge(pr *github.PullRequest) string {
	switch {
	case pr.GetMerged():
		return "🟣 <strong>Merged</strong>"
	case pr.GetState() == "closed":
		return "🔴 <strong>Closed</strong>"
	case pr.GetDraft():
		return "⚪ <strong>Draft</strong>"
	default:
		return "🟢 <strong>Open</strong>"
	}
}

func createReviewRequestDescText(requester *Account, pr *github.PullRequestEvent) string {
	return fmt.Sprintf(`<body><a href="%s">#%d: %s</a> by %s

<b>%d</b> changed files (<b>+%d -%d</b>)
%s

Could you please review a pull request ❤️
</body>`,
		escapeAsanaURL(pr.PullRequest.GetHTMLURL()), pr.PullRequest.GetNumber(), escapeAsanaText(pr.PullRequest.GetTitle()), requester.GetUserPermalink(),
		pr.PullRequest.GetChangedFiles(), pr.PullRequest.GetAdditions(), pr.PullRequest.GetDeletions(),
		getLabelsText(pr),
	)
}

func getLabelsText(pr *github.PullRequestEvent) string {
	names := labelNames(pr)
	if len(names) == 0 {
		return ""
	}

	return "Labels: #<b>" + strings.Join(names, "</b>, #<b>") + "</b>"
}

// labelNames returns the escaped label names of the pull request in alphabetical order.
func labelNames(pr *github.PullRequestEvent) []string {
	names := make([]string, 0, len(pr.PullRequest.Labels))
	for _, l := range pr.PullRequest.Labels {
		names = append(names, escapeAsanaText(l.GetName()))
	}

	sort.Strings(names)

	return names
}
