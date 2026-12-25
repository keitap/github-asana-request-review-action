package githubasana

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"bitbucket.org/mikehouston/asana-go"
	"github.com/google/go-github/v74/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var prEventReviewRequested = &github.PullRequestEvent{
	Action: pString("review_requested"),
	Number: pInt(1),
	Repo: &github.Repository{
		Name:  pString("github-actions-test"),
		Owner: &github.User{Login: pString("keitap")},
	},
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
	gh := newLivePullRequestServer(t, "keitap/github-actions-test", prEventReviewRequested.PullRequest)

	h := NewHandler(conf, ac, gh)

	err := h.handlePullRequestEvent(prEventReviewRequested)
	require.NoError(t, err)
}

func TestHandler_handlePullRequestEvent_NoConfig(t *testing.T) {
	requireAsanaToken(t)

	conf := &Config{}

	ac := asana.NewClientWithAccessToken(asanaToken)
	gh := newLivePullRequestServer(t, "keitap/github-actions-test", prEventReviewRequested.PullRequest)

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

		requester, err := h.getAssigneeOrRequester(prEvent.PullRequest)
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

		requester, err := h.getAssigneeOrRequester(prEvent.PullRequest)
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
			// pr.PullRequest stands for the live pull request fetched by handlePullRequestEvent.
			pr.PullRequest.RequestedReviewers = []*github.User{reviewerLogin}
			if test.reviewSubmitted {
				pr.PullRequest.RequestedReviewers = nil
			}

			h := NewHandler(&Config{}, newFakeAsanaClient(t, asanaMux), newFakeGitHubClient(t, failOnRequest(t, "GitHub")))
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

// serveReviewSubtask serves the review subtask of the approved review fixture,
// and records whether a review was posted and the fields of the subtask update.
func serveReviewSubtask(t *testing.T) (mux *http.ServeMux, update map[string]any, posted *bool) {
	t.Helper()

	update = map[string]any{}
	posted = new(false)

	mux = http.NewServeMux()
	mux.HandleFunc("GET /users/"+requester.AsanaUserGID, func(w http.ResponseWriter, r *http.Request) {
		writeAsanaPage(t, w, map[string]string{"gid": requester.AsanaUserGID, "name": requester.Name}, "")
	})
	mux.HandleFunc("GET /users/"+reviewer.AsanaUserGID, func(w http.ResponseWriter, r *http.Request) {
		writeAsanaPage(t, w, map[string]string{"gid": reviewer.AsanaUserGID, "name": reviewer.Name}, "")
	})
	mux.HandleFunc("GET /tasks/1162650948650897/subtasks", func(w http.ResponseWriter, r *http.Request) {
		writeAsanaPage(t, w, []map[string]string{{"gid": "sub-1", "name": "✍️ Code review: #1 Reviewer (@keitap-2nd)"}}, "")
	})
	mux.HandleFunc("POST /tasks/sub-1/stories", func(w http.ResponseWriter, r *http.Request) {
		*posted = true
		writeAsanaPage(t, w, map[string]string{"gid": "story-1"}, "")
	})
	mux.HandleFunc("PUT /tasks/sub-1", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Data map[string]any `json:"data"`
		}

		assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		maps.Copy(update, body.Data)
		writeAsanaPage(t, w, map[string]string{"gid": "sub-1"}, "")
	})

	return mux, update, posted
}

// serveReviewedPullRequest serves GitHub's current state of the pull request in the review fixture,
// with one page of reviews per element. lineComments maps a review ID to its number of line comments.
func serveReviewedPullRequest(t *testing.T, live *github.PullRequest, lineComments map[int64]int, pages ...[]*github.PullRequestReview) *http.ServeMux {
	t.Helper()

	const path = "/repos/keitap/github-actions-test/pulls/1"

	mux := http.NewServeMux()
	mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
		assert.NoError(t, json.NewEncoder(w).Encode(live))
	})
	mux.HandleFunc("GET "+path+"/reviews", func(w http.ResponseWriter, r *http.Request) {
		page := 1
		if p := r.URL.Query().Get("page"); p != "" {
			page, _ = strconv.Atoi(p)
		}

		if page < len(pages) {
			w.Header().Set("Link", fmt.Sprintf(`<http://%s%s/reviews?page=%d>; rel="next"`, r.Host, path, page+1))
		}

		assert.NoError(t, json.NewEncoder(w).Encode(pages[page-1]))
	})
	mux.HandleFunc("GET "+path+"/reviews/{id}/comments", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		assert.NoError(t, err)
		assert.NoError(t, json.NewEncoder(w).Encode(make([]github.PullRequestComment, lineComments[id])))
	})

	return mux
}

