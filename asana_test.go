package githubasana

import (
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"
	"time"

	"bitbucket.org/mikehouston/asana-go"
	"github.com/google/go-github/v74/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	projectID                 = "1200261405938356"
	storyID                   = "1209537017377484"
	emptyTaskID               = "1209536608330908"
	hasSignatureCommentTaskID = "1209536608330906"

	// Every character Asana's html_text needs escaped, or has decoded wrongly before.
	specialChars = `"Draft" isn't <b>bold</b> & more`
)

var (
	asanaToken = ""
	taskID     = ""

	requester = &Account{
		Name:         "Keita Kitamura",
		AsanaUserGID: "5590853215184",
		GitHubLogin:  "keitap",
	}

	reviewer = &Account{
		Name:         "Keita Kitamura",
		AsanaUserGID: "2540808972045",
		GitHubLogin:  "keitap",
	}
)

func init() {
	asanaToken = os.Getenv("ASANA_TOKEN")
}

// requireAsanaToken guards tests that hit the live Asana API. It skips only
// when SKIP_INTEGRATION_TEST is explicitly set (e.g. Dependabot runs, which
// have no access to secrets); otherwise a missing token fails loudly so a
// misconfigured secret is not silently treated as a pass.
func requireAsanaToken(t *testing.T) {
	t.Helper()

	if os.Getenv("SKIP_INTEGRATION_TEST") == "true" {
		t.Skip("SKIP_INTEGRATION_TEST is set; skipping Asana integration test")
	}

	if asanaToken == "" {
		t.Fatal("ASANA_TOKEN is not set (set SKIP_INTEGRATION_TEST=true to skip integration tests)")
	}
}

func createTask() string {
	if taskID != "" {
		return taskID
	}

	c := asana.NewClientWithAccessToken(asanaToken)

	req := &asana.CreateTaskRequest{
		TaskBase: asana.TaskBase{
			Name:  "Test " + time.Now().Format(time.RFC3339),
			Notes: "This task is for testing purpose.\nNo problem to delete as you like.",
		},
		Projects: []string{projectID},
	}

	task, err := c.CreateTask(req)
	if err != nil {
		panic(err)
	}

	taskID = task.ID

	return taskID
}

func TestParseAsanaTaskLink(t *testing.T) {
	tests := []struct {
		name        string
		text        string
		workspaceID string
		projectID   string
		taskID      string
	}{
		{
			name:        `v0 full screen URL`,
			text:        `Here is the Asana task URL that you should read before doing code review.\r\nhttps://app.asana.com/0/364167036366785/1162650948650897/f\r\n`,
			workspaceID: ``,
			projectID:   `364167036366785`,
			taskID:      `1162650948650897`,
		},
		{
			name:        `v0 no full screen URL`,
			text:        `Task URL: https://app.asana.com/0/364167036366785/1162650948650897`,
			workspaceID: ``,
			projectID:   `364167036366785`,
			taskID:      `1162650948650897`,
		},
		{
			name:        `v1 URL without projectID`,
			text:        `Here is the Asana task URL that you should read before doing code review.\r\nhttps://app.asana.com/1/5590853349337/task/1209347772587937?focus=true\r\n`,
			workspaceID: `5590853349337`,
			projectID:   ``,
			taskID:      `1209347772587937`,
		},
		{
			name:        `v1 URL without projectID no query`,
			text:        `Here is the Asana task URL that you should read before doing code review.\r\nhttps://app.asana.com/1/5590853215187/task/1162650948650897\r\n`,
			workspaceID: `5590853215187`,
			projectID:   ``,
			taskID:      `1162650948650897`,
		},
		{
			name:        `v1 URL with projectID`,
			text:        `Task URL: https://app.asana.com/1/5590853215187/project/364167036366785/task/1162650948650897?focus=true`,
			workspaceID: `5590853215187`,
			projectID:   ``,
			taskID:      `1162650948650897`,
		},
		{
			name:        `No task URL`,
			text:        `Lorem ipsum dolor sit amet, consectetur adipiscing elit.`,
			workspaceID: ``,
			projectID:   ``,
			taskID:      ``,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			workspaceID, projectID, taskID := parseAsanaTaskLink(test.text)
			assert.Equal(t, test.workspaceID, workspaceID)
			assert.Equal(t, test.projectID, projectID)
			assert.Equal(t, test.taskID, taskID)
		})
	}
}

