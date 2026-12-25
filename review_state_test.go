package githubasana

import (
	"net/http"
	"testing"

	"github.com/google/go-github/v74/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	reviewingLogin = "keitap-2nd"
	eventReviewID  = int64(649302993)
	newerReviewID  = eventReviewID + 1
)

func reviewEvent(id int64, state string) *github.PullRequestReviewEvent {
	e := loadRequestReviewSubmittedEvent()
	e.Review.ID = github.Ptr(id)
	e.Review.State = github.Ptr(state)
	e.Review.Body = nil

	return e
}

// livePullRequest is the pull request of the review fixture, now requesting reviews from logins.
func livePullRequest(logins ...string) *github.PullRequest {
	live := loadRequestReviewSubmittedEvent().PullRequest
	live.RequestedReviewers = nil

	for _, login := range logins {
		live.RequestedReviewers = append(live.RequestedReviewers, &github.User{Login: github.Ptr(login)})
	}

	return live
}

func newReviewHandler(t *testing.T, asanaHandler, githubHandler http.Handler) *Handler {
	t.Helper()

	conf, err := LoadConfig(nil)
	require.NoError(t, err)

	conf.Accounts = map[GithubLogin]AsanaGID{"keitap": requester.AsanaUserGID, reviewingLogin: reviewer.AsanaUserGID}

	return NewHandler(conf, newFakeAsanaClient(t, asanaHandler), newFakeGitHubClient(t, githubHandler))
}

// GitHub Actions does not guarantee that runs start in the order of their events.
func TestReviewRunFinishingAfterNewerEvent(t *testing.T) {
	tests := []struct {
		name        string
		stale       string
		newer       string // empty when the newer event re-requests the review
		assigneeGID string
		completed   bool
	}{
		{name: "approval, then re-request", stale: "approved", assigneeGID: reviewer.AsanaUserGID, completed: false},
		{name: "changes requested, then re-request", stale: "changes_requested", assigneeGID: reviewer.AsanaUserGID, completed: false},
		{name: "approval, then changes requested", stale: "approved", newer: "changes_requested", assigneeGID: requester.AsanaUserGID, completed: false},
		{name: "changes requested, then approval", stale: "changes_requested", newer: "approved", assigneeGID: requester.AsanaUserGID, completed: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			asanaMux, subtask, _ := serveReviewSubtask(t)
			asanaMux.HandleFunc("GET /tasks/1162650948650897/stories", func(w http.ResponseWriter, r *http.Request) {
				writeAsanaPage(t, w, []map[string]string{}, "")
			})
			asanaMux.HandleFunc("POST /tasks/1162650948650897/stories", func(w http.ResponseWriter, r *http.Request) {
				writeAsanaPage(t, w, map[string]string{"gid": "story-1"}, "")
			})

			stale := reviewEvent(eventReviewID, test.stale)
			reviews := []*github.PullRequestReview{listedReview(eventReviewID, reviewingLogin, test.stale, "")}
			live := livePullRequest()

			if test.newer == "" {
				live = livePullRequest(reviewingLogin)
			} else {
				reviews = append(reviews, listedReview(newerReviewID, reviewingLogin, test.newer, ""))
			}

			h := newReviewHandler(t, asanaMux, serveReviewedPullRequest(t, live, nil, reviews))

			if test.newer == "" {
				require.NoError(t, h.handlePullRequestEvent(&github.PullRequestEvent{
					Action:            github.Ptr("review_requested"),
					Number:            github.Ptr(1),
					Repo:              stale.Repo,
					PullRequest:       live,
					RequestedReviewer: live.RequestedReviewers[0],
				}))
			} else {
				require.NoError(t, h.handlePullRequestReviewEvent(reviewEvent(newerReviewID, test.newer)))
			}

			want := map[string]any{"assignee": test.assigneeGID, "completed": test.completed}
			got := func() map[string]any {
				return map[string]any{"assignee": subtask["assignee"], "completed": subtask["completed"]}
			}
			require.Equal(t, want, got(), "after the newer event")

			require.NoError(t, h.handlePullRequestReviewEvent(stale))
			assert.Equal(t, want, got(), "after the stale review event")
		})
	}
}

