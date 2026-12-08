package controllers

import "testing"

func TestParseCorpApprovalOptionValid(t *testing.T) {
	tests := []struct {
		name        string
		body        string
		want        string
		wantVersion int
	}{
		{"approved", `{"status":"approved"}`, "approved", -1},
		{"rejected", `{"status":"rejected"}`, "rejected", -1},
		{"pending", `{"status":"pending"}`, "pending", -1},
		{"with version", `{"status":"approved","version":5}`, "approved", 5},
		{"version zero", `{"status":"approved","version":0}`, "approved", 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, version, fr := parseCorpApprovalOption([]byte(tt.body))
			if fr != nil {
				t.Fatalf("unexpected error: %v (statusCode %d)", fr.reason, fr.statusCode)
			}
			if got != tt.want {
				t.Errorf("status: got %q, want %q", got, tt.want)
			}
			if version != tt.wantVersion {
				t.Errorf("version: got %d, want %d", version, tt.wantVersion)
			}
		})
	}
}

func TestParseCorpApprovalOptionInvalid(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{"missing field", `{}`},
		{"empty status", `{"status":""}`},
		{"unknown field only", `{"foo":"bar"}`},
		{"empty body", ``},
		{"invalid json", `{"status":`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, fr := parseCorpApprovalOption([]byte(tt.body))
			if fr == nil {
				t.Fatal("expected error, got nil")
			}
			if fr.errCode != errParsingApiBody {
				t.Errorf("errCode: got %q, want %q", fr.errCode, errParsingApiBody)
			}
			if fr.statusCode != 400 {
				t.Errorf("statusCode: got %d, want 400", fr.statusCode)
			}
		})
	}
}
