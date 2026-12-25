package githubasana

import (
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"bitbucket.org/mikehouston/asana-go"
	"github.com/google/go-github/v74/github"
)

const (
	prEventActionSynchronize            = "synchronize"
	prEventActionEdited                 = "edited"
	prEventActionLabeled                = "labeled"
	prEventActionUnlabeled              = "unlabeled"
	prEventActionReviewRequested        = "review_requested"
	prEventActionReviewRequestedRemoved = "review_request_removed"
)

type Handler struct {
	conf *Config
	ac   *asana.Client
	gh   *github.Client
}

func NewHandler(conf *Config, asanaClient *asana.Client, githubClient *github.Client) *Handler {
	return &Handler{
		conf: conf,
		ac:   asanaClient,
		gh:   githubClient,
	}
}

func (h *Handler) Handle(eventName string, eventPayload []byte) error {
	event, err := github.ParseWebHook(eventName, eventPayload)
	if err != nil {
		return fmt.Errorf(": %w", err)
	}

	switch e := event.(type) {
	case *github.PullRequestEvent:
		return h.handlePullRequestEvent(e)
	case *github.PullRequestReviewEvent:
		return h.handlePullRequestReviewEvent(e)
	default:
		log.Println("unknown event: " + eventName)
	}

	return nil
}

func (h *Handler) handlePullRequestEvent(pr *github.PullRequestEvent) error {
	// Skip the GitHub API call for pull requests that never mention an Asana task.
	if _, _, taskID := parseAsanaTaskLink(pr.PullRequest.GetBody()); taskID == "" {
		log.Println("asana task url not found in description.")

		return nil
	}

	// The payload is a snapshot from when the event fired, and re-runs reuse it,
	// so it can contradict the current state (e.g. "open" after the merge).
	latest, err := getPullRequest(h.gh, pr.GetRepo().GetOwner().GetLogin(), pr.GetRepo().GetName(), pr.GetNumber())
	if err != nil {
		return fmt.Errorf(": %w", err)
	}

	pr.PullRequest = latest

	workspaceID, projectID, taskID := parseAsanaTaskLink(pr.PullRequest.GetBody())
	if taskID == "" {
		log.Println("asana task url was removed from description.")

		return nil
	}

	if projectID != "" {
		log.Printf("asana: https://app.asana.com/0/%s/%s", projectID, taskID)
	} else {
		log.Printf("asana: https://app.asana.com/1/%s/task/%s?focus=true", workspaceID, taskID)
	}

	requester, err := h.fetchAccount(pr.PullRequest.User.GetLogin())
	if err != nil {
		return fmt.Errorf(": %w", err)
	}

	log.Printf("requester: %s", requester)

	if err := h.updateTask(pr, requester, taskID); err != nil {
		return fmt.Errorf(": %w", err)
	}

	return h.updateReviewers(pr, requester, taskID)
}

// updateTask syncs the pull request's comments on the parent task with the pull request:
// the oldest one shows its current state and stays pinned only while it is open,
// and any other pinned one is unpinned.
func (h *Handler) updateTask(pr *github.PullRequestEvent, requester *Account, taskID string) error {
	prURL := pr.PullRequest.GetHTMLURL()
	if prURL == "" {
		return fmt.Errorf("missing pull request URL")
	}

	comments, err := findPullRequestComments(h.ac, taskID, prURL)
	if err != nil {
		return fmt.Errorf(": %w", err)
	}

	open := pr.PullRequest.GetState() == "open"

	if len(comments) == 0 {
		story, err := AddPullRequestCommentToTask(h.ac, taskID, requester, pr, open)
		if err != nil {
			return fmt.Errorf(": %w", err)
		}

		log.Printf("added comment to task: %s %s", taskID, story.ID)

		return nil
	}

	text := createPullRequestCommentText(requester, pr)

	if err := updatePullRequestComment(h.ac, comments[0].ID, text, open); err != nil {
		return fmt.Errorf(": %w", err)
	}

	log.Printf("updated comment on task: %s %s pinned: %t", taskID, comments[0].ID, open)

	// Asana cannot reject a duplicate comment, so concurrent runs may each have added one.
	// Every run keeps the oldest, so they agree on which one stays pinned.
	for _, c := range comments[1:] {
		if !c.IsPinned {
			continue
		}

		if err := updatePullRequestComment(h.ac, c.ID, text, false); err != nil {
			return fmt.Errorf(": %w", err)
		}

		log.Printf("unpinned duplicate comment on task: %s %s", taskID, c.ID)
	}

	return nil
}

