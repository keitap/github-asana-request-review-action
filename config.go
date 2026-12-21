// Package githubasana provides GitHub and Asana pull request task integration.
package githubasana

import (
	"fmt"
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
		layer, _, err := dropNullKeys(layer)
		if err != nil {
			return nil, err
		}

		err = yaml.Unmarshal(layer, c)
		if err != nil {
			return nil, err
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
	data, doc, err := dropNullKeys(data)
	if err != nil {
		return nil, err
	}

	written := map[string]bool{}
	for _, item := range doc {
		written[fmt.Sprint(item.Key)] = true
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
		if !written[key] {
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

// dropNullKeys removes the top-level keys written without a value, such as a `due_date:`
// left behind or an `accounts:` whose entries are all commented out. yaml.v2 would decode
// them as 0, false or a nil map, wiping out the earlier layers' settings.
func dropNullKeys(data []byte) ([]byte, yaml.MapSlice, error) {
	var doc yaml.MapSlice

	err := yaml.Unmarshal(data, &doc)
	if err != nil {
		return nil, nil, err
	}

	kept := slices.DeleteFunc(slices.Clone(doc), func(item yaml.MapItem) bool { return item.Value == nil })
	if len(kept) == len(doc) {
		return data, kept, nil
	}

	data, err = yaml.Marshal(kept)

	return data, kept, err
}

func yamlKey(f reflect.StructField) string {
	key, _, _ := strings.Cut(f.Tag.Get("yaml"), ",")

	return key
}
