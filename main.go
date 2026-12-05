// Trunnion desktop launcher.
//
// Serves the embedded app (app/) on 127.0.0.1, opens it in its own Edge or Chrome
// app window, and gives the page a few things a browser tab can't do:
//
//	GET  /api/hello            {"app":"trunnion","version":...}  (the page switches to desktop mode)
//	GET  /api/load?key=K       a JSON blob saved earlier (autosave)
//	POST /api/store?key=K      save a JSON blob
//	POST /api/save?name=F      native "Save As" dialog, writes the body to the chosen file
//	GET  /api/ping             heartbeat; the launcher quits when the window has been closed
//
// Everything it writes lives in a "TrunnionData" folder next to the exe (portable),
// or in %LOCALAPPDATA%\Trunnion when that folder isn't writable.
package main

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	appVersion    = "1.0.0"
	preferredPort = 47291
)

//go:embed app
var appFiles embed.FS

var (
	dataDir   string
	lastPing  atomic.Int64
	gotPing   atomic.Bool
	settingsM sync.Mutex
)

func main() {
	dataDir = findDataDir()
	logFile, _ := os.OpenFile(filepath.Join(dataDir, "trunnion.log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if logFile != nil {
		log.SetOutput(logFile)
	}

	// Already running? Just open another window onto it.
	url := fmt.Sprintf("http://127.0.0.1:%d/", preferredPort)
	if isTrunnion(url) {
		if err := openWindow(url); err != nil {
			fatal("Trunnion is already running, but a new window couldn't be opened:\n" + err.Error())
		}
		return
	}

	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", preferredPort))
	if err != nil { // port taken by something else: any free port works (autosave lives on disk anyway)
		ln, err = net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			fatal("Trunnion couldn't start its local server:\n" + err.Error())
		}
	}
	url = fmt.Sprintf("http://%s/", ln.Addr().String())
	log.Printf("Trunnion %s serving %s, data in %s", appVersion, url, dataDir)

	srv := &http.Server{Handler: routes(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Print(err)
		}
	}()

	lastPing.Store(time.Now().Unix())
	browserDone := make(chan struct{})
	if err := openAppWindow(url, browserDone); err != nil {
		fatal("Trunnion couldn't open a window:\n" + err.Error())
	}
	waitForClose(browserDone)
	log.Print("window closed, exiting")
}

// The app window is gone when its browser process has exited and the page has stopped
// pinging. A minimised window pings slowly (browsers throttle timers), so be patient.
func waitForClose(browserDone <-chan struct{}) {
	exited := false
	for {
		select {
		case <-browserDone:
			exited = true
			browserDone = nil
		case <-time.After(2 * time.Second):
		}
		quiet := time.Since(time.Unix(lastPing.Load(), 0))
		grace := 12 * time.Second
		if !gotPing.Load() {
			grace = 90 * time.Second // first start of a fresh browser profile can be slow
		}
		if (exited && quiet > grace) || quiet > 5*time.Minute {
			return
		}
	}
}