// listedReview is a review as the reviews API returns it: unlike in a webhook, the state is in upper case.
func listedReview(id int64, login, state, body string) *github.PullRequestReview {
	return &github.PullRequestReview{
		ID:    github.Ptr(id),
		User:  &github.User{Login: github.Ptr(login)},
		State: github.Ptr(strings.ToUpper(state)),
		Body:  github.Ptr(body),
	}
}

func TestPullRequestReviewEventCompletesSubtask(t *testing.T) {
	tests := []struct {
		name         string
		state        string
		body         string
		commentCount int
		disabled     bool
		completed    any
	}{
		{name: "approved without body or line comments", state: "approved", completed: true},
		{name: "approved with a blank body", state: "approved", body: " \r\n", completed: true},
		{name: "approved with a body", state: "approved", body: "LGTM!", completed: false},
		{name: "approved with a line comment", state: "approved", commentCount: 1, completed: false},
		{name: "commented", state: "commented", completed: false},
		{name: "changes requested", state: "changes_requested", body: "Please fix.", completed: false},
		{name: "approved while disabled", state: "approved", disabled: true},
		{name: "commented while disabled", state: "commented", body: "Why?", disabled: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			asanaMux, update, posted := serveReviewSubtask(t)

			pr := loadRequestReviewSubmittedEvent()
			pr.Review.State = github.Ptr(test.state)
			pr.Review.Body = github.Ptr(test.body)

			live := *pr.PullRequest
			live.RequestedReviewers = nil
			githubMux := serveReviewedPullRequest(t, &live, map[int64]int{pr.Review.GetID(): test.commentCount},
				[]*github.PullRequestReview{listedReview(pr.Review.GetID(), pr.Review.User.GetLogin(), test.state, test.body)})

			conf, err := LoadConfig(nil)
			require.NoError(t, err)
			conf.CompleteSubtaskOnApprove = !test.disabled
			conf.Accounts = map[GithubLogin]AsanaGID{"keitap": requester.AsanaUserGID}

			h := NewHandler(conf, newFakeAsanaClient(t, asanaMux), newFakeGitHubClient(t, githubMux))
			require.NoError(t, h.handlePullRequestReviewEvent(pr))

			assert.True(t, *posted)
			assert.Equal(t, requester.AsanaUserGID, update["assignee"])

			if test.disabled {
				assert.NotContains(t, update, "completed")
			} else {
				assert.Equal(t, test.completed, update["completed"])
			}
		})
	}
}

// newLivePullRequestServer serves the pull request as GitHub's current state of it.
func newLivePullRequestServer(t *testing.T, repo string, pr *github.PullRequest) *github.Client {
	t.Helper()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /repos/"+repo+"/pulls/"+strconv.Itoa(pr.GetNumber()), func(w http.ResponseWriter, r *http.Request) {
		assert.NoError(t, json.NewEncoder(w).Encode(pr))
	})

	return newFakeGitHubClient(t, mux)
}

const pinnedPRURL = "https://github.com/example/project/pull/1"

// pinnedPRComment is a story as Asana returns it: Asana rewrites the html_text it was given.
func pinnedPRComment(gid, prURL string, pinned bool) map[string]any {
	return map[string]any{
		"gid":       gid,
		"is_pinned": pinned,
		"text":      "📋 [open] Pull request #1: title by Requester\n\n1 changed files (+2 -3)\n\n" + signature,
		"html_text": `<body>📋 <code>[<strong>open</strong>] <a href="` + prURL + `">Pull request #1: title</a> by ` +
			`<a href="https://app.asana.com/0/100/" data-asana-dynamic="true">https://app.asana.com/0/100/</a></code>` +
			"\n\n<code><strong>1</strong> changed files (<strong>+2 -3</strong>)</code>\n\n<code>" + signature + "</code></body>",
	}
}

