package cmd

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/LINBIT/linstor-gateway/pkg/rest"
)

func TestControllerOrigins(t *testing.T) {
	for _, tc := range []struct {
		controllers []string
		want        []string
	}{{
		controllers: []string{"10.0.0.1"},
		want:        []string{"http://10.0.0.1:3370", "https://10.0.0.1:3370", "https://10.0.0.1:3371"},
	}, {
		controllers: []string{"https://192.168.123.200:3371"},
		want:        []string{"http://192.168.123.200:3370", "https://192.168.123.200:3370", "https://192.168.123.200:3371"},
	}, {
		controllers: []string{"http://ctrl.example.com:3370"},
		want:        []string{"http://ctrl.example.com:3370", "https://ctrl.example.com:3370", "https://ctrl.example.com:3371"},
	}, {
		controllers: []string{"https://10.0.0.1"},
		want:        []string{"http://10.0.0.1:3370", "https://10.0.0.1:3370", "https://10.0.0.1:3371"},
	}, {
		controllers: []string{"https://10.0.0.1:8443"},
		want:        []string{"http://10.0.0.1:3370", "https://10.0.0.1:3370", "https://10.0.0.1:3371", "https://10.0.0.1:8443"},
	}, {
		controllers: []string{"https://ctrl.example.test:443"},
		want:        []string{"http://ctrl.example.test:3370", "https://ctrl.example.test:3370", "https://ctrl.example.test:3371", "https://ctrl.example.test"},
	}, {
		controllers: []string{"http://ctrl.example.test:80"},
		want:        []string{"http://ctrl.example.test:3370", "https://ctrl.example.test:3370", "https://ctrl.example.test:3371", "http://ctrl.example.test"},
	}, {
		controllers: []string{"https://[fd00::1]:443"},
		want:        []string{"http://[fd00::1]:3370", "https://[fd00::1]:3370", "https://[fd00::1]:3371", "https://[fd00::1]"},
	}, {
		controllers: []string{"10.0.0.1:3380"},
		want:        []string{"http://10.0.0.1:3370", "https://10.0.0.1:3370", "https://10.0.0.1:3371", "http://10.0.0.1:3380", "https://10.0.0.1:3380"},
	}, {
		controllers: []string{"linstor+ssl://10.0.0.1:3371"},
		want:        []string{"http://10.0.0.1:3370", "https://10.0.0.1:3370", "https://10.0.0.1:3371"},
	}, {
		controllers: []string{"https://[fd00::1]:3371"},
		want:        []string{"http://[fd00::1]:3370", "https://[fd00::1]:3370", "https://[fd00::1]:3371"},
	}, {
		controllers: []string{"https://10.0.0.1:3371", "http://10.0.0.1:3370", "10.0.0.2"},
		want: []string{
			"http://10.0.0.1:3370", "https://10.0.0.1:3370", "https://10.0.0.1:3371",
			"http://10.0.0.2:3370", "https://10.0.0.2:3370", "https://10.0.0.2:3371",
		},
	}, {
		controllers: []string{"ftp://10.0.0.1", "https://", "10.0.0.2"},
		want:        []string{"http://10.0.0.2:3370", "https://10.0.0.2:3370", "https://10.0.0.2:3371"},
	}, {
		controllers: nil,
		want:        nil,
	}} {
		if got := controllerOrigins(tc.controllers); !slices.Equal(got, tc.want) {
			t.Errorf("controllerOrigins(%q)\n got %q\nwant %q", tc.controllers, got, tc.want)
		}
	}
}

// The origins must match what browsers send in the Origin header, which
// leaves out default ports.
func TestControllerOriginsAllowBrowserOrigins(t *testing.T) {
	for _, tc := range []struct {
		controller string
		origin     string
		allowed    bool
	}{
		{"https://192.168.123.200:3371", "https://192.168.123.200:3371", true},
		{"https://192.168.123.200:3371", "http://192.168.123.200:3370", true},
		{"10.0.0.1", "https://10.0.0.1:3371", true},
		{"https://ctrl.example.test:443", "https://ctrl.example.test", true},
		{"http://ctrl.example.test:80", "http://ctrl.example.test", true},
		{"https://[fd00::1]:443", "https://[fd00::1]", true},
		{"https://192.168.123.200:3371", "https://192.168.123.201:3371", false},
		{"https://192.168.123.200:3371", "https://evil.example.com", false},
	} {
		handler := rest.NewCORS(controllerOrigins([]string{tc.controller})).Handler(http.NotFoundHandler())
		req := httptest.NewRequest(http.MethodOptions, "/api/v2/nfs", nil)
		req.Header.Set("Origin", tc.origin)
		req.Header.Set("Access-Control-Request-Method", http.MethodGet)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		got := rec.Header().Get("Access-Control-Allow-Origin")
		if tc.allowed && got != tc.origin || !tc.allowed && got != "" {
			t.Errorf("controller %q, preflight from %q: Access-Control-Allow-Origin = %q, allowed = %v", tc.controller, tc.origin, got, tc.allowed)
		}
	}
}

func TestCORSControllers(t *testing.T) {
	configured := []string{"https://192.168.123.200:3371"}

	t.Setenv("LS_CONTROLLERS", "")
	if got := corsControllers(nil); got != nil {
		t.Errorf("without controllers or $LS_CONTROLLERS: got %q, want none", got)
	}

	t.Setenv("LS_CONTROLLERS", "https://10.0.0.1:3371,10.0.0.2")
	if got, want := corsControllers(nil), []string{"https://10.0.0.1:3371", "10.0.0.2"}; !slices.Equal(got, want) {
		t.Errorf("from $LS_CONTROLLERS: got %q, want %q", got, want)
	}
	if got := corsControllers(configured); !slices.Equal(got, configured) {
		t.Errorf("configured controllers and $LS_CONTROLLERS: got %q, want the configured %q", got, configured)
	}
}