func (h *Handler) updateReviewers(pr *github.PullRequestEvent, requester *Account, taskID string) error {
	shouldUpdateReviewerEvent := pr.GetAction() == prEventActionReviewRequested ||
		pr.GetAction() == prEventActionReviewRequestedRemoved ||
		pr.GetAction() == prEventActionLabeled ||
		pr.GetAction() == prEventActionUnlabeled ||
		// to update diff numbers.
		pr.GetAction() == prEventActionSynchronize ||
		// in case when a reviewer is assigned before an Asana URL is added to the pull request description.
		pr.GetAction() == prEventActionEdited

	if !shouldUpdateReviewerEvent {
		return nil
	}

	ghReviewers := slices.Clone(pr.PullRequest.RequestedReviewers)

	// GitHub drops a reviewer from the live requested reviewers once they submit a review,
	// so a run that starts late would otherwise miss the reviewer this event requested.
	if requested := pr.GetRequestedReviewer(); pr.GetAction() == prEventActionReviewRequested && requested != nil &&
		!slices.ContainsFunc(ghReviewers, func(u *github.User) bool { return u.GetLogin() == requested.GetLogin() }) {
		ghReviewers = append(ghReviewers, requested)
	}

	reviewers := make([]*Account, len(ghReviewers))

	for i, r := range ghReviewers {
		var err error
		reviewers[i], err = h.fetchAccount(r.GetLogin())
		if err != nil {
			return fmt.Errorf(": %w", err)
		}

		log.Printf("reviewer: %s", reviewers[i])
	}

	for _, reviewer := range reviewers {
		err := h.upsertReviewer(pr, requester, reviewer, taskID)
		if err != nil {
			return fmt.Errorf(": %w", err)
		}
	}

	return nil
}

func (h *Handler) upsertReviewer(pr *github.PullRequestEvent, requester *Account, reviewer *Account, taskID string) error {
	if reviewer.AsanaUserGID == "" {
		log.Printf("reviewer has no asana account: %s", reviewer.GitHubLogin)

		return nil
	}

	due := asana.Date(NextBusinessDay(h.conf.DueDate, time.Now(), h.conf.Holidays))

	// add a review request task as a subtask if not exists.
	subtask, err := FindCodeReviewSubtask(h.ac, taskID, pr.GetNumber(), reviewer.GitHubLogin, pr.PullRequest.GetHTMLURL())
	if err != nil {
		return fmt.Errorf(": %w", err)
	}

	if subtask == nil {
		log.Printf("code review subtask not found. will create one.")

		subtask, err = AddCodeReviewSubtask(h.ac, taskID, pr.GetNumber(), requester, reviewer, due, pr)
		if err != nil {
			return fmt.Errorf(": %w", err)
		}

		log.Printf("added code review subtask to feature task: %s", subtask.ID)
	} else {
		err = UpdateCodeReviewSubtask(h.ac, subtask, requester, reRequestedAssignee(pr, reviewer), pr)
		if err != nil {
			return fmt.Errorf(": %w", err)
		}

		log.Printf("update code review subtask: %s", subtask.ID)
	}

	return nil
}

// reRequestedAssignee returns the reviewer's Asana user GID when the event re-requests their review.
// The event is stale when the job is re-run, so the live pull request must still request the reviewer.
func reRequestedAssignee(pr *github.PullRequestEvent, reviewer *Account) string {
	if pr.GetAction() != prEventActionReviewRequested ||
		pr.GetRequestedReviewer().GetLogin() != reviewer.GitHubLogin ||
		!isReviewRequested(pr.PullRequest, reviewer.GitHubLogin) {
		return ""
	}

	return reviewer.AsanaUserGID
}

func (h *Handler) fetchAccount(githubLogin string) (*Account, error) {
	userGID := h.conf.Accounts[githubLogin]

	if userGID == "" {
		return NewNoAsanaAccount(githubLogin), nil
	}

	a, err := NewAccount(h.ac, userGID, githubLogin)
	if err != nil {
		return nil, err
	}

	return a, nil
}

