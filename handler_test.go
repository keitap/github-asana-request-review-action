package githubasana

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"bitbucket.org/mikehouston/asana-go"
	"github.com/google/go-github/v74/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var prEventReviewRequested = &github.PullRequestEvent{
	Action: pString("review_requested"),
	PullRequest: &github.PullRequest{
		State:        pString("open"),
		Number:       pInt(1),
		Title:        pString("title"),
		Body:         pString("task is here:\nhttps://app.asana.com/0/1200261405938356/1209536608330915"),
		ChangedFiles: pInt(1),
		Additions:    pInt(2),
		Deletions:    pInt(3),
		HTMLURL:      pString("https://github.com/keitap/github-actions-test/pull/1"),
		RequestedReviewers: []*github.User{
			{
				Login: pString("keitap-2nd"),
			},
			{
				Login: pString("no-asana-user"),
			},
		},
		User: &github.User{
			Login: pString("keitap"),
		},
	},
}

func pString(s string) *string {
	return &s
}

func pInt(i int) *int {
	return &i
}

func TestHandler_handlePullRequestEvent(t *testing.T) {
	requireAsanaToken(t)

	conf := &Config{
		Accounts: map[GithubLogin]AsanaGID{
			"keitap":     "5590853215184",
			"keitap-2nd": "2540808972045",
		},
	}

	ac := asana.NewClientWithAccessToken(asanaToken)
	gh := github.NewClient(nil)

	h := NewHandler(conf, ac, gh)

	err := h.handlePullRequestEvent(prEventReviewRequested)
	require.NoError(t, err)
}

func TestHandler_handlePullRequestEvent_NoConfig(t *testing.T) {
	requireAsanaToken(t)

	conf := &Config{}

	ac := asana.NewClientWithAccessToken(asanaToken)
	gh := github.NewClient(nil)

	h := NewHandler(conf, ac, gh)

	err := h.handlePullRequestEvent(prEventReviewRequested)
	require.NoError(t, err)
}

func TestHandler_getAssigneeOrRequester(t *testing.T) {
	requireAsanaToken(t)

	conf := &Config{
		Accounts: map[GithubLogin]AsanaGID{
			"keitap":     "5590853215184",
			"keitap-2nd": "2540808972045",
		},
	}

	ac := asana.NewClientWithAccessToken(asanaToken)
	gh := github.NewClient(nil)

	h := NewHandler(conf, ac, gh)

	t.Run("PR with assignee", func(t *testing.T) {
		prEvent := &github.PullRequestReviewEvent{
			PullRequest: &github.PullRequest{
				User: &github.User{
					Login: pString("bot"),
					Type:  pString("Bot"),
				},
				Assignee: &github.User{
					Login: pString("keitap-2nd"),
				},
			},
		}

		requester, err := h.getAssigneeOrRequester(prEvent)
		require.NoError(t, err)
		require.NotNil(t, requester)
		require.Equal(t, "keitap-2nd", requester.GitHubLogin)
	})

	t.Run("PR without assignee", func(t *testing.T) {
		prEvent := &github.PullRequestReviewEvent{
			PullRequest: &github.PullRequest{
				User: &github.User{
					Login: pString("keitap"),
				},
				Assignee: nil,
			},
		}

		requester, err := h.getAssigneeOrRequester(prEvent)
		require.NoError(t, err)
		require.NotNil(t, requester)
		require.Equal(t, "keitap", requester.GitHubLogin)
	})
}

func newFakeGitHubClient(t *testing.T, handler http.Handler) *github.Client {
	t.Helper()

	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	c := github.NewClient(srv.Client())

	u, err := url.Parse(srv.URL + "/")
	require.NoError(t, err)

	c.BaseURL = u

	return c
}

func TestHandler_upsertReviewerReassign(t *testing.T) {
	reviewerLogin := &github.User{Login: github.Ptr(reviewer.GitHubLogin)}

	tests := []struct {
		name              string
		action            string
		requestedReviewer *github.User
		reviewSubmitted   bool
		reassigned        bool
	}{
		{name: "review re-requested", action: "review_requested", requestedReviewer: reviewerLogin, reassigned: true},
		{name: "job re-run after the review was submitted", action: "review_requested", requestedReviewer: reviewerLogin, reviewSubmitted: true},
		{name: "review requested from another reviewer", action: "review_requested", requestedReviewer: &github.User{Login: github.Ptr("another-reviewer")}},
		{name: "review request removed", action: "review_request_removed", requestedReviewer: reviewerLogin},
		{name: "pushed", action: "synchronize"},
		{name: "description edited", action: "edited"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ghMux := http.NewServeMux()
			ghMux.HandleFunc("/repos/keitap/github-actions-test/pulls/1/requested_reviewers", func(w http.ResponseWriter, r *http.Request) {
				users := []*github.User{reviewerLogin}
				if test.reviewSubmitted {
					users = nil
				}

				assert.NoError(t, json.NewEncoder(w).Encode(&github.Reviewers{Users: users}))
			})

			var body struct {
				Data map[string]any `json:"data"`
			}

			asanaMux := http.NewServeMux()
			asanaMux.HandleFunc("/tasks/42/subtasks", func(w http.ResponseWriter, r *http.Request) {
				writeAsanaPage(t, w, []map[string]string{{"gid": "sub-1", "name": "✍️ Code review: #1 " + reviewer.String()}}, "")
			})
			asanaMux.HandleFunc("/tasks/sub-1", func(w http.ResponseWriter, r *http.Request) {
				assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
				writeAsanaPage(t, w, map[string]string{"gid": "sub-1"}, "")
			})

			pr := loadRequestReviewRequestedEvent()
			pr.Action = github.Ptr(test.action)
			pr.RequestedReviewer = test.requestedReviewer

			h := NewHandler(&Config{}, newFakeAsanaClient(t, asanaMux), newFakeGitHubClient(t, ghMux))
			require.NoError(t, h.upsertReviewer(pr, requester, reviewer, "42"))

			assert.Contains(t, body.Data, "html_notes")

			if test.reassigned {
				assert.Equal(t, reviewer.AsanaUserGID, body.Data["assignee"])
			} else {
				assert.NotContains(t, body.Data, "assignee")
			}
		})
	}
}
