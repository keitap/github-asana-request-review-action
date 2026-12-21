package main

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/google/go-github/v74/github"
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