type asanaWrite struct {
	Method, Path string
	Pinned       any
	Status       string
}

// otherComments are comments of other pull requests on the same task, and a manual comment linking this one.
var otherComments = []map[string]any{
	pinnedPRComment("other-repo", "https://github.com/example/other/pull/1", true),
	pinnedPRComment("other-number", "https://github.com/example/project/pull/10", true),
	{"gid": "manual", "is_pinned": true, "text": "see the PR", "html_text": `<body><a href="` + pinnedPRURL + `">PR</a></body>`},
}

func TestPullRequestEventSyncsComments(t *testing.T) {
	target := pinnedPRComment("target", pinnedPRURL, true)
	unpinnedTarget := pinnedPRComment("target", pinnedPRURL, false)
	duplicate := pinnedPRComment("duplicate", pinnedPRURL, true)
	unpinnedDuplicate := pinnedPRComment("duplicate", pinnedPRURL, false)

	put := func(gid string, pinned bool, status string) asanaWrite {
		return asanaWrite{Method: http.MethodPut, Path: "/stories/" + gid, Pinned: pinned, Status: status}
	}
	created := asanaWrite{Method: http.MethodPost, Path: "/tasks/42/stories", Pinned: true, Status: "open"}
	createdUnpinned := func(status string) asanaWrite {
		return asanaWrite{Method: http.MethodPost, Path: "/tasks/42/stories", Status: status}
	}

	tests := []struct {
		name         string
		action       string
		payloadState string
		liveState    string
		liveMerged   bool
		liveDraft    bool
		comments     [][]map[string]any
		expected     []asanaWrite
	}{
		{name: "new pull request", action: "opened", liveState: "open", expected: []asanaWrite{created}},
		{name: "push to the pull request", action: "synchronize", liveState: "open", comments: [][]map[string]any{{target}}, expected: []asanaWrite{put("target", true, "open")}},
		{name: "close", action: "closed", liveState: "closed", comments: [][]map[string]any{{target}}, expected: []asanaWrite{put("target", false, "closed")}},
		{name: "merge", action: "closed", liveState: "closed", liveMerged: true, comments: [][]map[string]any{{target}}, expected: []asanaWrite{put("target", false, "merged")}},
		{name: "convert to draft", action: "converted_to_draft", liveState: "open", liveDraft: true, comments: [][]map[string]any{{target}}, expected: []asanaWrite{put("target", true, "draft")}},
		{name: "ready for review", action: "ready_for_review", liveState: "open", comments: [][]map[string]any{{target}}, expected: []asanaWrite{put("target", true, "open")}},
		{name: "reopen", action: "reopened", liveState: "open", comments: [][]map[string]any{{unpinnedTarget}}, expected: []asanaWrite{put("target", true, "open")}},
		{name: "close without a comment", action: "closed", liveState: "closed", expected: []asanaWrite{createdUnpinned("closed")}},
		{name: "Asana link added after the merge", action: "edited", liveState: "closed", liveMerged: true, expected: []asanaWrite{createdUnpinned("merged")}},
		{name: "re-run of a push event after the merge", action: "synchronize", payloadState: "open", liveState: "closed", liveMerged: true, comments: [][]map[string]any{{target}}, expected: []asanaWrite{put("target", false, "merged")}},
		{name: "re-run of a close event after reopening", action: "closed", payloadState: "closed", liveState: "open", comments: [][]map[string]any{{unpinnedTarget}}, expected: []asanaWrite{put("target", true, "open")}},
		{
			name: "duplicate comment on a later page while open", action: "labeled", liveState: "open",
			comments: [][]map[string]any{{target}, {duplicate}},
			expected: []asanaWrite{put("target", true, "open"), put("duplicate", false, "open")},
		},
		{
			name: "duplicate comment already unpinned", action: "labeled", liveState: "open",
			comments: [][]map[string]any{{target, unpinnedDuplicate}},
			expected: []asanaWrite{put("target", true, "open")},
		},
		{
			name: "duplicate comments on merge", action: "closed", liveState: "closed", liveMerged: true,
			comments: [][]map[string]any{{target, duplicate}},
			expected: []asanaWrite{put("target", false, "merged"), put("duplicate", false, "merged")},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			payload := pinnedPREvent(test.action, test.payloadState)
			live := pinnedPR(test.liveState, test.liveMerged)
			live.Draft = github.Ptr(test.liveDraft)

			writes := serveTaskStories(t, append([][]map[string]any{otherComments}, test.comments...), 0)

			h := NewHandler(&Config{}, newFakeAsanaClient(t, writes.mux), newLivePullRequestServer(t, "example/project", live))
			require.NoError(t, h.handlePullRequestEvent(payload))

			assert.Equal(t, test.expected, writes.got)
		})
	}
}

