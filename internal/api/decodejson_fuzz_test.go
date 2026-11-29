package api

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func FuzzDecodeJSON(f *testing.F) {
	f.Add(`{"name":"x"}`)
	f.Add(`{}`)
	f.Add(`{"name":"x","extra":1}`)
	f.Add(``)
	f.Add(`{`)
	f.Add(`null`)
	f.Add(`[]`)
	f.Add(strings.Repeat("a", 2<<20))
	f.Fuzz(func(t *testing.T, body string) {
		var target struct {
			Name string `json:"name"`
		}
		req := httptest.NewRequest("POST", "/", strings.NewReader(body))
		// must never panic; error or success both fine
		_ = decodeJSON(req, &target)
	})
}
