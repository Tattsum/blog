package upload_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"path/filepath"
	"testing"
	"time"

	uploadapp "github.com/Tattsum/blog/backend/internal/application/upload"
	"github.com/Tattsum/blog/backend/internal/domain/repository"
	"github.com/Tattsum/blog/backend/internal/interface/upload"
)

const (
	adminKey       = "admin-secret"
	storedURL      = "https://cdn.example.test/stored"
	multipartLimit = uploadapp.MaxVideoSize + 1<<20
)

var pngBytes = []byte("\x89PNG\r\n\x1a\n" + "tiny png body")

type fakeStorage struct {
	putCalls    int
	gotKey      string
	gotType     string
	gotBody     []byte
	returnedURL string
}

func (f *fakeStorage) Put(_ context.Context, key, contentType string, body io.Reader) (string, error) {
	f.putCalls++
	f.gotKey = key
	f.gotType = contentType
	f.gotBody, _ = io.ReadAll(body)
	return f.returnedURL, nil
}

type fakeSessionStore struct {
	err error
}

func (f fakeSessionStore) Create(context.Context, repository.VerifiedCredentials, time.Time) (string, error) {
	return "", errors.New("not used")
}

func (f fakeSessionStore) Get(context.Context, string) (string, error) {
	return "", f.err
}

func (f fakeSessionStore) ChangePassword(context.Context, repository.VerifiedCredentials, string, string, time.Time) (string, error) {
	return "", errors.New("not used")
}

func (f fakeSessionStore) Delete(context.Context, string) error {
	return errors.New("not used")
}

func multipartBody(t *testing.T, filename, contentType string, payload []byte) (io.Reader, string) {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", `form-data; name="file"; filename="`+filename+`"`)
	h.Set("Content-Type", contentType)
	part, err := w.CreatePart(h)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(payload); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return &buf, w.FormDataContentType()
}

// 巨大なバッファを確保せず、ゼロを io.Pipe に流し続ける。
func streamingZeroBody(filename, contentType string, size int64) (*io.PipeReader, string) {
	pr, pw := io.Pipe()
	w := multipart.NewWriter(pw)
	go func() {
		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition", `form-data; name="file"; filename="`+filename+`"`)
		h.Set("Content-Type", contentType)
		part, err := w.CreatePart(h)
		if err != nil {
			_ = pw.CloseWithError(err)
			return
		}
		chunk := make([]byte, 1<<20)
		for written := int64(0); written < size; written += int64(len(chunk)) {
			if _, err := part.Write(chunk); err != nil {
				return
			}
		}
		_ = w.Close()
		_ = pw.Close()
	}()
	return pr, w.FormDataContentType()
}

func errorMessage(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("error response is not JSON: %v (%q)", err, rec.Body.String())
	}
	return body.Error
}

func TestHandler_RejectsRequestsWithoutStoring(t *testing.T) {
	tests := []struct {
		name         string
		method       string
		header       http.Header
		sessionErr   error
		contentType  string
		filename     string
		oversized    bool
		wantStatus   int
		wantErrorMsg string
	}{
		{
			name:       "POST 以外のメソッドは 405 で拒否する",
			method:     http.MethodGet,
			wantStatus: http.StatusMethodNotAllowed,
		},
		{
			name:         "認証情報がないリクエストは 403 で拒否する",
			method:       http.MethodPost,
			contentType:  "image/png",
			filename:     "a.png",
			wantStatus:   http.StatusForbidden,
			wantErrorMsg: "unauthorized",
		},
		{
			name:         "セッション検証が失敗したら認証を判断できないので 500 で拒否する",
			method:       http.MethodPost,
			header:       http.Header{"Authorization": {"Bearer session-token"}},
			sessionErr:   errors.New("session backend down"),
			contentType:  "image/png",
			filename:     "a.png",
			wantStatus:   http.StatusInternalServerError,
			wantErrorMsg: "authorization unavailable",
		},
		{
			name:         "本文が動画上限とマルチパート余裕分を超えたら 413 で拒否する",
			method:       http.MethodPost,
			header:       http.Header{"X-Admin-Key": {adminKey}},
			contentType:  "video/mp4",
			filename:     "big.mp4",
			oversized:    true,
			wantStatus:   http.StatusRequestEntityTooLarge,
			wantErrorMsg: "upload too large",
		},
		{
			name:        "text/html は許可外の Content-Type として 400 で拒否する",
			method:      http.MethodPost,
			header:      http.Header{"X-Admin-Key": {adminKey}},
			contentType: "text/html",
			filename:    "a.png",
			wantStatus:  http.StatusBadRequest,
		},
		{
			name:        "image/svg+xml は許可外の Content-Type として 400 で拒否する",
			method:      http.MethodPost,
			header:      http.Header{"X-Admin-Key": {adminKey}},
			contentType: "image/svg+xml",
			filename:    "a.png",
			wantStatus:  http.StatusBadRequest,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			storage := &fakeStorage{returnedURL: storedURL}
			handler := upload.NewHandler(storage, adminKey, fakeSessionStore{err: tt.sessionErr})

			var body io.Reader
			var formType string
			var pipe *io.PipeReader
			switch {
			case tt.oversized:
				pipe, formType = streamingZeroBody(tt.filename, tt.contentType, multipartLimit+1<<20)
				body = pipe
			case tt.contentType != "":
				body, formType = multipartBody(t, tt.filename, tt.contentType, pngBytes)
			}
			req := httptest.NewRequestWithContext(t.Context(), tt.method, "/upload", body)
			if formType != "" {
				req.Header.Set("Content-Type", formType)
			}
			maps.Copy(req.Header, tt.header)
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)
			if pipe != nil {
				_ = pipe.Close()
			}

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d (body %q)", rec.Code, tt.wantStatus, rec.Body.String())
			}
			if tt.wantErrorMsg != "" {
				if got := errorMessage(t, rec); got != tt.wantErrorMsg {
					t.Errorf("error = %q, want %q", got, tt.wantErrorMsg)
				}
			}
			if storage.putCalls != 0 {
				t.Errorf("storage.Put called %d times, want 0", storage.putCalls)
			}
		})
	}
}

func TestHandler_StoresAllowedMediaForAdminKey(t *testing.T) {
	storage := &fakeStorage{returnedURL: storedURL}
	handler := upload.NewHandler(storage, adminKey, fakeSessionStore{})
	body, formType := multipartBody(t, "photo.png", "image/png", pngBytes)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/upload", body)
	req.Header.Set("Content-Type", formType)
	req.Header.Set("X-Admin-Key", adminKey)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", rec.Code, rec.Body.String())
	}
	var res struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if res.URL != storedURL {
		t.Errorf("url = %q, want %q", res.URL, storedURL)
	}
	if storage.putCalls != 1 {
		t.Fatalf("storage.Put called %d times, want 1", storage.putCalls)
	}
	if storage.gotType != "image/png" {
		t.Errorf("stored content type = %q, want image/png", storage.gotType)
	}
	if ext := filepath.Ext(storage.gotKey); ext != ".png" {
		t.Errorf("stored key %q extension = %q, want .png", storage.gotKey, ext)
	}
	if !bytes.Equal(storage.gotBody, pngBytes) {
		t.Errorf("stored body differs from uploaded body")
	}
}
