package auth

import (
	"testing"
	"time"

	"base-admin/pkg/appkit/config"
	"github.com/google/uuid"
)

func TestJWTSignAndParse(t *testing.T) {
	mgr := NewJWTManager(config.AuthConfig{
		Secret:     "unit-test-secret-key",
		AccessTTL:  10 * time.Minute,
		RefreshTTL: time.Hour,
		Issuer:     "base-admin-test",
	})
	uid := uuid.New()
	deptID := uuid.New()
	token, err := mgr.SignAccess(Identity{
		UserID:       uid,
		Username:     "admin",
		Nickname:     "超管",
		DeptID:       &deptID,
		SessionID:    "sid-123",
		TokenVersion: 2,
		IsAdmin:      true,
	})
	if err != nil {
		t.Fatalf("SignAccess failed: %v", err)
	}
	id, err := mgr.ParseAccess(token)
	if err != nil {
		t.Fatalf("ParseAccess failed: %v", err)
	}
	if id.UserID != uid || id.Username != "admin" || id.SessionID != "sid-123" || id.TokenVersion != 2 || !id.IsAdmin {
		t.Fatalf("parsed identity mismatch: %+v", id)
	}
}

func TestPasswordHashAndVerify(t *testing.T) {
	h, err := HashPassword("Admin@123")
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}
	if !VerifyPassword(h, "Admin@123") {
		t.Fatal("expected Admin@123 to match")
	}
	if VerifyPassword(h, "wrong") {
		t.Fatal("expected wrong password to fail")
	}
}