func TestCreatePullRequestCommentText(t *testing.T) {
	requester := &Account{Name: "Requester", AsanaUserGID: "1", GitHubLogin: "requester"}
	pr := func(state string, draft, merged bool, labels ...string) *github.PullRequestEvent {
		ls := make([]*github.Label, 0, len(labels))
		for _, l := range labels {
			ls = append(ls, &github.Label{Name: github.Ptr(l)})
		}

		return &github.PullRequestEvent{PullRequest: &github.PullRequest{
			Number: github.Ptr(47), Title: github.Ptr(`feat: <b>bold</b> & "don't"`), HTMLURL: github.Ptr("https://github.com/owner/repo/pull/47"),
			State: github.Ptr(state), Draft: github.Ptr(draft), Merged: github.Ptr(merged),
			ChangedFiles: github.Ptr(6), Additions: github.Ptr(553), Deletions: github.Ptr(117), Labels: ls,
		}}
	}
	comment := func(state, labels string) string {
		return "<body>" + state + `: <a href="https://github.com/owner/repo/pull/47">#47 feat: &lt;b&gt;bold&lt;/b&gt; &amp; "don't"</a>` + "\n" +
			`by <a data-asana-gid="1"/> · <strong>6</strong> changed files (+553 -117)` + labels + "\n" +
			"#github-asana-request-review</body>"
	}

	tests := []struct {
		name     string
		pr       *github.PullRequestEvent
		expected string
	}{
		{"open", pr("open", false, false), comment("🟢 <strong>Open</strong>", "")},
		{"draft", pr("open", true, false), comment("⚪ <strong>Draft</strong>", "")},
		{"merged", pr("closed", false, true), comment("🟣 <strong>Merged</strong>", "")},
		{"closed without merging", pr("closed", false, false), comment("🔴 <strong>Closed</strong>", "")},
		{"closed draft", pr("closed", true, false), comment("🔴 <strong>Closed</strong>", "")},
		{"labels sorted and separated by spaces", pr("open", false, false, "enhancement", "bug"), comment("🟢 <strong>Open</strong>", " · #<strong>bug</strong> #<strong>enhancement</strong>")},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := createPullRequestCommentText(requester, test.pr)
			assert.Equal(t, test.expected, got)
			assert.Equal(t, "https://github.com/owner/repo/pull/47", linkedPullRequest(got), "the pull request link comes first")
		})
	}
}

func TestEscapeAsanaURL(t *testing.T) {
	assert.Equal(t, "https://example.com/a?b=1&amp;c=%22d%22", escapeAsanaURL(`https://example.com/a?b=1&c="d"`))
}

func TestBuildReviewCommentHTML(t *testing.T) {
	reviewURL := "https://github.com/owner/repo/pull/1#pullrequestreview-123"
	reviewerPermalink := `<a data-asana-gid="12345"/>`
	withComments := func(state, comments, quote string) string {
		return `<body>` + state + ` · <a href="` + reviewURL + `">` + comments + `</a> by ` + reviewerPermalink + quote + `</body>`
	}
	withoutComments := func(state, quote string) string {
		return `<body>` + state + ` by ` + reviewerPermalink + ` · <a href="` + reviewURL + `">View review</a>` + quote + `</body>`
	}
	approved := "✅ <strong>Approved</strong>"

	tests := []struct {
		name         string
		state, body  string
		commentCount int
		expected     string
	}{
		{"approved without comments", "approved", "", 0, withoutComments(approved, "")},
		{"approved with multiple comments", "approved", "", 3, withComments(approved, "💬 3 comments", "")},
		{"approved with single comment", "approved", "", 1, withComments(approved, "💬 1 comment", "")},
		{"approved with body and comments", "approved", "LGTM!", 3, withComments(approved, "💬 3 comments", "<blockquote>LGTM!</blockquote>")},
		{"approved with body only", "approved", "LGTM!", 0, withoutComments(approved, "<blockquote>LGTM!</blockquote>")},
		{"changes_requested with comments", "changes_requested", "Please fix", 2, withComments("❗️ <strong>Changes requested</strong>", "💬 2 comments", "<blockquote>Please fix</blockquote>")},
		{"commented with single comment shows the comment emoji once", "commented", "", 1, withComments("💬 <strong>Commented</strong>", "1 comment", "")},
		{"commented with multiple comments shows the comment emoji once", "commented", "", 5, withComments("💬 <strong>Commented</strong>", "5 comments", "")},
		{"body with whitespace is trimmed", "approved", "  LGTM!  ", 0, withoutComments(approved, "<blockquote>LGTM!</blockquote>")},
		{"body with markdown blockquote is escaped", "approved", "> quoted", 0, withoutComments(approved, "<blockquote>&gt; quoted</blockquote>")},
		{"body with html special chars is escaped", "approved", `a <b> & "c"`, 0, withoutComments(approved, `<blockquote>a &lt;b&gt; &amp; "c"</blockquote>`)},
		{"body with quotes keeps them as typed", "approved", `don't "quote"`, 0, withoutComments(approved, `<blockquote>don't "quote"</blockquote>`)},
		{
			"approved with comments and multiline blockquote body",
			"approved", "> quoted line from a previous comment\n\nPlease keep a record of the source in the PR.", 3,
			withComments(approved, "💬 3 comments", "<blockquote>&gt; quoted line from a previous comment\n\nPlease keep a record of the source in the PR.</blockquote>"),
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := buildReviewCommentHTML(reviewURL, test.state, reviewerPermalink, test.body, test.commentCount)
			assert.Equal(t, test.expected, got)
		})
	}
}

