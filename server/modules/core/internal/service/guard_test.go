package service

import (
	"testing"

	"base-admin/pkg/appkit/authz"
)

func TestScopeCoversDataScope(t *testing.T) {
	all := &authz.Scope{AllData: true}
	if !scopeCoversDataScope(all, authz.ScopeAll) {
		t.Fatal("AllData should cover ScopeAll")
	}
	self := &authz.Scope{SelfOnly: true}
	if !scopeCoversDataScope(self, authz.ScopeSelfOnly) {
		t.Fatal("SelfOnly should cover SelfOnly")
	}
	if scopeCoversDataScope(self, authz.ScopeOwnDept) || scopeCoversDataScope(self, authz.ScopeAll) {
		t.Fatal("SelfOnly must not cover broader scopes")
	}
	ownDept := &authz.Scope{OwnDeptOnly: true}
	if !scopeCoversDataScope(ownDept, authz.ScopeOwnDept) {
		t.Fatal("OwnDeptOnly should cover ScopeOwnDept")
	}
	if scopeCoversDataScope(ownDept, authz.ScopeDeptAndBelow) {
		t.Fatal("OwnDeptOnly must not cover DeptAndBelow")
	}
	deptSub := &authz.Scope{OwnDeptAndSub: true}
	if !scopeCoversDataScope(deptSub, authz.ScopeDeptAndBelow) || !scopeCoversDataScope(deptSub, authz.ScopeOwnDept) {
		t.Fatal("OwnDeptAndSub should cover OwnDept and DeptAndBelow")
	}
	if scopeCoversDataScope(deptSub, authz.ScopeCustomDept) {
		t.Fatal("OwnDeptAndSub must not cover CustomDept")
	}
	if scopeCoversDataScope(nil, authz.ScopeSelfOnly) {
		t.Fatal("nil scope must deny")
	}
}
