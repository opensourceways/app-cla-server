package progressratelimitimpl

import "testing"

func TestProgressRateLimitConfigSetDefault(t *testing.T) {
	tests := []struct {
		name           string
		input          Config
		wantThreshold  int64
		wantWindow     int64
	}{
		{"empty defaults to 30/60", Config{}, 30, 60},
		{"zero threshold defaults to 30", Config{Threshold: 0, Window: 120}, 30, 120},
		{"negative threshold defaults to 30", Config{Threshold: -1, Window: 120}, 30, 120},
		{"zero window defaults to 60", Config{Threshold: 50, Window: 0}, 50, 60},
		{"negative window defaults to 60", Config{Threshold: 50, Window: -1}, 50, 60},
		{"explicit values preserved", Config{Threshold: 100, Window: 120}, 100, 120},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := tt.input
			cfg.SetDefault()

			if cfg.Threshold != tt.wantThreshold {
				t.Errorf("Threshold: got %d, want %d", cfg.Threshold, tt.wantThreshold)
			}
			if cfg.Window != tt.wantWindow {
				t.Errorf("Window: got %d, want %d", cfg.Window, tt.wantWindow)
			}
		})
	}
}

func TestProgressRateLimitConfigWindowDuration(t *testing.T) {
	cfg := Config{Threshold: 30, Window: 120}
	if d := cfg.window(); d.Seconds() != 120 {
		t.Errorf("window(): got %v seconds, want 120", d.Seconds())
	}
}
