package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAndroidTuningValuesReachRuntimeConfig(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "client_resolvers.txt"), []byte("1.1.1.1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	text := `DOMAINS = ["t.example"]
ENCRYPTION_KEY = "key"
RECHECK_INACTIVE_SERVERS_ENABLED = true
RECHECK_INACTIVE_INTERVAL_SECONDS = 77.0
RECHECK_SERVER_INTERVAL_SECONDS = 4.5
RECHECK_BATCH_SIZE = 7
AUTO_DISABLE_MIN_OBSERVATIONS = 11
AUTO_DISABLE_CHECK_INTERVAL_SECONDS = 2.5
TX_CHANNEL_SIZE = 8192
RX_CHANNEL_SIZE = 2048
RESOLVER_UDP_CONNECTION_POOL_SIZE = 96
STREAM_QUEUE_INITIAL_CAPACITY = 256
ORPHAN_QUEUE_INITIAL_CAPACITY = 64
DNS_RESPONSE_FRAGMENT_STORE_CAPACITY = 512
`
	path := filepath.Join(dir, "client_config.toml")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadClientConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.RecheckInactiveIntervalSeconds != 77 || cfg.RecheckServerIntervalSeconds != 4.5 || cfg.RecheckBatchSize != 7 || cfg.AutoDisableMinObservations != 11 || cfg.AutoDisableCheckIntervalSeconds != 2.5 {
		t.Fatalf("recheck settings did not reach core: %+v", cfg)
	}
	if cfg.EffectiveTXChannelSize() != 8192 || cfg.EffectiveRXChannelSize() != 2048 || cfg.EffectiveResolverUDPConnectionPoolSize() != 96 || cfg.EffectiveStreamQueueInitialCapacity() != 256 || cfg.EffectiveOrphanQueueInitialCapacity() != 64 || cfg.EffectiveDNSResponseFragmentStoreCap() != 512 {
		t.Fatalf("capacity settings did not reach runtime: %+v", cfg)
	}
}
