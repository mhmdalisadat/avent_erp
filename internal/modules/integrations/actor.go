package integrations

import (
	"net/http"

	"github.com/avent_erp/internal/platform/auth"
	"github.com/avent_erp/internal/platform/httpx"
)

func shopActor(w http.ResponseWriter, r *http.Request) (orgID, userID string, ok bool) {
	userID, ok = auth.UserIDFromContext(r.Context())
	if !ok {
		httpx.WriteFail(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid api key", "کلید API نامعتبر است")
		return "", "", false
	}
	orgID, ok = shopOrgID(r.Context())
	if !ok {
		httpx.WriteFail(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid api key", "کلید API نامعتبر است")
		return "", "", false
	}
	return orgID, userID, true
}
