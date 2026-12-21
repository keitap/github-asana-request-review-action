package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/google/go-github/v74/github"
	githubasana "github.com/keitap/github-asana-request-review-action"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetRepoFile(t *testing.T) {
	const config = "accounts:\n  octocat: \"123\"\n"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/repos/owner/repo/contents/.github/github-asana-request-review.yml", r.URL.Path)
		assert.Equal(t, "abc123", r.URL.Query().Get("ref"))

		_ = json.NewEncoder(w).Encode(map[string]string{
			"type":     "file",
			"encoding": "base64",
			"content":  base64.StdEncoding.EncodeToString([]byte(config)),
		})
	}))
	t.Cleanup(srv.Close)

	gh := github.NewClient(srv.Client())
	u, err := url.Parse(srv.URL + "/")
	require.NoError(t, err)
	gh.BaseURL = u

	data, err := getRepoFile(gh, "owner/repo", ".github/github-asana-request-review.yml", "abc123")
	require.NoError(t, err)
	assert.Equal(t, config, string(*data))
}

func TestLoadConfigFromInputs(t *testing.T) {
	const path = ".github/github-asana-request-review.yml"

	tests := []struct {
		name       string
		input      string
		fileStatus int
		file       string
		want       *githubasana.Config
		wantOut    string
		wantStatus int
	}{
		{
			name:       "merges the file over the input",
			input:      "due_date: 3\ncomplete_subtask_on_approve: false\naccounts:\n  alice: \"111\"\n  bob: \"222\"\n",
			fileStatus: http.StatusOK,
			file:       "due_date: 2\naccounts:\n  bob: \"\"\n  carol: \"333\"\n",
			want: &githubasana.Config{
				DueDate:                  2,
				CompleteSubtaskOnApprove: false,
				Holidays:                 map[string]bool{},
				Accounts:                 map[string]string{"alice": "111", "bob": "", "carol": "333"},
			},
			wantOut: "repository config overrides: [\"accounts.bob\" \"due_date\"]\n",
		},
		{
			name:       "uses the input alone when the file is missing",
			input:      "due_date: 3\n",
			fileStatus: http.StatusNotFound,
			want:       &githubasana.Config{DueDate: 3, CompleteSubtaskOnApprove: true, Holidays: map[string]bool{}},
			wantOut:    "config file " + path + " not found; using the config input only\n",
		},
		{
			name:       "fails without the input when the file is missing",
			fileStatus: http.StatusNotFound,
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "fails on any other error getting the file, even with the input",
			input:      "due_date: 3\n",
			fileStatus: http.StatusInternalServerError,
			wantStatus: http.StatusInternalServerError,
		},
		{
			name:       "uses the file alone without the input",
			fileStatus: http.StatusOK,
			file:       "due_date: 2\n",
			want:       &githubasana.Config{DueDate: 2, CompleteSubtaskOnApprove: true, Holidays: map[string]bool{}},
		},
		{
			name:       "treats a blank input as no input when the file exists",
			input:      " \n\t\n",
			fileStatus: http.StatusOK,
			file:       "due_date: 2\n",
			want:       &githubasana.Config{DueDate: 2, CompleteSubtaskOnApprove: true, Holidays: map[string]bool{}},
		},
		{
			name:       "treats a blank input as no input when the file is missing",
			input:      " \n\t\n",
			fileStatus: http.StatusNotFound,
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "warns about unknown keys in the input and the file",
			input:      "acounts:\n  alice: \"111\"\n",
			fileStatus: http.StatusOK,
			file:       "holiday:\n  \"2027-01-04\": true\n",
			want:       &githubasana.Config{DueDate: 1, CompleteSubtaskOnApprove: true, Holidays: map[string]bool{}},
			wantOut: "::warning::unknown keys in config input: [\"acounts\"]\n" +
				"::warning::unknown keys in config file: [\"holiday\"]\n" +
				"repository config overrides: []\n",
		},
		{
			name:       "fails on broken YAML in the input",
			input:      "accounts: [\n",
			fileStatus: http.StatusOK,
			file:       "due_date: 2\n",
		},
		{
			name:       "fails on broken YAML in the file",
			input:      "due_date: 3\n",
			fileStatus: http.StatusOK,
			file:       "accounts: [\n",
		},
		{
			name:       "fails on a value of the wrong type",
			input:      "due_date: abc\n",
			fileStatus: http.StatusOK,
			file:       "due_date: 2\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "/repos/owner/repo/contents/"+path, r.URL.Path)
				assert.Equal(t, "abc123", r.URL.Query().Get("ref"))

				w.WriteHeader(tt.fileStatus)

				if tt.fileStatus != http.StatusOK {
					_ = json.NewEncoder(w).Encode(map[string]string{"message": http.StatusText(tt.fileStatus)})

					return
				}

				_ = json.NewEncoder(w).Encode(map[string]string{
					"type":     "file",
					"encoding": "base64",
					"content":  base64.StdEncoding.EncodeToString([]byte(tt.file)),
				})
			}))
			t.Cleanup(srv.Close)

			gh := github.NewClient(srv.Client())
			u, err := url.Parse(srv.URL + "/")
			require.NoError(t, err)
			gh.BaseURL = u

			var out bytes.Buffer

			conf, err := loadConfig(gh, "owner/repo", path, "abc123", tt.input, &out)

			if tt.want == nil {
				require.Error(t, err)
				assert.Nil(t, conf)

				if tt.wantStatus != 0 {
					var errResp *github.ErrorResponse
					require.ErrorAs(t, err, &errResp)
					assert.Equal(t, tt.wantStatus, errResp.Response.StatusCode)
				}

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, conf)
			assert.Equal(t, tt.wantOut, out.String())
		})
	}
}
