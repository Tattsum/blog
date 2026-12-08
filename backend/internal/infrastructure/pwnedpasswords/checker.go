package pwnedpasswords

import (
	"context"
	"crypto/sha1" //nolint:gosec // Pwned Passwords の range API が SHA-1 を要求する。
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultBaseURL = "https://api.pwnedpasswords.com"
	DefaultTimeout = 5 * time.Second
	userAgent      = "blog-backend"
	prefixLen      = 5
	maxBodyBytes   = 4 << 20
)

type unavailableError struct {
	err error
}

func (e unavailableError) Error() string {
	return "pwnedpasswords: lookup unavailable: " + e.err.Error()
}

func (e unavailableError) Unwrap() error { return e.err }

func (unavailableError) Unavailable() bool { return true }

// *url.Error は要求 URL を文字列に含み、SHA-1 先頭 5 文字がログに残るため原因だけを包む。
func newUnavailableError(err error) unavailableError {
	if urlErr, ok := errors.AsType[*url.Error](err); ok {
		return unavailableError{err: urlErr.Err}
	}
	return unavailableError{err: err}
}

type Checker struct {
	baseURL string
	client  *http.Client
}

func New(baseURL string, client *http.Client) *Checker {
	return &Checker{baseURL: strings.TrimRight(baseURL, "/"), client: client}
}

func NewDefault() *Checker {
	return New(DefaultBaseURL, &http.Client{Timeout: DefaultTimeout})
}

func (c *Checker) IsPwned(ctx context.Context, password string) (bool, error) {
	sum := sha1.Sum([]byte(password)) //nolint:gosec // 同上。
	hash := strings.ToUpper(hex.EncodeToString(sum[:]))
	prefix, suffix := hash[:prefixLen], hash[prefixLen:]

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/range/"+prefix, nil)
	if err != nil {
		return false, newUnavailableError(err)
	}
	req.Header.Set("Add-Padding", "true")
	req.Header.Set("User-Agent", userAgent)
	resp, err := c.client.Do(req)
	if err != nil {
		return false, newUnavailableError(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return false, unavailableError{err: fmt.Errorf("range endpoint returned HTTP %d", resp.StatusCode)}
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes+1))
	if err != nil {
		return false, unavailableError{err: err}
	}
	if len(body) > maxBodyBytes {
		return false, unavailableError{err: errors.New("range response is too large")}
	}
	found := false
	for line := range strings.SplitSeq(strings.TrimSuffix(string(body), "\n"), "\n") {
		lineSuffix, rawCount, _ := strings.Cut(strings.TrimSuffix(line, "\r"), ":")
		count, err := strconv.ParseUint(rawCount, 10, 64)
		if err != nil || len(lineSuffix) != len(suffix) || strings.Trim(lineSuffix, "0123456789abcdefABCDEF") != "" {
			return false, unavailableError{err: errors.New("invalid range response")}
		}
		if count > 0 && strings.EqualFold(lineSuffix, suffix) {
			found = true
		}
	}
	return found, nil
}