func TestAddPullRequestCommentToTask(t *testing.T) {
	requireAsanaToken(t)

	c := asana.NewClientWithAccessToken(asanaToken)

	pr := loadRequestReviewRequestedEvent()
	pr.PullRequest.Title = github.Ptr(specialChars)
	pr.PullRequest.Labels = []*github.Label{{Name: github.Ptr(specialChars)}}

	taskID := createTask()

	story, err := AddPullRequestCommentToTask(c, taskID, requester, pr, true)
	require.NoError(t, err)

	shown := html.UnescapeString(fetchStory(t, c, story.ID).HTMLText)
	assert.Contains(t, shown, "#1 "+specialChars+"</a>")
	assert.Contains(t, shown, "#<strong>"+specialChars+"</strong>")
}

func TestFindPullRequestComments(t *testing.T) {
	requireAsanaToken(t)

	c := asana.NewClientWithAccessToken(asanaToken)

	tests := []struct {
		name     string
		taskID   string
		expected bool
	}{
		{name: "has comment", taskID: hasSignatureCommentTaskID, expected: true},
		{name: "no comment", taskID: emptyTaskID, expected: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			// The comment on the task was written by an older version for this pull request.
			comments, err := findPullRequestComments(c, test.taskID, "https://github.com/keitap/github-actions-test/pull/1")
			require.NoError(t, err)
			assert.Equal(t, test.expected, len(comments) > 0)
		})
	}
}

// newFakeAsanaClient returns a client pointed at a local fake Asana API.
func newFakeAsanaClient(t *testing.T, handler http.Handler) *asana.Client {
	t.Helper()

	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	c := asana.NewClient(srv.Client())

	u, err := url.Parse(srv.URL)
	require.NoError(t, err)

	c.BaseURL = u

	return c
}

func writeAsanaPage(t *testing.T, w http.ResponseWriter, data any, nextOffset string) {
	t.Helper()

	resp := map[string]any{"data": data}
	if nextOffset != "" {
		resp["next_page"] = map[string]string{"offset": nextOffset}
	}

	w.Header().Set("Content-Type", "application/json")
	require.NoError(t, json.NewEncoder(w).Encode(resp))
}

