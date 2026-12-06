package httpx_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/avent_erp/internal/platform/apperr"
	"github.com/avent_erp/internal/platform/httpx"
)

func TestDecodeJSON(t *testing.T) {
	var body struct {
		Name string `json:"name"`
	}
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"ok"}`))
	w := httptest.NewRecorder()
	if !httpx.DecodeJSON(w, r, &body) || body.Name != "ok" {
		t.Fatalf("decode failed: status=%d body=%s", w.Code, w.Body.String())
	}

	r2 := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"x","extra":1}`))
	w2 := httptest.NewRecorder()
	if httpx.DecodeJSON(w2, r2, &body) {
		t.Fatal("expected unknown field rejection")
	}
	if w2.Code != http.StatusBadRequest {
		t.Fatalf("status %d", w2.Code)
	}
	var env httpx.Envelope
	if err := json.Unmarshal(w2.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if env.Success || env.Message.FA == "" || env.Message.EN == "" {
		t.Fatalf("envelope %+v", env)
	}
}

func TestWriteSuccessAndFail(t *testing.T) {
	w := httptest.NewRecorder()
	httpx.WriteSuccess(w, http.StatusCreated, map[string]string{"id": "1"}, "created", "ایجاد شد")
	var ok httpx.Envelope
	if err := json.Unmarshal(w.Body.Bytes(), &ok); err != nil {
		t.Fatal(err)
	}
	if !ok.Success || ok.StatusCode != 201 || ok.Message.FA != "ایجاد شد" || ok.Data == nil {
		t.Fatalf("%+v", ok)
	}

	w2 := httptest.NewRecorder()
	httpx.WriteFail(w2, http.StatusConflict, "PHONE_TAKEN", "phone taken", "شماره تکراری است")
	var fail httpx.Envelope
	if err := json.Unmarshal(w2.Body.Bytes(), &fail); err != nil {
		t.Fatal(err)
	}
	if fail.Success || fail.ErrorCode != "PHONE_TAKEN" || fail.Message.EN != "phone taken" || fail.Data != nil {
		t.Fatalf("%+v", fail)
	}
}

func TestWriteAppError(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/x", nil)
	w := httptest.NewRecorder()
	httpx.WriteAppError(w, r, apperr.Forbidden)
	var env httpx.Envelope
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if env.Success || env.ErrorCode != "FORBIDDEN" || w.Code != http.StatusForbidden {
		t.Fatalf("%+v status=%d", env, w.Code)
	}

	w2 := httptest.NewRecorder()
	httpx.WriteAppError(w2, r, fmt.Errorf("db: %w", errors.New("boom")))
	if w2.Code != http.StatusInternalServerError {
		t.Fatalf("status %d", w2.Code)
	}
}
