package upload

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"

	"connectrpc.com/connect"
	uploadapp "github.com/Tattsum/blog/backend/internal/application/upload"
	"github.com/Tattsum/blog/backend/internal/interface/rpc"
	"github.com/google/uuid"
)

type Handler struct {
	storage      uploadapp.MediaStorage
	adminKey     string
	sessionStore rpc.SessionStore
}

func NewHandler(storage uploadapp.MediaStorage, adminKey string, sessionStore rpc.SessionStore) *Handler {
	return &Handler{storage: storage, adminKey: adminKey, sessionStore: sessionStore}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if err := rpc.RequireAdminOrSession(r.Context(), h.adminKey, r.Header, h.sessionStore); err != nil {
		if connect.CodeOf(err) == connect.CodePermissionDenied {
			writeJSONError(w, http.StatusForbidden, "unauthorized")
		} else {
			writeJSONError(w, http.StatusInternalServerError, "authorization unavailable")
		}
		return
	}

	const maxMultipartOverhead = 1 << 20
	r.Body = http.MaxBytesReader(w, r.Body, uploadapp.MaxVideoSize+maxMultipartOverhead)
	if err := r.ParseMultipartForm(8 << 20); err != nil { //nolint:gosec // 直前の MaxBytesReader で本文を制限済みだが、G120 は r.Body への制限を認識しない（gosec 自身のテストサンプルに同ケースあり）
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			writeJSONError(w, http.StatusRequestEntityTooLarge, "upload too large")
			return
		}
		writeJSONError(w, http.StatusBadRequest, "invalid multipart form")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "missing or invalid file field")
		return
	}
	defer func() { _ = file.Close() }()

	contentType := header.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	size := max(header.Size, 0)
	if err := uploadapp.ValidateMedia(contentType, size); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	ext := extFromFilename(header.Filename)
	if ext == "" {
		ext = extFromContentType(contentType)
	}
	if ext == "" {
		writeJSONError(w, http.StatusBadRequest, "unsupported file type")
		return
	}
	key := uuid.Must(uuid.NewRandom()).String() + ext

	ctx := r.Context()
	publicURL, err := h.storage.Put(ctx, key, contentType, file)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "upload failed")
		return
	}
	if strings.HasPrefix(publicURL, "/") && r.URL != nil {
		scheme := "https"
		if r.TLS == nil {
			scheme = "http"
		}
		if v := r.Header.Get("X-Forwarded-Proto"); v != "" {
			scheme = v
		}
		publicURL = scheme + "://" + r.Host + publicURL
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	writeJSON(w, uploadResponse{URL: publicURL})
}

type uploadResponse struct {
	URL string `json:"url"`
}

type errorResponse struct {
	Error string `json:"error"`
}

func writeJSONError(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	writeJSON(w, errorResponse{Error: msg})
}

// ヘッダー送出後の書き込み失敗はクライアントへ返せないため、ログに残すだけにする。
func writeJSON(w http.ResponseWriter, body any) {
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Warn("upload response write failed", "err", err)
	}
}

func extFromFilename(filename string) string {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(filename), "."))
	allowed := map[string]string{
		"jpg": ".jpg", "jpeg": ".jpeg", "png": ".png", "gif": ".gif", "webp": ".webp",
		"mp4": ".mp4", "webm": ".webm",
	}
	if e, ok := allowed[ext]; ok {
		return e
	}
	return ""
}

func extFromContentType(contentType string) string {
	contentType = strings.TrimSpace(strings.ToLower(contentType))
	if i := strings.Index(contentType, ";"); i >= 0 {
		contentType = contentType[:i]
	}
	m := map[string]string{
		"image/jpeg": ".jpg", "image/png": ".png", "image/gif": ".gif", "image/webp": ".webp",
		"video/mp4": ".mp4", "video/webm": ".webm",
	}
	if e, ok := m[contentType]; ok {
		return e
	}
	return ""
}