// TestFindPullRequestCommentsAcrossPages reproduces the duplicate comment incident:
// the stories endpoint returns entries oldest first, so on a task with more
// than 100 stories the bot's comment only appears on a later page.
func TestFindPullRequestCommentsAcrossPages(t *testing.T) {
	fillerPage := make([]map[string]string, 100)
	for i := range fillerPage {
		fillerPage[i] = map[string]string{"gid": fmt.Sprintf("sys-%d", i), "text": "changed the due date"}
	}

	tests := []struct {
		name       string
		secondPage []map[string]string
		expectedID string
	}{
		{
			name: "comment on second page is found",
			secondPage: []map[string]string{
				{"gid": "story-101", "text": "PR comment\n\n" + signature, "html_text": `<body><a href="https://github.com/owner/repo/pull/1">PR</a></body>`},
			},
			expectedID: "story-101",
		},
		{
			name:       "no comment on any page",
			secondPage: []map[string]string{{"gid": "sys-101", "text": "liked the task"}},
			expectedID: "",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			mux := http.NewServeMux()
			mux.HandleFunc("/tasks/42/stories", func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Query().Get("offset") {
				case "":
					writeAsanaPage(t, w, fillerPage, "page2")
				case "page2":
					writeAsanaPage(t, w, test.secondPage, "")
				default:
					http.Error(w, "unexpected offset", http.StatusBadRequest)
				}
			})

			c := newFakeAsanaClient(t, mux)

			comments, err := findPullRequestComments(c, "42", "https://github.com/owner/repo/pull/1")
			require.NoError(t, err)

			if test.expectedID == "" {
				assert.Empty(t, comments)
			} else {
				require.Len(t, comments, 1)
				assert.Equal(t, test.expectedID, comments[0].ID)
			}
		})
	}
}

func TestFindCodeReviewSubtaskAcrossPages(t *testing.T) {
	fillerPage := make([]map[string]string, 100)
	for i := range fillerPage {
		fillerPage[i] = map[string]string{"gid": fmt.Sprintf("sub-%d", i), "name": fmt.Sprintf("subtask %d", i)}
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/tasks/42/subtasks", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("offset") {
		case "":
			writeAsanaPage(t, w, fillerPage, "page2")
		case "page2":
			writeAsanaPage(t, w, []map[string]string{
				{"gid": "sub-101", "name": "✍️ Code review: #123 Keita Kitamura (@keitap)"},
			}, "")
		default:
			http.Error(w, "unexpected offset", http.StatusBadRequest)
		}
	})

	c := newFakeAsanaClient(t, mux)

	subtask, err := FindCodeReviewSubtask(c, "42", 123, "keitap", "https://github.com/owner/repo/pull/123")
	require.NoError(t, err)
	require.NotNil(t, subtask)
	assert.Equal(t, "sub-101", subtask.ID)
}

func TestUpdateCodeReviewSubtaskAssignee(t *testing.T) {
	tests := []struct {
		name        string
		assigneeGID string
	}{
		{name: "with assignee", assigneeGID: reviewer.AsanaUserGID},
		{name: "without assignee"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var body struct {
				Data map[string]any `json:"data"`
			}

			mux := http.NewServeMux()
			mux.HandleFunc("/tasks/sub-1", func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, http.MethodPut, r.Method)
				assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
				writeAsanaPage(t, w, map[string]string{"gid": "sub-1"}, "")
			})

			pr := loadRequestReviewRequestedEvent()

			err := UpdateCodeReviewSubtask(newFakeAsanaClient(t, mux), &asana.Task{ID: "sub-1"}, requester, test.assigneeGID, pr)
			require.NoError(t, err)

			assert.Contains(t, body.Data, "html_notes")

			if test.assigneeGID != "" {
				assert.Equal(t, test.assigneeGID, body.Data["assignee"])
				assert.Equal(t, false, body.Data["completed"])
			} else {
				assert.NotContains(t, body.Data, "assignee")
				assert.NotContains(t, body.Data, "completed")
			}
		})
	}
}

func TestUpdatePullRequestComment(t *testing.T) {
	requireAsanaToken(t)

	c := asana.NewClientWithAccessToken(asanaToken)

	pr := loadRequestReviewRequestedEvent()

	pr.PullRequest.Title = github.Ptr(specialChars)
	text := createPullRequestCommentText(requester, pr)

	// Unpinning is what the SDK cannot do, so check that Asana honours it, then restore the pin.
	for _, pinned := range []bool{false, true} {
		require.NoError(t, updatePullRequestComment(c, storyID, text, pinned))

		story := fetchStory(t, c, storyID)
		assert.Equal(t, pinned, story.IsPinned)
		assert.Contains(t, html.UnescapeString(story.HTMLText), "#1 "+specialChars+"</a>")
	}
}

// fetchStory and fetchTaskNotes read what Asana stored, not what was sent: Asana rewrites the markup
// (" becomes &quot;), so callers compare the unescaped text, which is what Asana shows.
type fetchedStory struct {
	IsPinned bool   `json:"is_pinned"`
	HTMLText string `json:"html_text"`
}

