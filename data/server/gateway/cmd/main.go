package main

import (
	"bytes"
	stdcontext "context"
	"encoding/json"
	"flag"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"shiguang/game"
	"shiguang/game/admin"
	"shiguang/game/message"
	"shiguang/game/modules/account"
	progressionmodule "shiguang/game/modules/progression"
	"shiguang/game/modules/user"
	"shiguang/gateway"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/serveridentity"
	"shiguang/pkg/storage"
	"strings"
	"syscall"
	"time"

	_ "net/http/pprof"
)

// gorilla/websocket logs every clean close as "discarding reader close error".
// With reconnects that flood journald and burns CPU on a small host.
type quietLogWriter struct{ w io.Writer }

func (q quietLogWriter) Write(p []byte) (int, error) {
	if bytes.Contains(p, []byte("discarding reader close error")) {
		return len(p), nil
	}
	return q.w.Write(p)
}

type apiResponse struct {
	http.ResponseWriter
	status int
}

func (w *apiResponse) WriteHeader(status int) {
	if w.status != 0 {
		return
	}
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *apiResponse) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(b)
}

func main() {
	log.SetOutput(quietLogWriter{os.Stderr})
	addr := flag.String("addr", "127.0.0.1:18880", "local listen address")
	root := flag.String("root", "..", "project root")
	publicURL := flag.String("public-url", "", "public HTTP origin")
	storageConfig := flag.String("storage-config", "", "protected MySQL/Redis config file")
	dataDir := flag.String("data-dir", "", "isolated JSON data directory (without storage-config)")
	progression := flag.Bool("progression", false, "enable locally validated progression modules")
	redeemConfig := flag.String("redeem-config", "", "optional server-side redemption-code configuration")
	adminTokenFile := flag.String("admin-token-file", "", "opt-in PHP admin API token file (32+ characters)")
	adminAddr := flag.String("admin-addr", "127.0.0.1:18890", "loopback-only management API address")
	importDir := flag.String("import-json", "", "import old roles without replacing SQL data, then exit")
	serverID := flag.Int64("server-id", 1, "local server ID")
	groupID := flag.Int64("group-id", 1, "local activity matching group ID")
	serverList := flag.String("server-list", "", "comma-separated group server IDs (default: server-id)")
	flag.Parse()
	identity, err := serveridentity.Parse(*serverID, *groupID, *serverList)
	if err != nil {
		log.Fatal(err)
	}
	abs, err := filepath.Abs(*root)
	if err != nil {
		log.Fatal(err)
	}
	var store *storage.Store
	if *storageConfig != "" {
		store, err = storage.OpenConfig(*storageConfig)
	} else {
		dir := *dataDir
		if dir == "" {
			dir = filepath.Join(abs, "server", "data")
		}
		store, err = storage.New(dir)
	}
	if err != nil {
		log.Fatal(err)
	}
	defer store.Close()
	if *importDir != "" {
		count, e := store.ImportJSON(*importDir)
		if e != nil {
			log.Fatal(e)
		}
		log.Printf("imported roles=%d", count)
		return
	}
	baseURL := *publicURL
	if baseURL == "" {
		baseURL = "http://" + *addr
	}
	accounts := account.NewWithIdentity(store, strings.TrimRight(baseURL, "/"), identity)
	context := &message.Context{Store: store, Initialize: func(account string) *storage.Role {
		return user.InitialWithIdentity(account, identity)
	}, ValidateTicket: accounts.Validate}
	if *progression {
		log.Print("loading progression configuration")
		catalog, e := gameconfig.Load(filepath.Join(abs, "server", "pkg", "gameconfig", "data"))
		if e != nil {
			log.Fatal(e)
		}
		context.Engine = &gameplay.Engine{Config: catalog, Identity: identity, ClosedActivities: gameplay.ProductionActivityClosures(), RotateActivities: true, ChatClosed: true}
		if *redeemConfig != "" {
			rules, err := gameplay.LoadRedeemCodes(*redeemConfig)
			if err != nil {
				log.Fatal("redemption configuration rejected")
			}
			context.Engine.RedeemCodes = rules
		}
		log.Print("progression configuration loaded")
	}
	modules := game.New(context)
	lifetime, stop := signal.NotifyContext(stdcontext.Background(), os.Interrupt, syscall.SIGTERM)
	timersDone := make(chan struct{})
	go func() {
		defer close(timersDone)
		progressionmodule.RunActivityTimers(lifetime, context, func(err error) { log.Printf("activity timer: %v", err) })
	}()
	defer func() { stop(); <-timersDone }()
	if *adminTokenFile != "" {
		host, _, err := net.SplitHostPort(*adminAddr)
		ip := net.ParseIP(host)
		if err != nil || ip == nil || !ip.IsLoopback() || context.Engine == nil {
			log.Fatal("admin requires a literal loopback address and -progression")
		}
		token, err := os.ReadFile(*adminTokenFile)
		if err != nil || len(strings.TrimSpace(string(token))) < 32 {
			log.Fatal("admin token file missing or invalid")
		}
		listener, err := net.Listen("tcp", *adminAddr)
		if err != nil {
			log.Fatal(err)
		}
		defer listener.Close()
		adminServer := &http.Server{Handler: &admin.Handler{Store: store, Engine: context.Engine, Token: strings.TrimSpace(string(token)), ServerID: identity.ServerID(), Committed: context.AdminCommitted}, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 30 * time.Second}
		go func() {
			if err := adminServer.Serve(listener); err != nil && err != http.ErrServerClosed {
				log.Print("admin listener stopped")
			}
		}()
	}
	mux := http.NewServeMux()
	accounts.Register(mux)
	monitor := gateway.NewTrafficMonitor(log.Default())
	monitorCtx, stopMonitor := stdcontext.WithCancel(lifetime)
	defer stopMonitor()
	go monitor.Run(monitorCtx)
	mux.Handle("/ws", &gateway.Gateway{Registry: modules.Registry, Monitor: monitor, ClientIdentity: func(r *http.Request) (string, string) {
		cookie, err := r.Cookie("sg_session")
		if err != nil {
			return "", ""
		}
		account, err := store.AuthSession(cookie.Value)
		if err != nil {
			return "", ""
		}
		return account.Username, account.RoleAccount
	}})
	mux.Handle("/new_cn_31/", http.StripPrefix("/", http.FileServer(http.Dir(filepath.Join(abs, "frontend", "cdn")))))
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"status": "ok", "time": time.Now().UnixMilli()})
	})
	// Loopback-only diagnostics; nginx does not expose :18880 publicly as /debug/.
	mux.Handle("/debug/pprof/", http.DefaultServeMux)
	web := http.FileServer(http.Dir(filepath.Join(abs, "frontend", "web")))
	mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" || filepath.Ext(r.URL.Path) == ".js" {
			w.Header().Set("Cache-Control", "no-store")
		}
		web.ServeHTTP(w, r)
	}))
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Wrap only local API responses; preserve WebSocket's Hijacker interface.
		if strings.HasPrefix(r.URL.Path, "/server/") || strings.HasPrefix(r.URL.Path, "/player/") {
			response := &apiResponse{ResponseWriter: w}
			mux.ServeHTTP(response, r)
			status := response.status
			if status == 0 {
				status = http.StatusOK
			}
			log.Printf("http %s %s status=%d", r.Method, r.URL.Path, status)
			return
		}
		mux.ServeHTTP(w, r)
	})
	server := &http.Server{Addr: *addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	log.SetOutput(quietLogWriter{os.Stdout})
	log.Printf("Local client: http://%s", *addr)
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		<-lifetime.Done()
		ctx, cancel := stdcontext.WithTimeout(stdcontext.Background(), 15*time.Second)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			log.Printf("HTTP shutdown: %v", err)
		}
	}()
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Printf("HTTP listener: %v", err)
	}
	stop()
	<-shutdownDone
}
