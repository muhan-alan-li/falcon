package web_test

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/muhan-alan-li/falcon/internal/web"
)

func request(t *testing.T, method, target string) *httptest.ResponseRecorder {
	t.Helper()
	handler := web.New()
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec
}

func TestClientRoutesReturnIndex(t *testing.T) {
	targets := []string{
		"/",
		"/dashboard",
		"/transactions",
		"/transactions/new",
		"/transactions/1/edit",
		"/labels",
		"/budgets",
		"/accounts",
		"/reports",
		"/imports",
		"/not-a-route",
	}
	for _, target := range targets {
		rec := request(t, http.MethodGet, target)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: want 200, got %d", target, rec.Code)
		}
		if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/html") {
			t.Fatalf("%s: want text/html, got %q", target, got)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("%s: want no-store, got %q", target, got)
		}
		body := rec.Body.String()
		if !strings.Contains(body, `<div id="root"></div>`) {
			t.Fatalf("%s: index does not contain the React root", target)
		}
		if !strings.Contains(body, "/assets/") {
			t.Fatalf("%s: index does not reference the built assets", target)
		}
	}
}

func TestIndexHasNoRemoteAssets(t *testing.T) {
	rec := request(t, http.MethodGet, "/transactions")
	body := rec.Body.String()
	for _, forbidden := range []string{`src="http`, `href="http`, "htmx"} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("index contains %q", forbidden)
		}
	}
}

func TestAssetsAreImmutable(t *testing.T) {
	index := request(t, http.MethodGet, "/transactions").Body.String()
	asset := findAsset(t, index)
	rec := request(t, http.MethodGet, asset)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s: want 200, got %d", asset, rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
		t.Fatalf("%s: want immutable cache, got %q", asset, got)
	}
	if rec.Body.Len() == 0 {
		t.Fatalf("%s: body is empty", asset)
	}
}

func TestFaviconIsServed(t *testing.T) {
	for _, target := range []string{"/favicon.svg", "/favicon.ico", "/apple-touch-icon.png"} {
		rec := request(t, http.MethodGet, target)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: want 200, got %d", target, rec.Code)
		}
		if rec.Body.Len() == 0 {
			t.Fatalf("%s: body is empty", target)
		}
	}
}

func TestMissingAssetIsNotFound(t *testing.T) {
	for _, target := range []string{"/assets", "/assets/missing.js"} {
		rec := request(t, http.MethodGet, target)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s: want 404, got %d", target, rec.Code)
		}
		if strings.Contains(rec.Body.String(), `<div id="root">`) {
			t.Fatalf("%s: missing asset returned the index", target)
		}
	}
}

func TestAPIPathIsNotFound(t *testing.T) {
	rec := request(t, http.MethodGet, "/api/v1/health")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("want 404, got %d", rec.Code)
	}
}

func TestMutationIsNotFound(t *testing.T) {
	rec := request(t, http.MethodPost, "/transactions")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("want 404, got %d", rec.Code)
	}
}

func TestHeadReturnsIndexWithoutBody(t *testing.T) {
	rec := request(t, http.MethodHead, "/transactions")
	if rec.Code != http.StatusOK {
		t.Fatalf("want 200, got %d", rec.Code)
	}
	if rec.Body.Len() != 0 {
		t.Fatalf("want empty body, got %d bytes", rec.Body.Len())
	}
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/html") {
		t.Fatalf("want text/html, got %q", got)
	}
}

func findAsset(t *testing.T, index string) string {
	t.Helper()
	match := regexp.MustCompile(`src="(/assets/[^"]+)"`).FindStringSubmatch(index)
	if len(match) != 2 {
		t.Fatal("index does not contain a script asset")
	}
	return match[1]
}
