package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jdbnet/reframe/internal/auth"
	"github.com/jdbnet/reframe/internal/config"
	"github.com/jdbnet/reframe/internal/settings"
	"github.com/jdbnet/reframe/internal/store"
	"github.com/jdbnet/reframe/internal/testdb"
)

func request(h http.Handler, method, path, body string, cookies []*http.Cookie) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	for _, c := range cookies {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

var ui = fstest.MapFS{"index.html": {Data: []byte("<app-root>")}}

func TestLoginFlow(t *testing.T) {
	for _, driver := range testdb.Drivers() {
		t.Run(driver, func(t *testing.T) {
			db := testdb.Open(t, driver)
			a, err := auth.New(db, "admin", "secret", false)
			if err != nil {
				t.Fatal(err)
			}
			h := New(Deps{DB: db, Auth: a, UI: ui})
			save := func(cookies []*http.Cookie) int {
				return request(h, "PUT", "/api/v1/appearance", `{"accent":"#AABBCC"}`, cookies).Code
			}

			if got := save(nil); got != http.StatusUnauthorized {
				t.Fatalf("signed out: %d", got)
			}
			if got := request(h, "POST", "/api/v1/auth/login", `{"username":"admin","password":"no"}`, nil).Code; got != http.StatusUnauthorized {
				t.Fatalf("wrong password: %d", got)
			}
			login := request(h, "POST", "/api/v1/auth/login", `{"username":"admin","password":"secret"}`, nil)
			cookies := login.Result().Cookies()
			if login.Code != http.StatusOK || len(cookies) != 1 {
				t.Fatalf("login: %d, %d cookies", login.Code, len(cookies))
			}
			if got := save(cookies); got != http.StatusOK {
				t.Fatalf("signed in: %d", got)
			}
			if got := request(h, "GET", "/api/v1/appearance", "", nil).Body.String(); !strings.Contains(got, "#aabbcc") {
				t.Fatalf("appearance: %s", got)
			}

			// A restart with the same password keeps the session; a new password ends it.
			for _, tc := range []struct {
				password string
				want     int
			}{{"secret", http.StatusOK}, {"changed", http.StatusUnauthorized}} {
				a, err := auth.New(db, "admin", tc.password, false)
				if err != nil {
					t.Fatal(err)
				}
				h = New(Deps{DB: db, Auth: a, UI: ui})
				if got := save(cookies); got != tc.want {
					t.Fatalf("restart with %q: %d, want %d", tc.password, got, tc.want)
				}
			}
		})
	}
}

func TestLoginRateLimit(t *testing.T) {
	db := testdb.Open(t, config.SQLite)
	a, err := auth.New(db, "admin", "secret", false)
	if err != nil {
		t.Fatal(err)
	}
	h := New(Deps{DB: db, Auth: a, UI: ui})
	for range maxFailures {
		request(h, "POST", "/api/v1/auth/login", `{"username":"admin","password":"no"}`, nil)
	}
	if got := request(h, "POST", "/api/v1/auth/login", `{"username":"admin","password":"secret"}`, nil).Code; got != http.StatusTooManyRequests {
		t.Fatalf("got %d", got)
	}
}

func TestCrossSiteWriteRejected(t *testing.T) {
	db := testdb.Open(t, config.SQLite)
	a, err := auth.New(db, "admin", "", true)
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("PUT", "http://localhost/api/v1/appearance", strings.NewReader(`{"accent":""}`))
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	w := httptest.NewRecorder()
	New(Deps{DB: db, Auth: a, UI: ui, Config: config.Config{AuthDisabled: true}}).ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatalf("got %d", w.Code)
	}
}

func TestRoutes(t *testing.T) {
	db := testdb.Open(t, config.SQLite)
	a, err := auth.New(db, "admin", "", true)
	if err != nil {
		t.Fatal(err)
	}
	h := New(Deps{DB: db, Auth: a, UI: ui})
	for path, want := range map[string]int{
		"/":             http.StatusOK,
		"/settings":     http.StatusOK,
		"/healthz":      http.StatusOK,
		"/api/v1/nope":  http.StatusNotFound,
		"/main-GONE.js": http.StatusNotFound,
	} {
		if got := request(h, "GET", path, "", nil).Code; got != want {
			t.Errorf("%s: got %d, want %d", path, got, want)
		}
	}
}

func TestClientKeyReadsReports(t *testing.T) {
	db := testdb.Open(t, config.SQLite)
	a, err := auth.New(db, "admin", "secret", false)
	if err != nil {
		t.Fatal(err)
	}
	keys, err := settings.Open(db, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	h := New(Deps{DB: db, Auth: a, UI: ui, Settings: keys, Store: store.Store{DB: db}})
	status := func(role, path string) int {
		secret, err := keys.CreateKey(role, role)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest("GET", path, nil)
		r.Header.Set("Authorization", "Bearer "+secret)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	if got := status(settings.RoleClient, "/api/v1/reports?days=0"); got != http.StatusOK {
		t.Errorf("client key on reports: got %d", got)
	}
	if got := status(settings.RoleClient, "/api/v1/settings"); got != http.StatusForbidden {
		t.Errorf("client key on settings: got %d", got)
	}
	if got := status(settings.RoleWorker, "/api/v1/reports"); got != http.StatusForbidden {
		t.Errorf("worker key on reports: got %d", got)
	}
}
