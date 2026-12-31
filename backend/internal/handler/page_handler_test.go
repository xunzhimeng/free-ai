package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func TestCleanPageImageRelativePath(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
		ok   bool
	}{
		{name: "single filename", in: "logo.png", want: "logo.png", ok: true},
		{name: "nested path", in: "images/logo.png", want: filepath.Join("images", "logo.png"), ok: true},
		{name: "dot prefix", in: "./logo.png", want: "logo.png", ok: true},
		{name: "url escaped slash", in: "images%2Flogo.png", want: filepath.Join("images", "logo.png"), ok: true},
		{name: "parent traversal", in: "../secret.png", ok: false},
		{name: "encoded parent traversal", in: "%2e%2e/secret.png", ok: false},
		{name: "backslash traversal", in: `images\secret.png`, ok: false},
		{name: "absolute path", in: "/etc/passwd", ok: false},
		{name: "encoded absolute path", in: "%2fetc/passwd", ok: false},
		{name: "encoded nul byte", in: "logo.png%00", ok: false},
		{name: "invalid escape", in: "logo.png%zz", ok: false},
		{name: "empty path", in: "", ok: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := cleanPageImageRelativePath(tt.in)
			if ok != tt.ok {
				t.Fatalf("ok = %v, want %v", ok, tt.ok)
			}
			if got != tt.want {
				t.Fatalf("path = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestResolvePageImagePath(t *testing.T) {
	root := t.TempDir()
	pagesDir := filepath.Join(root, "pages")
	base := filepath.Join(pagesDir, "guide")
	if err := os.MkdirAll(filepath.Join(base, "images"), 0755); err != nil {
		t.Fatalf("create images dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(base, "logo.png"), []byte("fake"), 0644); err != nil {
		t.Fatalf("create direct image: %v", err)
	}
	if err := os.WriteFile(filepath.Join(base, "images", "logo.png"), []byte("fake"), 0644); err != nil {
		t.Fatalf("create image: %v", err)
	}

	got, ok := resolvePageImagePath(pagesDir, base, "logo.png")
	if !ok {
		t.Fatal("expected direct image path to be accepted")
	}
	want := mustEvalSymlinks(t, filepath.Join(base, "logo.png"))
	if got != want {
		t.Fatalf("path = %q, want %q", got, want)
	}

	got, ok = resolvePageImagePath(pagesDir, base, "images/logo.png")
	if !ok {
		t.Fatal("expected nested image path to be accepted")
	}
	want = mustEvalSymlinks(t, filepath.Join(base, "images", "logo.png"))
	if got != want {
		t.Fatalf("path = %q, want %q", got, want)
	}

	if got, ok := resolvePageImagePath(pagesDir, base, "../guide.md"); ok {
		t.Fatalf("expected traversal to be rejected, got %q", got)
	}
}

func TestResolvePageImagePathRejectsSymlinkEscape(t *testing.T) {
	root := t.TempDir()
	pagesDir := filepath.Join(root, "pages")
	base := filepath.Join(pagesDir, "guide")
	outside := filepath.Join(root, "outside")

	if err := os.MkdirAll(base, 0755); err != nil {
		t.Fatalf("create page dir: %v", err)
	}
	if err := os.MkdirAll(outside, 0755); err != nil {
		t.Fatalf("create outside dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(outside, "secret.png"), []byte("secret"), 0644); err != nil {
		t.Fatalf("create outside file: %v", err)
	}
	if err := os.Symlink(outside, filepath.Join(base, "images")); err != nil {
		t.Skipf("symlink not supported: %v", err)
	}

	if got, ok := resolvePageImagePath(pagesDir, base, "images/secret.png"); ok {
		t.Fatalf("expected symlink escape to be rejected, got %q", got)
	}
}

func mustEvalSymlinks(t *testing.T, path string) string {
	t.Helper()

	realPath, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatalf("eval symlinks for %q: %v", path, err)
	}
	return realPath
}

type stubPageSettingRepo struct {
	values map[string]string
}

func (r *stubPageSettingRepo) Get(_ context.Context, _ string) (*service.Setting, error) {
	return nil, service.ErrSettingNotFound
}
func (r *stubPageSettingRepo) GetValue(_ context.Context, key string) (string, error) {
	if v, ok := r.values[key]; ok {
		return v, nil
	}
	return "", service.ErrSettingNotFound
}
func (r *stubPageSettingRepo) Set(_ context.Context, _, _ string) error { return nil }
func (r *stubPageSettingRepo) GetMultiple(_ context.Context, keys []string) (map[string]string, error) {
	out := make(map[string]string, len(keys))
	for _, k := range keys {
		if v, ok := r.values[k]; ok {
			out[k] = v
		}
	}
	return out, nil
}
func (r *stubPageSettingRepo) SetMultiple(_ context.Context, _ map[string]string) error { return nil }
func (r *stubPageSettingRepo) GetAll(_ context.Context) (map[string]string, error) {
	return r.values, nil
}
func (r *stubPageSettingRepo) Delete(_ context.Context, _ string) error { return nil }

func TestPageHandlerFindSlugVisibilityRespectsSubsiteCustomMenusToggle(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &stubPageSettingRepo{
		values: map[string]string{
			service.SettingKeyCustomMenuItems: `[{"id":"buy","url":"md:buy-credits","visibility":"user"},{"id":"ops","url":"md:ops-doc","visibility":"admin"}]`,
		},
	}
	h := NewPageHandler(t.TempDir(), service.NewSettingService(repo, &config.Config{}))

	menusOff := false
	menusOn := true
	makeCtx := func(site *service.Subsite) *gin.Context {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		req := httptest.NewRequest(http.MethodGet, "/api/v1/pages/buy-credits", nil)
		if site != nil {
			req = req.WithContext(service.WithSubsiteTenant(req.Context(), site))
		}
		c.Request = req
		return c
	}

	// Main site & subsite with custom_menus_enabled=true can resolve user markdown page.
	if vis, ok := h.findSlugVisibility(makeCtx(nil), "buy-credits"); !ok || vis != "user" {
		t.Fatalf("main site expected (user, true), got (%q, %v)", vis, ok)
	}
	if vis, ok := h.findSlugVisibility(makeCtx(&service.Subsite{ID: 1, Status: "active", CustomMenusEnabled: &menusOn}), "buy-credits"); !ok || vis != "user" {
		t.Fatalf("enabled subsite expected (user, true), got (%q, %v)", vis, ok)
	}

	// Subsite with custom_menus_enabled=false blocks user markdown pages, while admin-only pages remain visible.
	offCtx := makeCtx(&service.Subsite{ID: 2, Status: "active", CustomMenusEnabled: &menusOff})
	if vis, ok := h.findSlugVisibility(offCtx, "buy-credits"); ok {
		t.Fatalf("disabled subsite expected user page hidden, got (%q, true)", vis)
	}
	if vis, ok := h.findSlugVisibility(offCtx, "ops-doc"); !ok || vis != "admin" {
		t.Fatalf("disabled subsite expected admin page preserved, got (%q, %v)", vis, ok)
	}
}
