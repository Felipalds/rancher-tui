package rancher

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Real success envelope shape captured from rancher-cli v0.1.0-beta.2
// (`rancher config list-servers -o json`): data is a bare array for a list.
const serverListEmptyJSON = `{
  "apiVersion": "cli.rancher.io/v1",
  "kind": "ServerList",
  "data": []
}`

// A list envelope with items, warnings and a profile block, modelled on a real
// `get clusters -o json` response (trimmed to the fields that matter).
const clusterListJSON = `{
  "apiVersion": "cli.rancher.io/v1",
  "kind": "ClusterList",
  "data": [
    {
      "apiVersion": "management.cattle.io/v3",
      "kind": "Cluster",
      "metadata": { "name": "local" },
      "spec": { "displayName": "local" },
      "status": { "conditions": [{ "type": "Ready", "status": "True" }] }
    }
  ],
  "warnings": ["some namespaces could not be read"],
  "profile": {
    "name": "prod",
    "url": "https://rancher.example.com",
    "user": "u-abc",
    "chosenBy": "argument",
    "credential": { "source": "stored" }
  }
}`

func TestParseEnvelopeList(t *testing.T) {
	t.Run("empty list has a bare array data", func(t *testing.T) {
		env, err := parseEnvelope([]byte(serverListEmptyJSON))
		require.NoError(t, err)
		assert.Equal(t, EnvelopeAPIVersion, env.APIVersion)
		assert.Equal(t, "ServerList", env.Kind)

		var items []json.RawMessage
		require.NoError(t, json.Unmarshal(env.Data, &items), "list data must be a bare array")
		assert.Empty(t, items)
	})

	t.Run("list with items, warnings and profile", func(t *testing.T) {
		env, err := parseEnvelope([]byte(clusterListJSON))
		require.NoError(t, err)
		assert.Equal(t, "ClusterList", env.Kind)

		var items []json.RawMessage
		require.NoError(t, json.Unmarshal(env.Data, &items))
		require.Len(t, items, 1)

		assert.Equal(t, []string{"some namespaces could not be read"}, env.Warnings)
		require.NotNil(t, env.Profile)
		assert.Equal(t, "prod", env.Profile.Name)
		assert.Equal(t, "https://rancher.example.com", env.Profile.URL)
		assert.Equal(t, "u-abc", env.Profile.User)
		assert.Equal(t, "argument", env.Profile.ChosenBy)
		require.NotNil(t, env.Profile.Credential)
		assert.Equal(t, "stored", env.Profile.Credential.Source)
	})
}

func TestParseEnvelopeRejectsGarbage(t *testing.T) {
	_, err := parseEnvelope([]byte("not json"))
	assert.Error(t, err)
}
