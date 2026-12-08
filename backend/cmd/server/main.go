package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"connectrpc.com/connect"
	connectcors "connectrpc.com/cors"
	appai "github.com/Tattsum/blog/backend/internal/application/ai"
	uploadapp "github.com/Tattsum/blog/backend/internal/application/upload"
	"github.com/Tattsum/blog/backend/internal/infrastructure/cfaccess"
	"github.com/Tattsum/blog/backend/internal/infrastructure/media"
	"github.com/Tattsum/blog/backend/internal/infrastructure/mysql"
	"github.com/Tattsum/blog/backend/internal/infrastructure/pwnedpasswords"
	"github.com/Tattsum/blog/backend/internal/infrastructure/vertexai"
	"github.com/Tattsum/blog/backend/internal/interface/rpc"
	uploadhandler "github.com/Tattsum/blog/backend/internal/interface/upload"
	blogv1connect "github.com/Tattsum/blog/gen/blog/v1/blogv1connect"
	"github.com/rs/cors"
)

const rpcReadMaxBytes = 1 << 20

var rpcReadLimit = connect.WithReadMaxBytes(rpcReadMaxBytes)

func main() {
	os.Exit(run())
}

func run() int {
	initLogging()

	addr := ":" + envOrDefault("PORT", "8080")

	mux := http.NewServeMux()
	ready := false
	mux.HandleFunc("/ready", func(w http.ResponseWriter, _ *http.Request) {
		if !ready {
			http.Error(w, "starting", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok"))
	})

	dsn := os.Getenv("DATABASE_DSN")
	if dsn != "" {
		db, err := mysql.NewDB(mysql.Config{
			DSN:             dsn,
			MaxOpenConns:    10,
			MaxIdleConns:    5,
			ConnMaxLifetime: time.Hour,
		})
		if err != nil {
			slog.Error("database", "err", err)
			return 1
		}
		defer func() {
			if err := db.Close(); err != nil {
				slog.Error("db close", "err", err)
			}
		}()

		postRepo := mysql.NewPostRepository(db)
		tagRepo := mysql.NewTagRepository(db)
		userRepo := mysql.NewUserRepository(db)
		sessionStore := mysql.NewSessionStore(db)
		access, err := cfaccess.NewFromEnv()
		if err != nil {
			slog.Error("cloudflare access configuration", "err", err)
			return 1
		}
		loginAccess, adminKey := adminAuth(access, os.Getenv("ADMIN_API_KEY"))
		switch {
		case access != nil:
			slog.Info("cloudflare access required for admin login; ADMIN_API_KEY is ignored")
		case os.Getenv("K_SERVICE") != "":
			slog.Warn("cloudflare access verification disabled; set ACCESS_TEAM_DOMAIN and ACCESS_AUD")
		}

		var geminiGen appai.TextGenerator
		var claudeGen appai.TextGenerator
		ctxBg := context.Background()
		provider := strings.ToLower(strings.TrimSpace(os.Getenv("AI_PROVIDER")))
		if cl, err := appai.NewVertexClaudeFromEnv(ctxBg); err != nil {
			slog.Warn("vertex claude disabled", "err", err)
		} else if cl != nil {
			claudeGen = cl
		}
		if vc, err := vertexai.NewFromEnv(ctxBg); err != nil {
			slog.Warn("vertex gemini disabled", "err", err)
		} else if vc != nil {
			geminiGen = appai.NewVertexGemini(vc)
		}
		if provider == "vertex-claude" || provider == "claude" {
			if claudeGen != nil {
				slog.Info("ai provider default", "name", "vertex-claude")
			}
		} else if geminiGen != nil {
			slog.Info("ai provider default", "name", "vertex-gemini")
		}

		postPath, postHandler := blogv1connect.NewPostServiceHandler(rpc.NewPostServer(postRepo, adminKey, sessionStore, provider, geminiGen, claudeGen), rpcReadLimit)
		tagPath, tagHandler := blogv1connect.NewTagServiceHandler(rpc.NewTagServer(tagRepo, adminKey, sessionStore), rpcReadLimit)
		aiPath, aiHandler := blogv1connect.NewAIServiceHandler(rpc.NewAIServer(adminKey, sessionStore, provider, geminiGen, claudeGen), rpcReadLimit)
		authPath, authHandler := blogv1connect.NewAuthServiceHandler(rpc.NewAuthServer(userRepo, sessionStore, 24*time.Hour, loginAccess, pwnedpasswords.NewDefault()), rpcReadLimit)

		mux.Handle(postPath, postHandler)
		mux.Handle(tagPath, tagHandler)
		mux.Handle(aiPath, aiHandler)
		mux.Handle(authPath, authHandler)
		slog.Info("rpc handlers registered")

		var mediaStorage uploadapp.MediaStorage
		mediaStorageKind := strings.ToLower(strings.TrimSpace(os.Getenv("MEDIA_STORAGE")))
		switch mediaStorageKind {
		case "gcs":
			bucket := strings.TrimSpace(os.Getenv("GCS_MEDIA_BUCKET"))
			if bucket == "" {
				slog.Error("media storage initialization failed", "storage", "gcs", "missing_env", "GCS_MEDIA_BUCKET")
				return 1
			}
			publicBaseURL := strings.TrimSpace(os.Getenv("GCS_PUBLIC_BASE_URL"))
			gcs, err := media.NewGCSStorage(ctxBg, bucket, publicBaseURL)
			if err != nil {
				slog.Error("media storage initialization failed", "storage", "gcs", "bucket", bucket, "err", err)
				return 1
			}
			defer func() { _ = gcs.Close() }()
			mediaStorage = gcs
			slog.Info("media storage", "provider", "gcs", "bucket", bucket)
		case "r2":
			accountID := strings.TrimSpace(os.Getenv("R2_ACCOUNT_ID"))
			accessKeyID := strings.TrimSpace(os.Getenv("R2_ACCESS_KEY_ID"))
			secretAccessKey := strings.TrimSpace(os.Getenv("R2_SECRET_ACCESS_KEY"))
			bucket := strings.TrimSpace(os.Getenv("R2_BUCKET"))
			publicBaseURL := strings.TrimSpace(os.Getenv("R2_PUBLIC_BASE_URL"))
			var missingEnv []string
			for _, e := range []struct{ name, value string }{
				{"R2_ACCOUNT_ID", accountID},
				{"R2_ACCESS_KEY_ID", accessKeyID},
				{"R2_SECRET_ACCESS_KEY", secretAccessKey},
				{"R2_BUCKET", bucket},
				{"R2_PUBLIC_BASE_URL", publicBaseURL},
			} {
				if e.value == "" {
					missingEnv = append(missingEnv, e.name)
				}
			}
			if len(missingEnv) > 0 {
				slog.Error("media storage initialization failed", "storage", "r2", "missing_env", missingEnv)
				return 1
			}
			r2, err := media.NewR2Storage(ctxBg, accountID, accessKeyID, secretAccessKey, bucket, publicBaseURL)
			if err != nil {
				slog.Error("media storage initialization failed", "storage", "r2", "bucket", bucket, "err", err)
				return 1
			}
			mediaStorage = r2
			slog.Info("media storage", "provider", "r2", "bucket", bucket)
		case "", "local":
			if os.Getenv("K_SERVICE") != "" {
				slog.Error("Cloud Run requires MEDIA_STORAGE=gcs or r2")
				return 1
			}
			uploadDir := envOrDefault("UPLOAD_DIR", "uploads")
			baseURL := os.Getenv("BASE_URL")
			local, err := media.NewLocalStorage(uploadDir, baseURL)
			if err != nil {
				slog.Error("media storage initialization failed", "storage", "local", "dir", uploadDir, "err", err)
				return 1
			}
			mediaStorage = local
			mux.Handle("/uploads/", http.StripPrefix("/uploads/", http.FileServer(http.Dir(local.Dir()))))
			slog.Info("media storage", "provider", "local", "dir", uploadDir)
		default:
			slog.Error("unknown MEDIA_STORAGE", "value", mediaStorageKind)
			return 1
		}
		mux.Handle("/upload", uploadhandler.NewHandler(mediaStorage, adminKey, sessionStore))
		ready = true
	} else {
		slog.Warn("DATABASE_DSN not set; RPC handlers not registered")
	}

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	server := newHTTPServer(addr, mux)
	go func() {
		slog.Info("listening", "addr", addr)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("server error", "err", err)
			os.Exit(1)
		}
	}()
	<-quit

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		slog.Error("graceful shutdown failed", "err", err)
	}
	return 0
}

