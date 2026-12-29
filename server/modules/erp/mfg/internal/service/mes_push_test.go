package service

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	mfgtypes "base-admin/modules/erp/mfg/internal/types"
	"base-admin/modules/erp/mfg/model"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func TestValidateMesURL(t *testing.T) {
	cases := []struct {
		raw     string
		wantErr bool
	}{
		{"https://mes.example.com/api/work-orders", false},
		{"http://127.0.0.1:8080/push", false},
		{"", true},
		{"ftp://mes.example.com/push", true},
		{"not-a-url", true},
	}
	for _, tc := range cases {
		_, err := validateMesURL(tc.raw)
		if (err != nil) != tc.wantErr {
			t.Errorf("validateMesURL(%q) err=%v, wantErr=%v", tc.raw, err, tc.wantErr)
		}
	}
}

func TestExecuteMesHTTPRequest_AuthAndCustomHeaders(t *testing.T) {
	var gotMethod, gotAuth, gotCustom, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotAuth = r.Header.Get("Authorization")
		gotCustom = r.Header.Get("X-Plant-Code")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"code":0,"msg":"ok"}`))
	}))
	defer srv.Close()

	cfg := &model.MfgMesConfig{
		EndpointURL:   srv.URL,
		HTTPMethod:    http.MethodPost,
		AuthType:      "bearer",
		AuthToken:     "secret-tok",
		CustomHeaders: model.StringMap{"X-Plant-Code": "P01"},
	}

	status, body, err, _ := executeMesHTTPRequest(context.Background(), cfg, http.MethodPost, []byte(`{"billNo":"MO001"}`), 5*time.Second)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if status != http.StatusOK {
		t.Fatalf("want status 200, got %d", status)
	}
	if gotMethod != http.MethodPost || gotAuth != "Bearer secret-tok" || gotCustom != "P01" {
		t.Fatalf("unexpected request headers/method: method=%s auth=%s custom=%s", gotMethod, gotAuth, gotCustom)
	}
	if gotBody != `{"billNo":"MO001"}` {
		t.Fatalf("unexpected body: %s", gotBody)
	}
	if !strings.Contains(body, `"ok"`) {
		t.Fatalf("unexpected response body: %s", body)
	}
}

func TestExecuteMesHTTPRequest_BasicAndAPIKeyAndError(t *testing.T) {
	var gotAuth, gotAPIKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotAPIKey = r.Header.Get("X-MES-Key")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("internal error"))
	}))
	defer srv.Close()

	// Basic auth + 500 response
	cfgBasic := &model.MfgMesConfig{
		EndpointURL:  srv.URL,
		AuthType:     "basic",
		AuthUsername: "erp",
		AuthToken:    "pass123",
	}
	status, body, err, _ := executeMesHTTPRequest(context.Background(), cfgBasic, http.MethodPut, []byte(`{}`), 5*time.Second)
	if err != nil {
		t.Fatalf("unexpected transport err: %v", err)
	}
	if status != http.StatusInternalServerError || body != "internal error" {
		t.Fatalf("want 500/internal error, got %d/%q", status, body)
	}
	wantBasic := "Basic " + base64.StdEncoding.EncodeToString([]byte("erp:pass123"))
	if gotAuth != wantBasic {
		t.Fatalf("want basic auth %q, got %q", wantBasic, gotAuth)
	}

	// API key auth
	cfgKey := &model.MfgMesConfig{
		EndpointURL: srv.URL,
		AuthType:    "api_key",
		AuthHeader:  "X-MES-Key",
		AuthToken:   "k-999",
	}
	_, _, err, _ = executeMesHTTPRequest(context.Background(), cfgKey, http.MethodPost, []byte(`{}`), 5*time.Second)
	if err != nil {
		t.Fatalf("unexpected transport err: %v", err)
	}
	if gotAPIKey != "k-999" {
		t.Fatalf("want X-MES-Key k-999, got %q", gotAPIKey)
	}
}

func TestEvaluateMesResponse(t *testing.T) {
	cases := []struct {
		name       string
		status     int
		body       string
		wantOK     bool
		wantErrSub string
	}{
		{
			name:       "http 200 with string result false and message",
			status:     http.StatusOK,
			body:       `{"result":"false","message":"42601: syntax error at or near \"status\"\r\n\r\nPOSITION: 94","data":{}}`,
			wantOK:     false,
			wantErrSub: `42601: syntax error at or near "status"`,
		},
		{
			name:       "http 200 with bool result false",
			status:     http.StatusOK,
			body:       `{"result":false,"msg":"工单号重复"}`,
			wantOK:     false,
			wantErrSub: "工单号重复",
		},
		{
			name:       "http 200 with success false",
			status:     http.StatusOK,
			body:       `{"success":false,"errorMessage":"缺少产线编码"}`,
			wantOK:     false,
			wantErrSub: "缺少产线编码",
		},
		{
			name:       "http 200 with error code 500",
			status:     http.StatusOK,
			body:       `{"code":500,"message":"MES internal failure"}`,
			wantOK:     false,
			wantErrSub: "MES internal failure",
		},
		{
			name:   "http 200 with string result true",
			status: http.StatusOK,
			body:   `{"result":"true","message":"ok","data":{"id":1}}`,
			wantOK: true,
		},
		{
			name:   "http 200 with code 0",
			status: http.StatusOK,
			body:   `{"code":0,"msg":"ok"}`,
			wantOK: true,
		},
		{
			name:   "http 200 plain text",
			status: http.StatusOK,
			body:   `OK`,
			wantOK: true,
		},
		{
			name:       "http 500 with json message",
			status:     http.StatusInternalServerError,
			body:       `{"result":"false","message":"db error"}`,
			wantOK:     false,
			wantErrSub: "HTTP 500: db error",
		},
		{
			name:       "http 502 empty body",
			status:     http.StatusBadGateway,
			body:       "",
			wantOK:     false,
			wantErrSub: "HTTP 502",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ok, errMsg := evaluateMesResponse(tc.status, tc.body)
			if ok != tc.wantOK {
				t.Fatalf("evaluateMesResponse(%d, %q) ok=%v, want %v (errMsg=%q)", tc.status, tc.body, ok, tc.wantOK, errMsg)
			}
			if !tc.wantOK && tc.wantErrSub != "" && !strings.Contains(errMsg, tc.wantErrSub) {
				t.Fatalf("evaluateMesResponse errMsg=%q, want substring %q", errMsg, tc.wantErrSub)
			}
		})
	}
}

func TestBuildMesWorkOrderPayload_IncludesModel(t *testing.T) {
	now := time.Date(2026, 12, 29, 15, 0, 0, 0, time.UTC)
	orderID := uuid.New()
	itemID := uuid.New()
	childID := uuid.New()

	payload := buildMesWorkOrderPayload(
		mfgtypes.OrderView{
			ID:        orderID,
			BillNo:    "MO202612290001",
			BillDate:  now,
			ItemID:    itemID,
			ItemCode:  "FG-001",
			ItemName:  "智能控制器",
			Spec:      "24V",
			Model:     "CTRL-X200",
			UnitName:  "台",
			PlanQty:   decimal.NewFromInt(10),
			MfgStatus: "released",
		},
		[]mfgtypes.OrderBomView{
			{
				LineNo:      1,
				ChildItemID: childID,
				ItemCode:    "RM-001",
				ItemName:    "主控芯片",
				Spec:        "QFP64",
				Model:       "STM32F407",
				UnitName:    "颗",
				QtyPer:      decimal.NewFromInt(1),
				RequiredQty: decimal.NewFromInt(10),
			},
		},
		now,
	)

	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("json.Unmarshal failed: %v", err)
	}
	if decoded["itemCode"] != "FG-001" || decoded["model"] != "CTRL-X200" {
		t.Fatalf("unexpected header itemCode/model: %v / %v", decoded["itemCode"], decoded["model"])
	}
	boms, ok := decoded["boms"].([]any)
	if !ok || len(boms) != 1 {
		t.Fatalf("expected 1 bom line, got %v", decoded["boms"])
	}
	bom0 := boms[0].(map[string]any)
	if bom0["itemCode"] != "RM-001" || bom0["model"] != "STM32F407" {
		t.Fatalf("unexpected bom itemCode/model: %v / %v", bom0["itemCode"], bom0["model"])
	}
}
