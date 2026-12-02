package admin

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestAdminUserSendEmailUsesPathRecipient(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := newStubAdminService()
	h := &UserHandler{adminService: svc}
	r := gin.New()
	r.POST("/users/:id/send-email", h.SendEmail)

	for _, id := range []string{"0", "-1", "abc"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/users/"+id+"/send-email", strings.NewReader(`{"subject":"s","body":"b"}`)))
		require.Equal(t, http.StatusBadRequest, w.Code)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/users/17/send-email", strings.NewReader(`{"subject":"s"}`)))
	require.Equal(t, http.StatusBadRequest, w.Code)
	require.Zero(t, svc.sentEmailUserID)

	w = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/users/17/send-email", strings.NewReader(`{"subject":"s","body":"b","email":"ignored@example.org","user_id":32}`))
	req.Header.Set("Idempotency-Key", "send-user-email-17")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	require.EqualValues(t, 17, svc.sentEmailUserID)
	require.Equal(t, "s", svc.sentEmailSubject)
	require.Equal(t, "b", svc.sentEmailBody)
	require.NotContains(t, w.Body.String(), "ignored@example.org")
}
