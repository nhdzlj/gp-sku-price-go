package security

import "testing"

func TestJWTRoundTrip(t *testing.T) {
	mgr := NewJWTManager("short-secret", 3600000)
	tok, err := mgr.GenerateToken(42, "alice")
	if err != nil {
		t.Fatalf("GenerateToken error: %v", err)
	}
	claims, err := mgr.ParseToken(tok)
	if err != nil {
		t.Fatalf("ParseToken error: %v", err)
	}
	if claims.Subject != "alice" || claims.UID != 42 {
		t.Fatalf("unexpected claims: %+v", claims)
	}
}
