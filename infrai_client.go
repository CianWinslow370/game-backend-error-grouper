package gamebackend

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

const baseURL = "https://api.infrai.cc"

type Envelope struct {
	OK       bool            `json:"ok"`
	Data     json.RawMessage `json:"data"`
	Error    *APIErrorBody   `json:"error"`
	Metadata json.RawMessage `json:"metadata"`
}

type APIErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Hint    string `json:"hint"`
}

type APIError struct {
	StatusCode int
	Body       APIErrorBody
}

func (e *APIError) Error() string {
	code := e.Body.Code
	if code == "" {
		code = "INFRAI_ERROR"
	}
	msg := e.Body.Message
	if msg == "" {
		msg = e.Body.Hint
	}
	if msg == "" {
		msg = "request failed"
	}
	return fmt.Sprintf("%s: %s", code, msg)
}

type HTTPDoer interface {
	Do(req *http.Request) (*http.Response, error)
}

type Client struct {
	baseURL    string
	apiKey     string
	httpClient HTTPDoer
}

func NewClientFromEnv() (*Client, error) {
	key := strings.TrimSpace(os.Getenv("INFRAI_API_KEY"))
	if key == "" {
		return nil, errors.New("INFRAI_API_KEY is required")
	}
	return &Client{
		baseURL:    baseURL,
		apiKey:     key,
		httpClient: &http.Client{Timeout: 15 * time.Second},
	}, nil
}

func NewClientForTests(base string, key string, httpClient HTTPDoer) *Client {
	return &Client{baseURL: base, apiKey: key, httpClient: httpClient}
}

type ErrorsClient struct{ client *Client }
type FlagsClient struct{ client *Client }

type Infrai struct {
	Errors ErrorsClient
	Flags  FlagsClient
}

func NewInfrai(c *Client) *Infrai {
	return &Infrai{
		Errors: ErrorsClient{client: c},
		Flags:  FlagsClient{client: c},
	}
}

func (c *Client) doJSON(ctx context.Context, method string, path string, payload any, query url.Values, out any) error {
	var body io.Reader
	if payload != nil {
		buf := &bytes.Buffer{}
		if err := json.NewEncoder(buf).Encode(payload); err != nil {
			return err
		}
		body = buf
	}

	u, err := url.Parse(c.baseURL + path)
	if err != nil {
		return err
	}
	if query != nil {
		u.RawQuery = query.Encode()
	}

	attempts := 0
	for {
		attempts++
		req, err := http.NewRequestWithContext(ctx, method, u.String(), body)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
		req.Header.Set("Content-Type", "application/json")

		resp, err := c.httpClient.Do(req)
		if err != nil {
			return err
		}

		respBytes, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			return readErr
		}

		var env Envelope
		if len(respBytes) > 0 {
			if err := json.Unmarshal(respBytes, &env); err != nil {
				if resp.StatusCode >= 500 {
					return fmt.Errorf("server error: status %d", resp.StatusCode)
				}
				return err
			}
		}

		if !env.OK {
			apiErr := &APIError{StatusCode: resp.StatusCode}
			if env.Error != nil {
				apiErr.Body = *env.Error
			}
			if resp.StatusCode == http.StatusTooManyRequests && attempts < 4 {
				if err := sleepBackoff(ctx, resp.Header.Get("Retry-After"), attempts); err != nil {
					return err
				}
				continue
			}
			return apiErr
		}

		if resp.StatusCode >= 500 {
			return fmt.Errorf("server error: status %d", resp.StatusCode)
		}

		if out != nil && len(env.Data) > 0 {
			if err := json.Unmarshal(env.Data, out); err != nil {
				return err
			}
		}
		return nil
	}
}

func sleepBackoff(ctx context.Context, retryAfter string, attempts int) error {
	wait := time.Duration(1<<uint(attempts-1)) * 100 * time.Millisecond
	if retryAfter != "" {
		if seconds, err := strconv.Atoi(strings.TrimSpace(retryAfter)); err == nil && seconds >= 0 {
			wait = time.Duration(seconds) * time.Second
		}
	}
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

type CaptureRequest struct {
	Title       string                 `json:"title,omitempty"`
	Message     string                 `json:"message,omitempty"`
	Level       string                 `json:"level,omitempty"`
	Fingerprint []string               `json:"fingerprint,omitempty"`
	Exception   string                 `json:"exception,omitempty"`
	Context     map[string]interface{} `json:"context,omitempty"`
}

func (e ErrorsClient) Capture(ctx context.Context, req CaptureRequest) error {
	return e.client.doJSON(ctx, http.MethodPost, "/v1/errors/capture", req, nil, nil)
}

type FlagValueResponse struct {
	DefaultValue bool `json:"default_value"`
}

func (f FlagsClient) GetValue(ctx context.Context, key string) (FlagValueResponse, error) {
	var out FlagValueResponse
	err := f.client.doJSON(ctx, http.MethodGet, "/v1/flags/get_value/"+url.PathEscape(key), nil, nil, &out)
	return out, err
}