func routes() http.Handler {
	mux := http.NewServeMux()
	sub, _ := fs.Sub(appFiles, "app")
	files := http.FileServer(http.FS(sub))
	mux.Handle("/", noCache(files))

	mux.HandleFunc("/api/hello", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"app": "trunnion", "version": appVersion, "data": dataDir})
	})
	mux.HandleFunc("/api/ping", func(w http.ResponseWriter, r *http.Request) {
		lastPing.Store(time.Now().Unix())
		gotPing.Store(true)
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/api/load", func(w http.ResponseWriter, r *http.Request) {
		key, ok := cleanKey(r.URL.Query().Get("key"))
		if !ok {
			http.Error(w, "bad key", http.StatusBadRequest)
			return
		}
		b, err := os.ReadFile(filepath.Join(dataDir, key+".json"))
		if err != nil {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(b)
	})
	mux.HandleFunc("/api/store", func(w http.ResponseWriter, r *http.Request) {
		key, ok := cleanKey(r.URL.Query().Get("key"))
		if !ok || r.Method != http.MethodPost {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<20))
		if err != nil || !json.Valid(b) {
			http.Error(w, "bad body", http.StatusBadRequest)
			return
		}
		if err := writeAtomic(filepath.Join(dataDir, key+".json"), b); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/api/save", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", http.StatusMethodNotAllowed)
			return
		}
		name := filepath.Base(strings.ReplaceAll(r.URL.Query().Get("name"), "\\", "/"))
		if name == "." || name == "/" || name == "" {
			name = "trunnion-export"
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 512<<20))
		if err != nil {
			writeJSON(w, map[string]any{"status": "error", "error": err.Error()})
			return
		}
		ext := strings.ToLower(filepath.Ext(name))
		dir := getSetting("dir" + ext)
		path, err := saveDialog(name, dir)
		if err != nil {
			writeJSON(w, map[string]any{"status": "error", "error": err.Error()})
			return
		}
		if path == "" {
			writeJSON(w, map[string]any{"status": "cancelled"})
			return
		}
		if filepath.Ext(path) == "" && ext != "" {
			path += ext
		}
		if err := writeAtomic(path, body); err != nil {
			writeJSON(w, map[string]any{"status": "error", "error": err.Error()})
			return
		}
		setSetting("dir"+ext, filepath.Dir(path))
		log.Printf("saved %s (%d bytes)", path, len(body))
		writeJSON(w, map[string]any{"status": "saved", "path": path})
	})
	return localOnly(mux)
}

// Only answer pages served by this launcher (blocks other websites from poking the API).
func localOnly(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, _ := net.SplitHostPort(r.Host)
		if host != "127.0.0.1" && host != "localhost" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if o := r.Header.Get("Origin"); o != "" && !strings.HasPrefix(o, "http://127.0.0.1:") && !strings.HasPrefix(o, "http://localhost:") {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		h.ServeHTTP(w, r)
	})
}

func noCache(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		h.ServeHTTP(w, r)
	})
}

var keyRe = regexp.MustCompile(`^[a-z0-9_-]{1,40}$`)

func cleanKey(k string) (string, bool) { return k, keyRe.MatchString(k) }

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func writeAtomic(path string, b []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func isTrunnion(url string) bool {
	c := http.Client{Timeout: 700 * time.Millisecond}
	r, err := c.Get(url + "api/hello")
	if err != nil {
		return false
	}
	defer r.Body.Close()
	var j map[string]any
	return json.NewDecoder(r.Body).Decode(&j) == nil && j["app"] == "trunnion"
}

// Portable first: TrunnionData next to the exe. Fall back to the user's app-data folder.
func findDataDir() string {
	if exe, err := os.Executable(); err == nil {
		d := filepath.Join(filepath.Dir(exe), "TrunnionData")
		if os.MkdirAll(d, 0o755) == nil {
			probe := filepath.Join(d, ".write-test")
			if os.WriteFile(probe, []byte("ok"), 0o644) == nil {
				os.Remove(probe)
				return d
			}
		}
	}
	base, err := os.UserConfigDir()
	if err != nil {
		base = os.TempDir()
	}
	d := filepath.Join(base, "Trunnion")
	os.MkdirAll(d, 0o755)
	return d
}

func getSetting(k string) string {
	settingsM.Lock()
	defer settingsM.Unlock()
	m := map[string]string{}
	if b, err := os.ReadFile(filepath.Join(dataDir, "settings.json")); err == nil {
		json.Unmarshal(b, &m)
	}
	return m[k]
}

func setSetting(k, v string) {
	settingsM.Lock()
	defer settingsM.Unlock()
	p := filepath.Join(dataDir, "settings.json")
	m := map[string]string{}
	if b, err := os.ReadFile(p); err == nil {
		json.Unmarshal(b, &m)
	}
	m[k] = v
	b, _ := json.MarshalIndent(m, "", "  ")
	writeAtomic(p, b)
}
