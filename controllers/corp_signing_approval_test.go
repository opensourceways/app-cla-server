package controllers

import "testing"

func TestParseCorpApprovalOption(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		want    string
		wantErr bool
	}{
		{"approved", `{"status":"approved"}`, "approved", false},
		{"rejected", `{"status":"rejected"}`, "rejected", false},
		{"pending", `{"status":"pending"}`, "pending", false},
		{"missing field", `{}`, "", true},
		{"empty status", `{"status":""}`, "", true},
		{"unknown field only", `{"foo":"bar"}`, "", true},
		{"empty body", ``, "", true},
		{"invalid json", `{"status":`, "", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, fr := parseCorpApprovalOption([]byte(tt.body))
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
		})
	}
}
