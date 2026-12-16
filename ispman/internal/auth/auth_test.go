package auth

import "testing"

func TestPasswordHashing(t *testing.T) {
	hash, err := HashPassword("s3nha-forte")
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}
	if !VerifyPassword(hash, "s3nha-forte") {
		t.Fatal("VerifyPassword returned false for valid password")
	}
	if VerifyPassword(hash, "errada") {
		t.Fatal("VerifyPassword returned true for wrong password")
	}
}

func TestSessionToken(t *testing.T) {
	raw, hash, err := NewSessionToken()
	if err != nil {
		t.Fatalf("NewSessionToken failed: %v", err)
	}
	if len(raw) != 64 || len(hash) != 64 {
		t.Fatalf("unexpected token lengths: raw=%d hash=%d", len(raw), len(hash))
	}
	if HashToken(raw) != hash {
		t.Fatal("HashToken did not match NewSessionToken hash")
	}
}
