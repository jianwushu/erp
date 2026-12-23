package service

import (
	"errors"
	"testing"

	"base-admin/pkg/appkit/httpx"
)

func TestValidateRoleCode(t *testing.T) {
	tests := []struct {
		name        string
		raw         string
		checkFormat bool
		wantCode    string
		wantKey     string
	}{
		{name: "valid normal admin", raw: "admin", checkFormat: true, wantCode: "admin"},
		{name: "valid user", raw: "user", checkFormat: true, wantCode: "user"},
		{name: "valid snake case with trim", raw: "  pur_buyer_2  ", checkFormat: true, wantCode: "pur_buyer_2"},
		{name: "reserved super_admin", raw: "super_admin", checkFormat: true, wantKey: "core.role.code_reserved"},
		{name: "reserved super_admin with spaces", raw: " super_admin ", checkFormat: false, wantKey: "core.role.code_reserved"},
		{name: "empty", raw: "   ", checkFormat: true, wantKey: "core.role.code_invalid"},
		{name: "uppercase rejected when checkFormat", raw: "Admin", checkFormat: true, wantKey: "core.role.code_invalid"},
		{name: "hyphen rejected when checkFormat", raw: "pur-buyer", checkFormat: true, wantKey: "core.role.code_invalid"},
		{name: "starts with digit rejected", raw: "1role", checkFormat: true, wantKey: "core.role.code_invalid"},
		{name: "legacy code allowed when unchanged", raw: "Legacy-Code", checkFormat: false, wantCode: "Legacy-Code"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := validateRoleCode(tc.raw, tc.checkFormat)
			if tc.wantKey == "" {
				if err != nil {
					t.Fatalf("expected no error, got %v", err)
				}
				if got != tc.wantCode {
					t.Fatalf("expected %q, got %q", tc.wantCode, got)
				}
				return
			}
			if err == nil {
				t.Fatalf("expected error key %q, got nil", tc.wantKey)
			}
			var appErr *httpx.AppError
			if !errors.As(err, &appErr) {
				t.Fatalf("expected *httpx.AppError, got %T (%v)", err, err)
			}
			if appErr.MsgKey != tc.wantKey {
				t.Fatalf("expected i18n key %q, got %q", tc.wantKey, appErr.MsgKey)
			}
		})
	}
}
