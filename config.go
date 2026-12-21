// Package githubasana provides GitHub and Asana pull request task integration.
package githubasana

import (
	"maps"
	"reflect"
	"slices"
	"strings"

	"gopkg.in/yaml.v2"
)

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

func LoadConfig(layers ...[]byte) (*Config, error) {
	c := &Config{
		DueDate:                  1,
		CompleteSubtaskOnApprove: true,
		Holidays:                 map[string]bool{},
	}

	for _, layer := range layers {
		accounts, holidays := c.Accounts, c.Holidays

		err := yaml.Unmarshal(layer, c)
		if err != nil {
			return nil, err
		}

		// yaml.v2 sets a map to nil for a key with no entries, such as an `accounts:`
		// whose entries are all commented out, which would drop every earlier entry.
		if c.Accounts == nil {
			c.Accounts = accounts
		}

		if c.Holidays == nil {
			c.Holidays = holidays
		}
	}

	return c, nil
}

func UnknownKeys(data []byte) ([]string, error) {
	var doc map[string]any

	err := yaml.Unmarshal(data, &doc)
	if err != nil {
		return nil, err
	}

	t := reflect.TypeFor[Config]()
	for i := range t.NumField() {
		delete(doc, yamlKey(t.Field(i)))
	}

	return slices.Sorted(maps.Keys(doc)), nil
}

func OverriddenKeys(base, override []byte) ([]string, error) {
	b, err := writtenKeys(base)
	if err != nil {
		return nil, err
	}

	o, err := writtenKeys(override)
	if err != nil {
		return nil, err
	}

	var keys []string

	for k := range o {
		if b[k] {
			keys = append(keys, k)
		}
	}

	slices.Sort(keys)

	return keys, nil
}

func writtenKeys(data []byte) (map[string]bool, error) {
	var doc map[string]any

	err := yaml.Unmarshal(data, &doc)
	if err != nil {
		return nil, err
	}

	// Map keys come from a typed decode, not from doc, so that they are the same strings
	// LoadConfig stores: an untyped decode keeps `123` as an int and `"123"` as a string.
	var c Config

	err = yaml.Unmarshal(data, &c)
	if err != nil {
		return nil, err
	}

	keys := map[string]bool{}
	v := reflect.ValueOf(c)

	for i := range v.NumField() {
		key := yamlKey(v.Type().Field(i))
		if _, ok := doc[key]; !ok {
			continue
		}

		if v.Field(i).Kind() != reflect.Map {
			keys[key] = true

			continue
		}

		for _, k := range v.Field(i).MapKeys() {
			keys[key+"."+k.String()] = true
		}
	}

	return keys, nil
}

func yamlKey(f reflect.StructField) string {
	key, _, _ := strings.Cut(f.Tag.Get("yaml"), ",")

	return key
}
