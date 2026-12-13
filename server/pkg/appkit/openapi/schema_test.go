package openapi

import (
	"testing"

	"github.com/google/uuid"
)

type embeddedPage struct {
	Page     int `json:"page" desc:"页码"`
	PageSize int `json:"pageSize" desc:"每页条数"`
}

type sampleInput struct {
	embeddedPage
	ID     uuid.UUID `json:"id" binding:"required" desc:"目标ID"`
	Status string    `json:"status,omitempty" binding:"oneof=draft published" desc:"状态"`
	Tags   []string  `json:"tags,omitempty"`
}

func TestSchemaOf(t *testing.T) {
	s := SchemaOf[sampleInput]()
	if s["type"] != "object" {
		t.Fatalf("expected object type, got %v", s["type"])
	}
	props, ok := s["properties"].(map[string]any)
	if !ok {
		t.Fatalf("expected properties map")
	}
	for _, key := range []string{"page", "pageSize", "id", "status", "tags"} {
		if _, exists := props[key]; !exists {
			t.Fatalf("missing property %q in schema: %v", key, props)
		}
	}
	idProp := props["id"].(Schema)
	if idProp["format"] != "uuid" || idProp["description"] != "目标ID" {
		t.Fatalf("unexpected id schema: %v", idProp)
	}
	statusProp := props["status"].(Schema)
	enumVals, ok := statusProp["enum"].([]string)
	if !ok || len(enumVals) != 2 {
		t.Fatalf("expected enum on status, got %v", statusProp["enum"])
	}
	reqs, ok := s["required"].([]string)
	if !ok || len(reqs) != 1 || reqs[0] != "id" {
		t.Fatalf("expected required=[id], got %v", s["required"])
	}
}
