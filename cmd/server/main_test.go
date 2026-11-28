package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

type fakeCache map[string]string

func (c fakeCache) Get(id string) (string, bool) {
	value, ok := c[id]
	return value, ok
}

func TestHandler(t *testing.T) {
	h := handler(fakeCache{"test": `{"order_uid":"test"}`})
	for _, tc := range []struct {
		method, path string
		code         int
		body         string
	}{
		{"GET", "/", 200, "<!"},
		{"GET", "/api/orders/test", 200, `{"order_uid":"test"}`},
		{"GET", "/api/orders/missing", 404, `"error"`},
		{"GET", "/api/orders/bad%2Fid", 400, `"error"`},
		{"POST", "/api/orders/test", 405, ""},
	} {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
			if w.Code != tc.code || !strings.Contains(w.Body.String(), tc.body) {
				t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
			}
		})
	}
}