func TestPullRequestEventWithoutAsanaTask(t *testing.T) {
	tests := []struct {
		name        string
		payloadBody string
		liveBody    string
	}{
		{name: "no Asana task in the description", payloadBody: "no task"},
		{name: "Asana task removed from the description", payloadBody: "https://app.asana.com/0/1/42", liveBody: "no task"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			payload := pinnedPREvent("edited", "open")
			payload.PullRequest.Body = github.Ptr(test.payloadBody)
			live := pinnedPR("open", false)
			live.Body = github.Ptr(test.liveBody)

			var gh *github.Client
			if test.liveBody == "" {
				gh = newFakeGitHubClient(t, failOnRequest(t, "GitHub"))
			} else {
				gh = newLivePullRequestServer(t, "example/project", live)
			}

			h := NewHandler(&Config{}, newFakeAsanaClient(t, failOnRequest(t, "Asana")), gh)
			require.NoError(t, h.handlePullRequestEvent(payload))
		})
	}
}

func TestPullRequestEventErrors(t *testing.T) {
	t.Run("GitHub API failure leaves Asana untouched", func(t *testing.T) {
		gh := newFakeGitHubClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
		}))
		h := NewHandler(&Config{}, newFakeAsanaClient(t, failOnRequest(t, "Asana")), gh)
		require.ErrorContains(t, h.handlePullRequestEvent(pinnedPREvent("synchronize", "open")), "503")
	})

	t.Run("Asana rejects the update", func(t *testing.T) {
		writes := serveTaskStories(t, [][]map[string]any{{pinnedPRComment("target", pinnedPRURL, true)}}, http.StatusForbidden)

		h := NewHandler(&Config{}, newFakeAsanaClient(t, writes.mux), newLivePullRequestServer(t, "example/project", pinnedPR("closed", true)))
		err := h.handlePullRequestEvent(pinnedPREvent("closed", "closed"))
		require.ErrorContains(t, err, "403")
		require.ErrorContains(t, err, "story is not editable")
	})
}

func TestPullRequestEventReviewSubtasks(t *testing.T) {
	requested := []*github.User{{Login: github.Ptr(reviewer.GitHubLogin)}}

	tests := []struct {
		name              string
		action            string
		requestedReviewer *github.User
		liveReviewers     []*github.User
		expected          []string
	}{
		{name: "reviewer requested on the live pull request", action: "synchronize", liveReviewers: requested, expected: []string{"✍️ Code review: #1 " + reviewer.String()}},
		{
			name: "reviewer who reviewed before the request event ran", action: "review_requested",
			requestedReviewer: requested[0],
			expected:          []string{"✍️ Code review: #1 " + reviewer.String()},
		},
		{name: "reviewer whose request was removed", action: "review_request_removed", requestedReviewer: requested[0]},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			payload := pinnedPREvent(test.action, "open")
			payload.RequestedReviewer = test.requestedReviewer
			live := pinnedPR("open", false)
			live.RequestedReviewers = test.liveReviewers

			writes := serveTaskStories(t, nil, 0)
			writes.mux.HandleFunc("GET /users/"+reviewer.AsanaUserGID, func(w http.ResponseWriter, r *http.Request) {
				writeAsanaPage(t, w, map[string]string{"gid": reviewer.AsanaUserGID, "name": reviewer.Name}, "")
			})
			writes.mux.HandleFunc("GET /tasks/42/subtasks", func(w http.ResponseWriter, r *http.Request) {
				writeAsanaPage(t, w, []map[string]string{}, "")
			})

			var created []string
			writes.mux.HandleFunc("POST /tasks", func(w http.ResponseWriter, r *http.Request) {
				var body struct{ Data map[string]any }
				assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
				name, _ := body.Data["name"].(string)
				created = append(created, name)
				writeAsanaPage(t, w, map[string]string{"gid": "sub-1"}, "")
			})

			conf := &Config{Accounts: map[GithubLogin]AsanaGID{reviewer.GitHubLogin: reviewer.AsanaUserGID}}
			h := NewHandler(conf, newFakeAsanaClient(t, writes.mux), newLivePullRequestServer(t, "example/project", live))
			require.NoError(t, h.handlePullRequestEvent(payload))

			assert.Equal(t, test.expected, created)
		})
	}
}

