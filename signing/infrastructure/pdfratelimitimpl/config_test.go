package pdfratelimitimpl

import "testing"

func TestConfigSetDefault(t *testing.T) {
	cfg := &Config{}
	cfg.SetDefault()

	if cfg.Threshold != 300 {
		t.Errorf("default threshold: got %d, want 300", cfg.Threshold)
	}
	if cfg.Window != 60 {
		t.Errorf("default window: got %d, want 60", cfg.Window)
	}
}

func TestConfigSetDefaultPreservesExisting(t *testing.T) {
	cfg := &Config{Threshold: 10, Window: 120}
	cfg.SetDefault()

	if cfg.Threshold != 10 {
		t.Errorf("threshold should be preserved, got %d", cfg.Threshold)
	}
	if cfg.Window != 120 {
		t.Errorf("window should be preserved, got %d", cfg.Window)
	}
}
