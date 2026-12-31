package utils

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestResponse(t *testing.T) {
	for _, tc := range []struct {
		name  string
		write func(*gin.Context)
		want  map[string]any
	}{
		{"success", func(c *gin.Context) { Success(c, gin.H{"id": 42}) },
			map[string]any{"code": 0.0, "msg": "success", "data": map[string]any{"id": 42.0}}},
		{"empty", func(c *gin.Context) { Success(c, nil) },
			map[string]any{"code": 0.0, "msg": "success", "data": nil}},
		{"error", func(c *gin.Context) { Error(c, 403, "access denied") },
			map[string]any{"code": 403.0, "msg": "access denied", "data": nil}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			tc.write(c)
			if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "application/json; charset=utf-8" {
				t.Fatalf("status=%d headers=%v", w.Code, w.Header())
			}
			var got map[string]any
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}
