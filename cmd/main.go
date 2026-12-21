package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"

	"bitbucket.org/mikehouston/asana-go"
	"github.com/google/go-github/v74/github"
	githubasana "github.com/keitap/github-asana-request-review-action"
	"golang.org/x/oauth2"
)

func main() {
	gh := getGithubClient(os.Getenv("GITHUB_TOKEN"))
	eventName := os.Getenv("GITHUB_EVENT_NAME")
	eventPayload := getEventPayload(os.Getenv("GITHUB_EVENT_PATH"))

	log.Printf("github event: %s", eventName)

	configPath := os.Getenv("INPUT_CONFIG_PATH")

	log.Printf("config path: %s", configPath)

	conf, err := loadConfig(
		gh,
		os.Getenv("GITHUB_REPOSITORY"),
		configPath,
		os.Getenv("GITHUB_SHA"),
		os.Getenv("INPUT_CONFIG"),
		os.Stdout)
	if err != nil {
		fmt.Fprintf(os.Stderr, "::error::%s\n", err)
		os.Exit(1)
	}

	ac := asana.NewClientWithAccessToken(os.Getenv("ASANA_TOKEN"))

	h := githubasana.NewHandler(conf, ac, gh)

	if err := h.Handle(eventName, *eventPayload); err != nil {
		fmt.Fprintf(os.Stderr, "::error::cannot handle github event: %s\n", err)
		os.Exit(1)
	}

	log.Printf("done.")
}

func getGithubClient(token string) *github.Client {
	ctx := context.Background()
	ts := oauth2.StaticTokenSource(&oauth2.Token{AccessToken: token})
	client := oauth2.NewClient(ctx, ts)

	return github.NewClient(client)
}

func getEventPayload(path string) *[]byte {
	payload, err := os.ReadFile(path)
	if err != nil {
		log.Fatalf("Failed to load event payload from %s: %s", path, err)
	}

	return &payload
}

const defaultConfigPath = ".github/github-asana-request-review.yml"

func loadConfig(gh *github.Client, repo, path, sha, input string, out io.Writer) (*githubasana.Config, error) {
	var shared, local []byte
	if strings.TrimSpace(input) != "" {
		shared = []byte(input)
	}

	data, err := getRepoFile(gh, repo, path, sha)
	if err != nil {
		return nil, fmt.Errorf("cannot get config file: %w", err)
	}

	switch {
	case data != nil:
		local = *data
	// A missing file at a path the workflow chose is more likely a typo than a repository
	// with nothing to override, so only the default path falls back to the input alone.
	case shared != nil && path == defaultConfigPath:
		fmt.Fprintf(out, "config file %s not found; using the config input only\n", path)
	default:
		return nil, fmt.Errorf("config file %s not found", path)
	}

	return mergeConfig(shared, local, out)
}

func mergeConfig(shared, local []byte, out io.Writer) (*githubasana.Config, error) {
	if err := warnUnknownKeys(out, "config input", shared); err != nil {
		return nil, err
	}

	if err := warnUnknownKeys(out, "config file", local); err != nil {
		return nil, err
	}

	if shared != nil && local != nil {
		overridden, err := githubasana.OverriddenKeys(shared, local)
		if err != nil {
			return nil, fmt.Errorf("cannot load config: %w", err)
		}

		fmt.Fprintf(out, "repository config overrides: %q\n", overridden)
	}

	conf, err := githubasana.LoadConfig(shared, local)
	if err != nil {
		return nil, fmt.Errorf("cannot load config: %w", err)
	}

	return conf, nil
}

func warnUnknownKeys(out io.Writer, name string, data []byte) error {
	unknown, err := githubasana.UnknownKeys(data)
	if err != nil {
		return fmt.Errorf("cannot load %s: %w", name, err)
	}

	if len(unknown) > 0 {
		fmt.Fprintf(out, "::warning::unknown keys in %s: %q\n", name, unknown)
	}

	return nil
}

// getRepoFile returns nil data and no error when the file does not exist.
func getRepoFile(gh *github.Client, repo, file, sha string) (*[]byte, error) {
	t := strings.Split(repo, "/")
	owner, repoName := t[0], t[1]

	fileContent, _, resp, err := gh.Repositories.GetContents(
		context.Background(),
		owner,
		repoName,
		file,
		&github.RepositoryContentGetOptions{Ref: sha})
	if resp != nil && resp.StatusCode == http.StatusNotFound {
		return nil, nil
	}

	var content string
	if err == nil {
		content, err = fileContent.GetContent()
	}

	if err != nil {
		log.Printf("Unable to load file from %s@%s/%s: %s", repo, sha, file, err)

		return nil, err
	}

	raw := []byte(content)

	return &raw, err
}