func (h *Handler) handlePullRequestReviewEvent(pr *github.PullRequestReviewEvent) (err error) {
	_, _, taskID := parseAsanaTaskLink(pr.PullRequest.GetBody())
	if taskID == "" {
		log.Println("asana task url not found in description.")

		return nil
	}

	reviewer, err := h.fetchAccount(pr.Review.User.GetLogin())
	if err != nil {
		return fmt.Errorf(": %w", err)
	}

	subtask, err := FindCodeReviewSubtask(h.ac, taskID, pr.PullRequest.GetNumber(), reviewer.GitHubLogin, pr.PullRequest.GetHTMLURL())
	if err != nil {
		return fmt.Errorf(": %w", err)
	}

	if subtask == nil {
		log.Printf("review subtask is not found.")

		return nil
	}

	assignee, completed, err := h.currentReviewState(pr, reviewer)
	if err != nil {
		return fmt.Errorf(": %w", err)
	}

	if err := UpdateCodeReviewSubtaskState(h.ac, subtask, assignee, completed); err != nil {
		return fmt.Errorf(": %w", err)
	}

	commentCount, err := getReviewCommentCount(
		h.gh,
		pr.GetRepo().GetOwner().GetLogin(),
		pr.GetRepo().GetName(),
		pr.PullRequest.GetNumber(),
		pr.Review.GetID(),
	)
	if err != nil {
		return fmt.Errorf(": %w", err)
	}

	if _, err := AddCodeReviewSubtaskComment(h.ac, subtask, reviewer, pr, commentCount); err != nil {
		return fmt.Errorf(": %w", err)
	}

	log.Printf("review is submitted by reviewer: %s state: %s comments: %d", reviewer.Name, pr.Review.GetState(), commentCount)

	return nil
}

func (h *Handler) currentReviewState(pr *github.PullRequestReviewEvent, reviewer *Account) (assignee *Account, completed *bool, err error) {
	owner, repo, number := pr.GetRepo().GetOwner().GetLogin(), pr.GetRepo().GetName(), pr.PullRequest.GetNumber()

	// The review in the payload is not used: runs may finish in any order,
	// so a newer review or a re-request may already be on the subtask.
	live, err := getPullRequest(h.gh, owner, repo, number)
	if err != nil {
		return nil, nil, err
	}

	if h.conf.CompleteSubtaskOnApprove {
		completed = new(false)
	}

	if isReviewRequested(live, reviewer.GitHubLogin) {
		return reviewer, completed, nil
	}

	requester, err := h.getAssigneeOrRequester(live)
	if err != nil {
		return nil, nil, err
	}

	if completed != nil {
		*completed, err = isApprovedWithoutComments(h.gh, owner, repo, number, reviewer.GitHubLogin)
		if err != nil {
			return nil, nil, err
		}
	}

	return requester, completed, nil
}

func isReviewRequested(pr *github.PullRequest, login string) bool {
	return slices.ContainsFunc(pr.RequestedReviewers, func(u *github.User) bool { return u.GetLogin() == login })
}

func isApprovedWithoutComments(gh *github.Client, owner, repo string, number int, login string) (bool, error) {
	review, err := getLatestReview(gh, owner, repo, number, login)
	if err != nil {
		return false, err
	}

	if review.GetState() != "APPROVED" || strings.TrimSpace(review.GetBody()) != "" {
		return false, nil
	}

	commentCount, err := getReviewCommentCount(gh, owner, repo, number, review.GetID())

	return commentCount == 0, err
}

// getAssigneeOrRequester retrieves the assignee or requester for the given pull request.
// If the pull request user is a bot and an assignee exists, it fetches the assignee account.
// Otherwise, it fetches the account of the pull request's user. Returns the account or an error if fetching fails.
func (h *Handler) getAssigneeOrRequester(pr *github.PullRequest) (requester *Account, err error) {
	if pr.User.GetType() == "Bot" && pr.Assignee != nil {
		log.Printf("pull request user is a bot: %s", pr.User.GetLogin())

		requester, err = h.fetchAccount(pr.Assignee.GetLogin())
		if err != nil {
			return nil, fmt.Errorf(": %w", err)
		}

		return requester, nil
	}

	requester, err = h.fetchAccount(pr.User.GetLogin())
	if err != nil {
		return nil, fmt.Errorf(": %w", err)
	}

	return requester, nil
}
