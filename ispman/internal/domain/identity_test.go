package domain

import "testing"

func TestNormalizeUsername(t *testing.T) {
	tests := []struct {
		raw  string
		want string
	}{
		{"  Joao   Silva ", "joao.silva"},
		{"Maria..Clara", "maria.clara"},
		{".Carlos.", "carlos"},
		{"", ""},
	}
	for _, tt := range tests {
		if got := NormalizeUsername(tt.raw); got != tt.want {
			t.Errorf("NormalizeUsername(%q) = %q, want %q", tt.raw, got, tt.want)
		}
	}
}

func TestNormalizeContract(t *testing.T) {
	tests := []struct {
		raw  string
		want string
	}{
		{"123", "00000123"},
		{"12345678", "12345678"},
		{"123456789", "23456789"},
		{"", ""},
	}
	for _, tt := range tests {
		if got := NormalizeContract(tt.raw); got != tt.want {
			t.Errorf("NormalizeContract(%q) = %q, want %q", tt.raw, got, tt.want)
		}
	}
}

func TestFormatRadiusUsername(t *testing.T) {
	tests := []struct {
		name    string
		mode    string
		prefix  string
		realm   string
		user    string
		want    string
		wantErr bool
	}{
		{"plain", RadiusModePlain, "", "", "Joao Silva", "joao.silva", false},
		{"prefix", RadiusModePrefix, "pn.", "", "joao", "pn.joao", false},
		{"realm", RadiusModeRealm, "", "novanet.com.br", "joao", "joao@novanet.com.br", false},
		{"realm with @", RadiusModeRealm, "", "@novanet.com.br", "joao", "joao@novanet.com.br", false},
		{"missing prefix", RadiusModePrefix, "", "", "joao", "", true},
		{"missing realm", RadiusModeRealm, "", "", "joao", "", true},
		{"empty user", RadiusModePlain, "", "", "   ", "", true},
		{"bad mode", "custom", "", "", "joao", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := FormatRadiusUsername(tt.mode, tt.prefix, tt.realm, tt.user)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestGeneratePassword(t *testing.T) {
	p1, err := GeneratePassword(8)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(p1) != 8 {
		t.Fatalf("len = %d, want 8", len(p1))
	}
	p2, err := GeneratePassword(8)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if p1 == p2 {
		t.Fatalf("expected different random passwords, got %q", p1)
	}
}

func TestValidateStaticIP(t *testing.T) {
	if got, err := ValidateStaticIP(" 10.99.0.10 "); err != nil || got != "10.99.0.10" {
		t.Fatalf("got (%q, %v), want (10.99.0.10, nil)", got, err)
	}
	if got, err := ValidateStaticIP(""); err != nil || got != "" {
		t.Fatalf("got (%q, %v), want ('', nil)", got, err)
	}
	if _, err := ValidateStaticIP("not-an-ip"); err == nil {
		t.Fatal("expected error for invalid IP")
	}
}
