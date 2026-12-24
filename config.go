// Package githubasana provides GitHub and Asana pull request task integration.
package githubasana

import (
	"maps"
	"reflect"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"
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

// configLayer has the fields of Config as pointers, so that a key written without a value,
// such as `due_date:` or `alice:`, stays nil. Decoding straight into Config would turn it
// into 0, false or "" and wipe out the earlier layers' setting.
type configLayer struct {
	DueDate                  *int                      `yaml:"due_date"`
	CompleteSubtaskOnApprove *bool                     `yaml:"complete_subtask_on_approve"`
	Holidays                 map[string]*bool          `yaml:"holidays"`
	Accounts                 map[GithubLogin]*AsanaGID `yaml:"accounts"`
}

func LoadConfig(layers ...[]byte) (*Config, error) {
	c := &Config{
		DueDate:                  1,
		CompleteSubtaskOnApprove: true,
		Holidays:                 map[string]bool{},
		Accounts:                 map[GithubLogin]AsanaGID{},
	}

	for _, data := range layers {
		var layer configLayer

		err := yaml.Unmarshal(data, &layer)
		if err != nil {
			return nil, err
		}

		if layer.DueDate != nil {
			c.DueDate = *layer.DueDate
		}

		if layer.CompleteSubtaskOnApprove != nil {
			c.CompleteSubtaskOnApprove = *layer.CompleteSubtaskOnApprove
		}

		mergeEntries(c.Holidays, layer.Holidays)
		mergeEntries(c.Accounts, layer.Accounts)
	}

	return c, nil
}

func mergeEntries[V any](dst map[string]V, src map[string]*V) {
	for k, v := range src {
		if v != nil {
			dst[k] = *v
		}
	}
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
	var layer configLayer

	err := yaml.Unmarshal(data, &layer)
	if err != nil {
		return nil, err
	}

	keys := map[string]bool{}
	v := reflect.ValueOf(layer)

	for i := range v.NumField() {
		key := yamlKey(v.Type().Field(i))
		field := v.Field(i)

		if field.Kind() != reflect.Map {
			if !field.IsNil() {
				keys[key] = true
			}

			continue
		}

		for _, k := range field.MapKeys() {
			if !field.MapIndex(k).IsNil() {
				keys[key+"."+k.String()] = true
			}
		}
	}

	return keys, nil
}

func yamlKey(f reflect.StructField) string {
	key, _, _ := strings.Cut(f.Tag.Get("yaml"), ",")

	return key
}