func pinnedPR(state string, merged bool) *github.PullRequest {
	return &github.PullRequest{
		Number:       github.Ptr(1),
		State:        github.Ptr(state),
		Merged:       github.Ptr(merged),
		Title:        github.Ptr("title"),
		Body:         github.Ptr("task: https://app.asana.com/0/1/42"),
		HTMLURL:      github.Ptr(pinnedPRURL),
		ChangedFiles: github.Ptr(1),
		Additions:    github.Ptr(2),
		Deletions:    github.Ptr(3),
		User:         &github.User{Login: github.Ptr("author")},
	}
}

// pinnedPREvent is an event whose payload may predate the live pull request.
func pinnedPREvent(action, state string) *github.PullRequestEvent {
	pr := pinnedPR(state, false)
	pr.Title = github.Ptr("title in the payload")

	return &github.PullRequestEvent{
		Action:      github.Ptr(action),
		Number:      github.Ptr(1),
		Repo:        &github.Repository{Name: github.Ptr("project"), Owner: &github.User{Login: github.Ptr("example")}},
		PullRequest: pr,
	}
}

var commentStatus = regexp.MustCompile(`^<body>\S+ <strong>(\w+)</strong>:`)

func failOnRequest(t *testing.T, service string) http.Handler {
	t.Helper()

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected %s request: %s %s", service, r.Method, r.URL.Path)
	})
}

type storyWrites struct {
	mux *http.ServeMux
	got []asanaWrite
}

// serveTaskStories serves the stories of task 42 one page per element and records comment writes.
// failStatus, when set, rejects every write with that status and an Asana error body.
func serveTaskStories(t *testing.T, pages [][]map[string]any, failStatus int) *storyWrites {
	t.Helper()

	sw := &storyWrites{mux: http.NewServeMux()}

	sw.mux.HandleFunc("GET /tasks/42/stories", func(w http.ResponseWriter, r *http.Request) {
		fields := r.URL.Query().Get("opt_fields")
		assert.Contains(t, fields, "html_text")
		assert.Contains(t, fields, "is_pinned")

		page := 0
		if offset := r.URL.Query().Get("offset"); offset != "" {
			page, _ = strconv.Atoi(offset)
		}

		var data []map[string]any
		if page < len(pages) {
			data = pages[page]
		}

		next := ""
		if page+1 < len(pages) {
			next = strconv.Itoa(page + 1)
		}

		writeAsanaPage(t, w, data, next)
	})

	write := func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Data map[string]any }
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))

		html, _ := body.Data["html_text"].(string)
		assert.Contains(t, html, pinnedPRURL)
		assert.Contains(t, html, "#1 title</a>", "the comment shows the live title, not the payload's")

		status := ""
		if m := commentStatus.FindStringSubmatch(html); m != nil {
			status = strings.ToLower(m[1])
		}

		sw.got = append(sw.got, asanaWrite{Method: r.Method, Path: r.URL.Path, Pinned: body.Data["is_pinned"], Status: status})

		if failStatus != 0 {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(failStatus)
			_, _ = w.Write([]byte(`{"errors":[{"message":"story is not editable"}]}`))

			return
		}

		writeAsanaPage(t, w, map[string]string{"gid": "written"}, "")
	}
	sw.mux.HandleFunc("POST /tasks/42/stories", write)
	sw.mux.HandleFunc("PUT /stories/{gid}", write)

	return sw
}