func newHTTPServer(addr string, handler http.Handler) *http.Server {
	allowedOrigins := strings.Split(envOrDefault("CORS_ALLOWED_ORIGINS", "https://tattsum.com,http://localhost:3000"), ",")
	for i := range allowedOrigins {
		allowedOrigins[i] = strings.TrimSpace(allowedOrigins[i])
	}
	corsHandler := cors.New(cors.Options{
		AllowedOrigins:   allowedOrigins,
		AllowedMethods:   connectcors.AllowedMethods(),
		AllowedHeaders:   append(connectcors.AllowedHeaders(), "Authorization", "X-Admin-Key", "X-AI-Provider"),
		ExposedHeaders:   connectcors.ExposedHeaders(),
		MaxAge:           7200,
		AllowCredentials: true,
	}).Handler(securityHeaders(handler))
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true)
	// ReadTimeout は /upload の 100 MiB 動画の受信を途中で切るため設定しない。
	return &http.Server{
		Protocols:         protocols,
		Addr:              addr,
		Handler:           requestLog(corsHandler),
		ReadHeaderTimeout: 5 * time.Second,
	}
}

func adminAuth(access *cfaccess.Verifier, adminKey string) (loginAccess rpc.AccessVerifier, effectiveAdminKey string) {
	if access == nil {
		// access をそのまま返すと、nil ポインタを持つ非 nil のインターフェースになり、Login が検証を試みて落ちる。
		return nil, adminKey
	}
	return access, ""
}

func envOrDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-XSS-Protection", "0")
		if r.TLS != nil {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		next.ServeHTTP(w, r)
	})
}