func TestPullRequestReviewEventWritesCurrentState(t *testing.T) {
	type reviews = []*github.PullRequestReview

	cleanApproval := reviewEvent(eventReviewID, "approved")
	listed := listedReview(eventReviewID, reviewingLogin, "approved", "")

	botPR := livePullRequest()
	botPR.User = &github.User{Login: github.Ptr("some-bot"), Type: github.Ptr("Bot")}
	botPR.Assignee = &github.User{Login: github.Ptr("keitap")}

	tests := []struct {
		name         string
		event        *github.PullRequestReviewEvent
		live         *github.PullRequest
		pages        []reviews
		lineComments map[int64]int
		disabled     bool
		assigneeGID  string
		completed    any
	}{
		{
			name:  "reply while the review is still requested",
			event: reviewEvent(eventReviewID, "commented"), live: livePullRequest(reviewingLogin),
			pages:       []reviews{{listedReview(eventReviewID, reviewingLogin, "commented", "")}},
			assigneeGID: reviewer.AsanaUserGID, completed: false,
		},
		{
			name:  "review re-requested while completion is disabled",
			event: cleanApproval, live: livePullRequest(reviewingLogin), pages: []reviews{{listed}}, disabled: true,
			assigneeGID: reviewer.AsanaUserGID,
		},
		{
			name:  "review requested from another reviewer",
			event: cleanApproval, live: livePullRequest("another-reviewer"), pages: []reviews{{listed}},
			assigneeGID: requester.AsanaUserGID, completed: true,
		},
		{
			name:  "newer review on the next page",
			event: cleanApproval, live: livePullRequest(),
			pages:       []reviews{{listed}, {listedReview(newerReviewID, reviewingLogin, "changes_requested", "")}},
			assigneeGID: requester.AsanaUserGID, completed: false,
		},
		{
			name:  "newer review by another reviewer",
			event: cleanApproval, live: livePullRequest(),
			pages:       []reviews{{listed, listedReview(newerReviewID, "another-reviewer", "changes_requested", "")}},
			assigneeGID: requester.AsanaUserGID, completed: true,
		},
		{
			name:  "newer approval with a body",
			event: cleanApproval, live: livePullRequest(),
			pages:       []reviews{{listed, listedReview(newerReviewID, reviewingLogin, "approved", "One question.")}},
			assigneeGID: requester.AsanaUserGID, completed: false,
		},
		{
			name:  "newer approval with a line comment",
			event: cleanApproval, live: livePullRequest(),
			pages:        []reviews{{listed, listedReview(newerReviewID, reviewingLogin, "approved", "")}},
			lineComments: map[int64]int{newerReviewID: 1},
			assigneeGID:  requester.AsanaUserGID, completed: false,
		},
		{
			name:  "newer approval without comments",
			event: cleanApproval, live: livePullRequest(),
			pages:        []reviews{{listed, listedReview(newerReviewID, reviewingLogin, "approved", "")}},
			lineComments: map[int64]int{eventReviewID: 1},
			assigneeGID:  requester.AsanaUserGID, completed: true,
		},
		{
			name:  "approval dismissed",
			event: cleanApproval, live: livePullRequest(),
			pages:       []reviews{{listedReview(eventReviewID, reviewingLogin, "dismissed", "")}},
			assigneeGID: requester.AsanaUserGID, completed: false,
		},
		{
			name:  "pull request by a bot, now assigned to a person",
			event: cleanApproval, live: botPR, pages: []reviews{{listed}},
			assigneeGID: requester.AsanaUserGID, completed: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			asanaMux, update, posted := serveReviewSubtask(t)

			event := *test.event
			payload := *test.event.PullRequest
			payload.User = test.live.User
			event.PullRequest = &payload

			h := newReviewHandler(t, asanaMux, serveReviewedPullRequest(t, test.live, test.lineComments, test.pages...))
			h.conf.CompleteSubtaskOnApprove = !test.disabled
			require.NoError(t, h.handlePullRequestReviewEvent(&event))

			assert.True(t, *posted)
			assert.Equal(t, test.assigneeGID, update["assignee"])

			if test.disabled {
				assert.NotContains(t, update, "completed")
			} else {
				assert.Equal(t, test.completed, update["completed"])
			}
		})
	}
}

func TestPullRequestReviewEventErrors(t *testing.T) {
	const pullPath = "/repos/keitap/github-actions-test/pulls/1"

	failOn := func(method, path string, next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == method && r.URL.Path == path {
				http.Error(w, `{"errors":[{"message":"unavailable"}]}`, http.StatusForbidden)

				return
			}

			next.ServeHTTP(w, r)
		})
	}

	event := reviewEvent(eventReviewID, "approved")
	reviews := []*github.PullRequestReview{listedReview(eventReviewID, reviewingLogin, "approved", "")}

	for _, path := range []string{pullPath, pullPath + "/reviews"} {
		t.Run("GitHub failure on "+path+" leaves Asana untouched", func(t *testing.T) {
			asanaMux, update, posted := serveReviewSubtask(t)
			h := newReviewHandler(t, asanaMux, failOn(http.MethodGet, path, serveReviewedPullRequest(t, livePullRequest(), nil, reviews)))

			payload := *event
			require.Error(t, h.handlePullRequestReviewEvent(&payload))
			assert.Empty(t, update)
			assert.False(t, *posted)
		})
	}

	t.Run("a comment that cannot be posted does not hold back the state", func(t *testing.T) {
		asanaMux, update, _ := serveReviewSubtask(t)
		h := newReviewHandler(t, failOn(http.MethodPost, "/tasks/sub-1/stories", asanaMux), serveReviewedPullRequest(t, livePullRequest(), nil, reviews))

		payload := *event
		require.Error(t, h.handlePullRequestReviewEvent(&payload))
		assert.Equal(t, requester.AsanaUserGID, update["assignee"])
		assert.Equal(t, true, update["completed"])
	})
}
