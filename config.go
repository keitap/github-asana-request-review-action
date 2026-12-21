// Package githubasana provides GitHub and Asana pull request task integration.
package githubasana

import "gopkg.in/yaml.v2"

type (
	GithubLogin = string
	AsanaGID    = string
)

type Config struct {
	DueDate                  int                      `yaml:"due_date"`
	CompleteSubtaskOnApprove bool                     `yaml:"complete_subtask_on_approve"`
	Holidays                 map[string]bool          `yaml:"holidays"`
	Accounts                 map[GithubLogin]AsanaGID `yaml:"accounts"`
}

func LoadConfig(data []byte) (*Config, error) {
	c := &Config{
		DueDate:                  1,
		CompleteSubtaskOnApprove: true,
		Holidays:                 map[string]bool{},
	}

	err := yaml.Unmarshal(data, c)
	if err != nil {
		return nil, err
	}

	return c, nil
}
