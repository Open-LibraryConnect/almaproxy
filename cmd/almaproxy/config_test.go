package main

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadConfig_Embedded(t *testing.T) {
	cfg, err := LoadConfig("")
	require.NoError(t, err)
	require.NotNil(t, cfg)

	assert.Equal(t, "localhost:5000", cfg.Addr)
	assert.Equal(t, "http://localhost:5000", cfg.ExtAddr)
	assert.Equal(t, "mediathek:almaproxy:01", cfg.Name)
	assert.Equal(t, "https://localhost:8765", cfg.WSBroker)
	assert.Equal(t, []string{"mediathek01"}, cfg.Channels)
	assert.Equal(t, "CH-001596-0", cfg.DefaultISIL)
	assert.Equal(t, "07", cfg.DefaultAFI)
	assert.Equal(t, 100, cfg.MaxTags)
}

func TestLoadConfig_CustomFile(t *testing.T) {
	tmpFile, err := os.CreateTemp("", "almaproxy_test_*.toml")
	require.NoError(t, err)
	defer os.Remove(tmpFile.Name())

	content := `
addr = "localhost:8899"
name = "custom:almaproxy:01"
wsbroker = "wss://broker.example.com"
channels = ["channelA", "channelB"]
default_isil = "CH-000050-X"
max_tags = 250
`
	_, err = tmpFile.WriteString(content)
	require.NoError(t, err)
	require.NoError(t, tmpFile.Close())

	cfg, err := LoadConfig(tmpFile.Name())
	require.NoError(t, err)
	require.NotNil(t, cfg)

	assert.Equal(t, "localhost:8899", cfg.Addr)
	assert.Equal(t, "http://localhost:8899", cfg.ExtAddr)
	assert.Equal(t, "custom:almaproxy:01", cfg.Name)
	assert.Equal(t, "wss://broker.example.com", cfg.WSBroker)
	assert.Equal(t, []string{"channelA", "channelB"}, cfg.Channels)
	assert.Equal(t, "CH-000050-X", cfg.DefaultISIL)
	assert.Equal(t, 250, cfg.MaxTags)
}
