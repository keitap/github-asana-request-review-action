package githubasana

import (
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadConfig(t *testing.T) {
	t.Run("config_v1.0.yml", func(t *testing.T) {
		data, err := os.ReadFile("./testdata/config_v1.0.yml")
		if err != nil {
			t.Fatal(err)
		}

		c, err := LoadConfig(data)
		require.NoError(t, err)

		assert.Equal(t, 1, c.DueDate)
		assert.Equal(t, "123", c.Accounts["user1"])
		assert.Equal(t, "456", c.Accounts["user2"])
		assert.Equal(t, "789", c.Accounts["user3"])
		assert.True(t, c.CompleteSubtaskOnApprove)
	})

	t.Run("config_v1.1.yml", func(t *testing.T) {
		data, err := os.ReadFile("./testdata/config_v1.1.yml")
		if err != nil {
			t.Fatal(err)
		}

		c, err := LoadConfig(data)
		require.NoError(t, err)

		assert.Equal(t, 3, c.DueDate)
		assert.Equal(t, true, c.Holidays["2021-12-31"])
		assert.Equal(t, false, c.Holidays["2022-01-01"])
		assert.Equal(t, false, c.Holidays["2022-01-02"])
	})

	t.Run("complete_subtask_on_approve disabled", func(t *testing.T) {
		c, err := LoadConfig([]byte("complete_subtask_on_approve: false\n"))
		require.NoError(t, err)

		assert.False(t, c.CompleteSubtaskOnApprove)
	})

	t.Run("a later layer overrides the values it writes, even false and 0", func(t *testing.T) {
		c, err := LoadConfig(
			[]byte("due_date: 3\ncomplete_subtask_on_approve: true\n"),
			[]byte("due_date: 0\ncomplete_subtask_on_approve: false\n"),
		)
		require.NoError(t, err)

		assert.Equal(t, 0, c.DueDate)
		assert.False(t, c.CompleteSubtaskOnApprove)
	})

	t.Run("values a later layer leaves out keep the earlier layer's", func(t *testing.T) {
		c, err := LoadConfig(
			[]byte("due_date: 3\ncomplete_subtask_on_approve: false\n"),
			[]byte("accounts:\n  alice: \"111\"\n"),
		)
		require.NoError(t, err)

		assert.Equal(t, 3, c.DueDate)
		assert.False(t, c.CompleteSubtaskOnApprove)
	})

	t.Run("accounts merge entry by entry, and an empty GID means no Asana account", func(t *testing.T) {
		c, err := LoadConfig(
			[]byte("accounts:\n  alice: \"111\"\n  bob: \"222\"\n"),
			[]byte("accounts:\n  bob: \"333\"\n  carol: \"444\"\n  alice: \"\"\n"),
		)
		require.NoError(t, err)

		require.Equal(t, map[GithubLogin]AsanaGID{"alice": "", "bob": "333", "carol": "444"}, c.Accounts)

		alice, err := NewHandler(c, nil, nil).fetchAccount("alice")
		require.NoError(t, err)
		assert.Equal(t, &Account{Name: "alice", AsanaUserGID: "", GitHubLogin: "alice"}, alice)
	})

	t.Run("holidays merge entry by entry, and false means a business day", func(t *testing.T) {
		c, err := LoadConfig(
			[]byte("holidays:\n  \"2027-01-01\": true\n  \"2027-01-04\": true\n"),
			[]byte("holidays:\n  \"2027-01-04\": false\n  \"2027-01-05\": true\n"),
		)
		require.NoError(t, err)

		assert.Equal(t, map[string]bool{"2027-01-01": true, "2027-01-04": false, "2027-01-05": true}, c.Holidays)

		thursday := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
		assert.Equal(t, "2027-01-04", NextBusinessDay(1, thursday, c.Holidays).Format("2006-01-02"))
	})

	t.Run("a scalar key without a value keeps the earlier value", func(t *testing.T) {
		c, err := LoadConfig(
			[]byte("due_date: 3\ncomplete_subtask_on_approve: true\n"),
			[]byte("due_date:\ncomplete_subtask_on_approve:\n"),
		)
		require.NoError(t, err)

		assert.Equal(t, 3, c.DueDate)
		assert.True(t, c.CompleteSubtaskOnApprove)
	})

	for _, null := range []string{"~", "null", "Null", "NULL"} {
		t.Run("a null value counts as no value: "+null, func(t *testing.T) {
			base := []byte("due_date: 3\naccounts:\n  alice: \"111\"\nholidays:\n  \"2027-01-04\": true\n")
			override := []byte("due_date: " + null + "\naccounts:\n  alice: " + null + "\nholidays:\n  \"2027-01-04\": " + null + "\n")

			c, err := LoadConfig(base, override)
			require.NoError(t, err)

			assert.Equal(t, 3, c.DueDate)
			assert.Equal(t, map[GithubLogin]AsanaGID{"alice": "111"}, c.Accounts)
			assert.Equal(t, map[string]bool{"2027-01-04": true}, c.Holidays)

			keys, err := OverriddenKeys(base, override)
			require.NoError(t, err)
			assert.Empty(t, keys)
		})
	}

	t.Run("a key without a value in the only layer keeps the default", func(t *testing.T) {
		c, err := LoadConfig([]byte("due_date:\ncomplete_subtask_on_approve:\naccounts:\n  alice: \"111\"\n"))
		require.NoError(t, err)

		assert.Equal(t, 1, c.DueDate)
		assert.True(t, c.CompleteSubtaskOnApprove)
		assert.Equal(t, map[GithubLogin]AsanaGID{"alice": "111"}, c.Accounts)
	})

	t.Run("a map key without entries keeps the earlier entries", func(t *testing.T) {
		c, err := LoadConfig(
			[]byte("accounts:\n  alice: \"111\"\nholidays:\n  \"2027-01-04\": true\n"),
			[]byte("accounts:\n  # bob: \"222\"\nholidays:\n"),
		)
		require.NoError(t, err)

		assert.Equal(t, map[GithubLogin]AsanaGID{"alice": "111"}, c.Accounts)
		assert.Equal(t, map[string]bool{"2027-01-04": true}, c.Holidays)
	})

	t.Run("a map entry without a value keeps the earlier entry", func(t *testing.T) {
		c, err := LoadConfig(
			[]byte("accounts:\n  alice: \"111\"\nholidays:\n  \"2027-01-04\": true\n"),
			[]byte("accounts:\n  alice:\n  bob: \"222\"\nholidays:\n  \"2027-01-04\":\n"),
		)
		require.NoError(t, err)

		assert.Equal(t, map[GithubLogin]AsanaGID{"alice": "111", "bob": "222"}, c.Accounts)
		assert.Equal(t, map[string]bool{"2027-01-04": true}, c.Holidays)
	})

	t.Run("a weekend date without a value stays a holiday", func(t *testing.T) {
		c, err := LoadConfig([]byte("holidays:\n  \"2027-01-09\":\n"))
		require.NoError(t, err)

		friday := time.Date(2027, 1, 8, 0, 0, 0, 0, time.UTC)
		assert.Equal(t, "2027-01-11", NextBusinessDay(1, friday, c.Holidays).Format("2006-01-02"))
	})

	t.Run("a key without a value leaves the other entries as written", func(t *testing.T) {
		accounts := "accounts:\n  no: \"5\"\n  1e3: \"6\"\n  0123: \"7\"\n  alice: 0100\n"

		c, err := LoadConfig([]byte("due_date:\n" + accounts))
		require.NoError(t, err)

		assert.Equal(t, map[GithubLogin]AsanaGID{"no": "5", "1e3": "6", "0123": "7", "alice": "0100"}, c.Accounts)
	})

	t.Run("settings from a YAML merge key apply next to a key without a value", func(t *testing.T) {
		c, err := LoadConfig([]byte("due_date: 3\n"), []byte("<<: {due_date: 7}\naccounts:\n"))
		require.NoError(t, err)

		assert.Equal(t, 7, c.DueDate)
	})

	for name, layer := range map[string][]byte{"nil": nil, "empty": []byte(""), "comments only": []byte("# due_date: 2\n")} {
		t.Run("an empty later layer changes nothing: "+name, func(t *testing.T) {
			c, err := LoadConfig([]byte("due_date: 3\naccounts:\n  alice: \"111\"\n"), layer)
			require.NoError(t, err)

			assert.Equal(t, &Config{
				DueDate:                  3,
				CompleteSubtaskOnApprove: true,
				Holidays:                 map[string]bool{},
				Accounts:                 map[GithubLogin]AsanaGID{"alice": "111"},
			}, c)
		})
	}

	t.Run("broken YAML in any layer is an error", func(t *testing.T) {
		_, err := LoadConfig([]byte("accounts: [\n"), []byte("due_date: 2\n"))
		require.Error(t, err)

		_, err = LoadConfig([]byte("due_date: 2\n"), []byte("accounts: [\n"))
		require.Error(t, err)
	})

	t.Run("a key written twice is an error", func(t *testing.T) {
		_, err := LoadConfig([]byte("due_date: 1\ndue_date: 2\n"))
		require.ErrorContains(t, err, "due_date")

		_, err = LoadConfig([]byte("accounts:\n  alice: \"111\"\n  alice: \"222\"\n"))
		require.ErrorContains(t, err, "alice")
	})

	t.Run("a value of the wrong type is an error", func(t *testing.T) {
		_, err := LoadConfig([]byte("due_date: abc\n"))
		require.Error(t, err)
	})
}

func TestUnknownKeys(t *testing.T) {
	t.Run("returns misspelled keys, sorted", func(t *testing.T) {
		keys, err := UnknownKeys([]byte("holiday:\n  \"2027-01-04\": true\ndue_date: 2\ndue_dates: 3\nacounts:\n  alice: \"111\"\n"))
		require.NoError(t, err)

		assert.Equal(t, []string{"acounts", "due_dates", "holiday"}, keys)
	})

	t.Run("returns none when every key is known", func(t *testing.T) {
		keys, err := UnknownKeys([]byte("due_date: 2\ncomplete_subtask_on_approve: false\nholidays: {}\naccounts: {}\n"))
		require.NoError(t, err)

		assert.Empty(t, keys)
	})

	t.Run("returns none for an empty document", func(t *testing.T) {
		keys, err := UnknownKeys(nil)
		require.NoError(t, err)

		assert.Empty(t, keys)
	})

	t.Run("broken YAML is an error", func(t *testing.T) {
		_, err := UnknownKeys([]byte("accounts: [\n"))
		require.Error(t, err)
	})
}

func TestOverriddenKeys(t *testing.T) {
	t.Run("returns the values and map entries both layers write, sorted", func(t *testing.T) {
		base := []byte("due_date: 1\ncomplete_subtask_on_approve: true\nholidays:\n  \"2027-01-04\": true\n" +
			"accounts:\n  bob: \"222\"\n  alice: \"111\"\n  dave: \"555\"\nfoo: 1\n")
		override := []byte("foo: 2\naccounts:\n  dave: \"555\"\n  bob: \"333\"\n  alice: \"\"\n  carol: \"444\"\n" +
			"holidays:\n  \"2027-01-04\": false\ndue_date: 1\n")

		keys, err := OverriddenKeys(base, override)
		require.NoError(t, err)

		assert.Equal(t, []string{"accounts.alice", "accounts.bob", "accounts.dave", "due_date", "holidays.2027-01-04"}, keys)
	})

	t.Run("does not return settings only the override writes", func(t *testing.T) {
		keys, err := OverriddenKeys(
			[]byte("due_date: 1\naccounts:\n  alice: \"111\"\n"),
			[]byte("complete_subtask_on_approve: false\naccounts:\n  carol: \"444\"\nholidays:\n  \"2027-01-05\": true\n"),
		)
		require.NoError(t, err)

		assert.Empty(t, keys)
	})

	t.Run("matches accounts the way LoadConfig stores them", func(t *testing.T) {
		keys, err := OverriddenKeys([]byte("accounts:\n  1234: \"111\"\n"), []byte("accounts:\n  \"1234\": \"222\"\n"))
		require.NoError(t, err)

		assert.Equal(t, []string{"accounts.1234"}, keys)
	})

	t.Run("a scalar key without a value overrides nothing", func(t *testing.T) {
		keys, err := OverriddenKeys([]byte("due_date: 3\naccounts:\n  alice: \"111\"\n"), []byte("due_date:\naccounts:\n  alice: \"222\"\n"))
		require.NoError(t, err)

		assert.Equal(t, []string{"accounts.alice"}, keys)
	})

	t.Run("a map key without entries overrides nothing", func(t *testing.T) {
		keys, err := OverriddenKeys([]byte("accounts:\n  alice: \"111\"\n"), []byte("accounts:\n"))
		require.NoError(t, err)

		assert.Empty(t, keys)
	})

	t.Run("a map entry without a value overrides nothing", func(t *testing.T) {
		keys, err := OverriddenKeys(
			[]byte("accounts:\n  alice: \"111\"\nholidays:\n  \"2027-01-04\": true\n"),
			[]byte("accounts:\n  alice:\nholidays:\n  \"2027-01-04\":\n"),
		)
		require.NoError(t, err)

		assert.Empty(t, keys)
	})

	t.Run("returns settings from a YAML merge key", func(t *testing.T) {
		keys, err := OverriddenKeys([]byte("due_date: 3\n"), []byte("<<: {due_date: 7}\n"))
		require.NoError(t, err)

		assert.Equal(t, []string{"due_date"}, keys)
	})

	t.Run("broken YAML or a value of the wrong type is an error", func(t *testing.T) {
		_, err := OverriddenKeys([]byte("accounts: [\n"), nil)
		require.Error(t, err)

		_, err = OverriddenKeys(nil, []byte("due_date: abc\n"))
		require.Error(t, err)
	})
}

func TestEveryConfigFieldIsLoadedAndReported(t *testing.T) {
	defaults, err := LoadConfig()
	require.NoError(t, err)

	fields := reflect.TypeFor[Config]()
	for i := range fields.NumField() {
		field := fields.Field(i)
		key := yamlKey(field)

		t.Run(key, func(t *testing.T) {
			samples := map[reflect.Kind]struct{ yaml, reported string }{
				reflect.Int:  {key + ": 7\n", key},
				reflect.Bool: {key + ": false\n", key},
				reflect.Map:  {key + ": {a: true}\n", key + ".a"},
			}
			sample, ok := samples[field.Type.Kind()]
			require.True(t, ok, "add a sample for %s", field.Type)

			c, err := LoadConfig([]byte(sample.yaml))
			require.NoError(t, err)
			assert.NotEqual(t, reflect.ValueOf(*defaults).Field(i).Interface(), reflect.ValueOf(*c).Field(i).Interface())

			keys, err := OverriddenKeys([]byte(sample.yaml), []byte(sample.yaml))
			require.NoError(t, err)
			assert.Equal(t, []string{sample.reported}, keys)
		})
	}
}
