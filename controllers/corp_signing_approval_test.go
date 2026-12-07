package controllers

import "testing"

func TestParseCorpApprovalOption(t *testing.T) {
	tests := []struct {
		name        string
		body        string
		want        string
		wantVersion int
		wantErr     bool
	}{
		{"approved", `{"status":"approved"}`, "approved", -1, false},
		{"rejected", `{"status":"rejected"}`, "rejected", -1, false},
		{"pending", `{"status":"pending"}`, "pending", -1, false},
		{"with version", `{"status":"approved","version":5}`, "approved", 5, false},
		{"version zero", `{"status":"approved","version":0}`, "approved", 0, false},
		{"missing field", `{}`, "", -1, true},
		{"empty status", `{"status":""}`, "", -1, true},
		{"unknown field only", `{"foo":"bar"}`, "", -1, true},
		{"empty body", ``, "", -1, true},
		{"invalid json", `{"status":`, "", -1, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, version, fr := parseCorpApprovalOption([]byte(tt.body))
			if tt.wantErr {
				if fr == nil {
					t.Fatalf("expected error, got nil and value %q", got)
				}
				if fr.errCode != errParsingApiBody {
					t.Errorf("errCode: got %q, want %q", fr.errCode, errParsingApiBody)
				}
				if fr.statusCode != 400 {
					t.Errorf("statusCode: got %d, want 400", fr.statusCode)
				}
				return
			}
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
