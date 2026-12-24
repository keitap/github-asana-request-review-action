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

const configPath = defaultConfigPath

// newRepoFileClient returns a client whose GitHub API answers the request for path
// with status, and with file as the content when status is 200.
func newRepoFileClient(t *testing.T, path string, status int, file string) *github.Client {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/repos/owner/repo/contents/"+path, r.URL.Path)
		assert.Equal(t, "abc123", r.URL.Query().Get("ref"))

		w.WriteHeader(status)

		if status != http.StatusOK {
			_ = json.NewEncoder(w).Encode(map[string]string{"message": http.StatusText(status)})

			return
		}

		_ = json.NewEncoder(w).Encode(map[string]string{
			"type":     "file",
			"encoding": "base64",
			"content":  base64.StdEncoding.EncodeToString([]byte(file)),
		})
	}))
	t.Cleanup(srv.Close)

	gh := github.NewClient(srv.Client())

	u, err := url.Parse(srv.URL + "/")
	require.NoError(t, err)

	gh.BaseURL = u

	return gh
}

func TestGetRepoFile(t *testing.T) {
	t.Run("returns the content", func(t *testing.T) {
		const config = "accounts:\n  octocat: \"123\"\n"

		data, err := getRepoFile(newRepoFileClient(t, configPath, http.StatusOK, config), "owner/repo", configPath, "abc123")
		require.NoError(t, err)
		assert.Equal(t, config, string(*data))
	})

	t.Run("returns no content and no error when the file is missing", func(t *testing.T) {
		data, err := getRepoFile(newRepoFileClient(t, configPath, http.StatusNotFound, ""), "owner/repo", configPath, "abc123")
		require.NoError(t, err)
		assert.Nil(t, data)
	})

	t.Run("returns any other error", func(t *testing.T) {
		data, err := getRepoFile(newRepoFileClient(t, configPath, http.StatusInternalServerError, ""), "owner/repo", configPath, "abc123")

		var errResp *github.ErrorResponse
		require.ErrorAs(t, err, &errResp)
		assert.Equal(t, http.StatusInternalServerError, errResp.Response.StatusCode)
		assert.Nil(t, data)
	})
}

func TestLoadConfigFromInputs(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		input      string
		fileStatus int
		file       string
		want       *githubasana.Config
		wantOut    string
		wantStatus int
	}{
		{
			name:       "merges the file over the input",
			input:      "due_date: 3\n",
			fileStatus: http.StatusOK,
			file:       "due_date: 2\n",
			want:       &githubasana.Config{DueDate: 2, CompleteSubtaskOnApprove: true, Holidays: map[string]bool{}, Accounts: map[string]string{}},
			wantOut:    "repository config overrides: [\"due_date\"]\n",
		},
		{
			name:       "uses the file alone without the input",
			fileStatus: http.StatusOK,
			file:       "due_date: 2\n",
			want:       &githubasana.Config{DueDate: 2, CompleteSubtaskOnApprove: true, Holidays: map[string]bool{}, Accounts: map[string]string{}},
		},
		{
			name:       "uses the input alone when the file is missing",
			input:      "due_date: 3\n",
			fileStatus: http.StatusNotFound,
			want:       &githubasana.Config{DueDate: 3, CompleteSubtaskOnApprove: true, Holidays: map[string]bool{}, Accounts: map[string]string{}},
			wantOut:    "config file " + configPath + " not found; using the config input only\n",
		},
		{
			name:       "fails when a file at a path other than the default is missing, even with the input",
			path:       ".github/asana.yml",
			input:      "due_date: 3\n",
			fileStatus: http.StatusNotFound,
		},
		{
			name:       "fails without the input when the file is missing",
			fileStatus: http.StatusNotFound,
		},
		{
			name:       "treats a blank input as no input",
			input:      " \n\t\n",
			fileStatus: http.StatusNotFound,
		},
		{
			name:       "fails on any other error getting the file, even with the input",
			input:      "due_date: 3\n",
			fileStatus: http.StatusInternalServerError,
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := tt.path
			if path == "" {
				path = configPath
			}

			var out bytes.Buffer

			conf, err := loadConfig(newRepoFileClient(t, path, tt.fileStatus, tt.file), "owner/repo", path, "abc123", tt.input, &out)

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

func TestMergeConfig(t *testing.T) {
	tests := []struct {
		name    string
		shared  string
		local   string
		want    *githubasana.Config
		wantOut string
	}{
		{
			name:   "merges the file over the input",
			shared: "due_date: 3\ncomplete_subtask_on_approve: false\naccounts:\n  alice: \"111\"\n  bob: \"222\"\n",
			local:  "due_date: 2\naccounts:\n  bob: \"\"\n  carol: \"333\"\n",
			want: &githubasana.Config{
				DueDate:                  2,
				CompleteSubtaskOnApprove: false,
				Holidays:                 map[string]bool{},
				Accounts:                 map[string]string{"alice": "111", "bob": "", "carol": "333"},
			},
			wantOut: "repository config overrides: [\"accounts.bob\" \"due_date\"]\n",
		},
		{
			name:   "warns about unknown keys in the input and the file",
			shared: "acounts:\n  alice: \"111\"\n",
			local:  "holiday:\n  \"2027-01-04\": true\n",
			want:   &githubasana.Config{DueDate: 1, CompleteSubtaskOnApprove: true, Holidays: map[string]bool{}, Accounts: map[string]string{}},
			wantOut: "::warning::unknown keys in config input: [\"acounts\"]\n" +
				"::warning::unknown keys in config file: [\"holiday\"]\n" +
				"repository config overrides: []\n",
		},
		{
			name:   "fails on broken YAML in the input",
			shared: "accounts: [\n",
			local:  "due_date: 2\n",
		},
		{
			name:   "fails on broken YAML in the file",
			shared: "due_date: 3\n",
			local:  "accounts: [\n",
		},
		{
			name:   "fails on a value of the wrong type",
			shared: "due_date: abc\n",
			local:  "due_date: 2\n",
		},
		{
			name:   "fails on a value of the wrong type in the only layer",
			shared: "due_date: abc\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var shared, local []byte
			if tt.shared != "" {
				shared = []byte(tt.shared)
			}

			if tt.local != "" {
				local = []byte(tt.local)
			}

			var out bytes.Buffer

			conf, err := mergeConfig(shared, local, &out)

			if tt.want == nil {
				require.Error(t, err)
				assert.Nil(t, conf)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, conf)
			assert.Equal(t, tt.wantOut, out.String())
		})
	}
}