func fetchStory(t *testing.T, c *asana.Client, storyID string) fetchedStory {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, c.BaseURL.JoinPath("stories", url.PathEscape(storyID)).String()+"?opt_fields=is_pinned,html_text", nil)
	require.NoError(t, err)

	resp, err := c.HTTPClient.Do(req)
	require.NoError(t, err)

	defer resp.Body.Close()

	require.Equal(t, http.StatusOK, resp.StatusCode)

	var body struct {
		Data fetchedStory `json:"data"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))

	return body.Data
}

func TestCodeReviewSubtask(t *testing.T) {
	requireAsanaToken(t)

	c := asana.NewClientWithAccessToken(asanaToken)

	var subtask *asana.Task

	t.Run("AddCodeReviewSubtask", func(t *testing.T) {
		pr := loadRequestReviewRequestedEvent()
		pr.PullRequest.Title = github.Ptr(specialChars)
		pr.PullRequest.Labels = []*github.Label{{Name: github.Ptr(specialChars)}}

		taskID := createTask()
		due := asana.Date(time.Now().AddDate(0, 0, 3))

		var err error
		subtask, err = AddCodeReviewSubtask(c, taskID, 123, requester, reviewer, due, pr)
		require.NoError(t, err)

		shown := html.UnescapeString(fetchTaskNotes(t, c, subtask.ID))
		assert.Contains(t, shown, ": "+specialChars+"</a>")
		assert.Contains(t, shown, specialChars+"</strong>")
	})

	t.Run("UpdateCodeReviewSubtask", func(t *testing.T) {
		pr := loadRequestReviewRequestedEvent()
		pr.PullRequest.Title = github.Ptr("updated " + specialChars)

		require.NoError(t, UpdateCodeReviewSubtask(c, subtask, requester, "", pr))
		assert.Contains(t, html.UnescapeString(fetchTaskNotes(t, c, subtask.ID)), ": updated "+specialChars+"</a>")
	})

	t.Run("FindCodeReviewSubtask", func(t *testing.T) {
		found, err := FindCodeReviewSubtask(c, createTask(), 123, reviewer.GitHubLogin, loadRequestReviewRequestedEvent().PullRequest.GetHTMLURL())
		require.NoError(t, err)
		require.NotNil(t, found)
		assert.Equal(t, subtask.ID, found.ID)
	})

	t.Run("AddCodeReviewSubtaskComment", func(t *testing.T) {
		pr := loadRequestReviewSubmittedEvent()

		_, err := AddCodeReviewSubtaskComment(c, subtask, requester, reviewer, pr, 3, nil)
		require.NoError(t, err)
	})

	t.Run("AddCodeReviewSubtaskComment with blockquote body", func(t *testing.T) {
		pr := loadRequestReviewSubmittedEvent()

		// A review body starting with a markdown blockquote previously made the
		// Asana html_text invalid and rendered the whole comment as raw HTML.
		// Posting it to Asana verifies the escaped html_text renders correctly.
		pr.Review.Body = github.Ptr("> quoted line from a previous comment\n\nPlease keep a record of the source in the PR.")

		_, err := AddCodeReviewSubtaskComment(c, subtask, requester, reviewer, pr, 3, nil)
		require.NoError(t, err)
	})

	t.Run("AddCodeReviewSubtaskComment shows special characters in the body as typed", func(t *testing.T) {
		pr := loadRequestReviewSubmittedEvent()
		pr.Review.Body = github.Ptr(specialChars)

		story, err := AddCodeReviewSubtaskComment(c, subtask, requester, reviewer, pr, 0, nil)
		require.NoError(t, err)
		assert.Contains(t, html.UnescapeString(fetchStory(t, c, story.ID).HTMLText), "<blockquote>"+specialChars+"</blockquote>")
	})
}

func TestCodeReviewSubtaskCompletion(t *testing.T) {
	requireAsanaToken(t)

	c := asana.NewClientWithAccessToken(asanaToken)

	subtask, err := AddCodeReviewSubtask(c, createTask(), 124, requester, reviewer, asana.Date(time.Now().AddDate(0, 0, 3)), loadRequestReviewRequestedEvent())
	require.NoError(t, err)

	t.Run("AddCodeReviewSubtaskComment completes the subtask", func(t *testing.T) {
		pr := loadRequestReviewSubmittedEvent()
		pr.Review.Body = github.Ptr("")

		_, err := AddCodeReviewSubtaskComment(c, subtask, requester, reviewer, pr, 0, new(true))
		require.NoError(t, err)

		fetched := &asana.Task{ID: subtask.ID}
		require.NoError(t, fetched.Fetch(c))
		assert.True(t, *fetched.Completed)
	})

	t.Run("FindCodeReviewSubtask finds a completed subtask", func(t *testing.T) {
		found, err := FindCodeReviewSubtask(c, createTask(), 124, reviewer.GitHubLogin, loadRequestReviewRequestedEvent().PullRequest.GetHTMLURL())
		require.NoError(t, err)
		require.NotNil(t, found)
		assert.Equal(t, subtask.ID, found.ID)
	})

	t.Run("UpdateCodeReviewSubtask reopens a re-requested subtask", func(t *testing.T) {
		err := UpdateCodeReviewSubtask(c, subtask, requester, reviewer.AsanaUserGID, loadRequestReviewRequestedEvent())
		require.NoError(t, err)

		fetched := &asana.Task{ID: subtask.ID}
		require.NoError(t, fetched.Fetch(c))
		assert.False(t, *fetched.Completed)
		assert.Equal(t, reviewer.AsanaUserGID, fetched.Assignee.ID)
	})
}

func TestFindCodeReviewSubtask(t *testing.T) {
	const reviewSubtask = "✍️ Code review: #123 Keita Kitamura (@keitap)"

	tests := []struct {
		name       string
		subtasks   []string
		notes      string
		expectedID string
		wantErr    bool
	}{
		{name: "manual subtask before the review subtask", subtasks: []string{"Keita KitamuraとQA確認", reviewSubtask}, expectedID: "sub-1"},
		{name: "another pull request", subtasks: []string{"✍️ Code review: #1234 Keita Kitamura (@keitap)"}},
		{name: "another reviewer", subtasks: []string{"✍️ Code review: #123 Keita Kitamura (@keitap-2nd)"}},
		{name: "reviewer renamed in Asana", subtasks: []string{"✍️ Code review: #123 Kitamura Keita (@keitap)"}, expectedID: "sub-0"},
		{name: "multiple review subtasks", subtasks: []string{reviewSubtask, reviewSubtask}, wantErr: true},
		{name: "same repository", subtasks: []string{reviewSubtask}, notes: `<body><a href="https://github.com/owner/repo/pull/123">#123: title</a></body>`, expectedID: "sub-0"},
		{name: "another repository", subtasks: []string{reviewSubtask}, notes: `<body><a href="https://github.com/owner/other/pull/123">#123: title</a></body>`},
		{name: "PR link removed by hand", subtasks: []string{reviewSubtask}, notes: `<body>review this</body>`, expectedID: "sub-0"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			page := make([]map[string]string, len(test.subtasks))
			for i, name := range test.subtasks {
				page[i] = map[string]string{"gid": fmt.Sprintf("sub-%d", i), "name": name, "html_notes": test.notes}
			}

			mux := http.NewServeMux()
			mux.HandleFunc("/tasks/42/subtasks", func(w http.ResponseWriter, r *http.Request) {
				assert.Contains(t, r.URL.Query().Get("opt_fields"), "html_notes")
				writeAsanaPage(t, w, page, "")
			})

			subtask, err := FindCodeReviewSubtask(newFakeAsanaClient(t, mux), "42", 123, "keitap", "https://github.com/owner/repo/pull/123")
			if test.wantErr {
				require.Error(t, err)

				return
			}

			require.NoError(t, err)

			if test.expectedID == "" {
				assert.Nil(t, subtask)
			} else {
				require.NotNil(t, subtask)
				assert.Equal(t, test.expectedID, subtask.ID)
			}
		})
	}
}

func fetchTaskNotes(t *testing.T, c *asana.Client, taskID string) string {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, c.BaseURL.JoinPath("tasks", url.PathEscape(taskID)).String()+"?opt_fields=html_notes", nil)
	require.NoError(t, err)

	resp, err := c.HTTPClient.Do(req)
	require.NoError(t, err)

	defer resp.Body.Close()

	require.Equal(t, http.StatusOK, resp.StatusCode)

	var body struct {
		Data struct {
			HTMLNotes string `json:"html_notes"`
		} `json:"data"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))

	return body.Data.HTMLNotes
}
