package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"math/rand"
	"mime/multipart"
	"net/http"
	"os"
	"strconv"
	"time"
)

const (
	APIURL       = "https://api.elevenlabs.io/v1/speech-to-text"
	APIModelsURL = "https://api.elevenlabs.io/v1/models"
)

// Client wraps HTTP interactions with the ElevenLabs API.
type Client struct {
	HTTPClient  *http.Client
	ReadTimeout time.Duration
}

// NewClient creates an API client with the given http.Client.
func NewClient(httpClient *http.Client, readTimeout time.Duration) *Client {
	return &Client{
		HTTPClient:  httpClient,
		ReadTimeout: readTimeout,
	}
}

// Transcribe sends a transcription request. It handles multipart encoding
// and buffered upload (reads entire body into memory before sending).
func (c *Client) Transcribe(ctx context.Context, apiKey string, req *TranscribeRequest) (*TranscribeResponse, error) {
	body, contentType, err := buildMultipartBody(req)
	if err != nil {
		return nil, fmt.Errorf("build multipart body: %w", err)
	}

	url := APIURL
	if apiKey == "" {
		url += "?allow_unauthenticated=1"
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	httpReq.Header.Set("Content-Type", contentType)
	httpReq.Header.Set("Content-Length", strconv.Itoa(len(body)))
	if apiKey != "" {
		httpReq.Header.Set("xi-api-key", apiKey)
	}

	if !req.EnableLogging {
		q := httpReq.URL.Query()
		q.Set("enable_logging", "false")
		httpReq.URL.RawQuery = q.Encode()
	}

	resp, err := c.HTTPClient.Do(httpReq)
	if err != nil {
		return nil, ClassifyNetworkError(err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, ClassifyNetworkError(err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, ClassifyHTTPError(resp.StatusCode, string(respBody))
	}

	var result TranscribeResponse
	if err := json.Unmarshal(respBody, &result); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}
	return &result, nil
}

// VerifyKey checks if an API key is valid by calling the models endpoint.
func (c *Client) VerifyKey(ctx context.Context, apiKey string) (bool, error) {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, APIModelsURL, nil)
	if err != nil {
		return false, err
	}
	httpReq.Header.Set("xi-api-key", apiKey)

	resp, err := c.HTTPClient.Do(httpReq)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)

	return resp.StatusCode == http.StatusOK, nil
}

// buildMultipartBody constructs the entire multipart form body in memory.
// This is critical for proxy compatibility — no chunked transfer encoding.
func buildMultipartBody(req *TranscribeRequest) ([]byte, string, error) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)

	// model_id (required)
	if err := w.WriteField("model_id", req.ModelID); err != nil {
		return nil, "", err
	}

	// File or source_url (exactly one)
	if req.SourceURL != "" {
		if err := w.WriteField("source_url", req.SourceURL); err != nil {
			return nil, "", err
		}
	} else if req.FilePath != "" {
		f, err := os.Open(req.FilePath)
		if err != nil {
			return nil, "", fmt.Errorf("open file: %w", err)
		}
		defer f.Close()

		fw, err := w.CreateFormFile("file", f.Name())
		if err != nil {
			return nil, "", err
		}
		if _, err := io.Copy(fw, f); err != nil {
			return nil, "", fmt.Errorf("copy file data: %w", err)
		}
	}

	// Optional fields
	if req.LanguageCode != "" {
		w.WriteField("language_code", req.LanguageCode)
	}
	if req.Diarize {
		w.WriteField("diarize", "true")
		if req.NumSpeakers > 0 {
			w.WriteField("num_speakers", strconv.Itoa(req.NumSpeakers))
		}
	}
	// Always send this explicitly: the API default is true, so omitting it
	// when false would leave audio-event tagging enabled.
	w.WriteField("tag_audio_events", strconv.FormatBool(req.TagAudioEvents))
	if req.TimestampsGranularity != "" {
		w.WriteField("timestamps_granularity", req.TimestampsGranularity)
	}
	if req.NoVerbatim {
		w.WriteField("no_verbatim", "true")
	}
	if req.Temperature > 0 {
		w.WriteField("temperature", strconv.FormatFloat(req.Temperature, 'f', 2, 64))
	}

	if err := w.Close(); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), w.FormDataContentType(), nil
}

// RetryConfig holds retry behavior parameters.
type RetryConfig struct {
	MaxRetries int
	BaseDelay  time.Duration
}

// TranscribeWithRetry wraps Transcribe with exponential backoff + jitter.
// It calls onKeyError when a key-related error occurs (quota/invalid).
// Returns the result, the number of attempts made, and any final error.
func (c *Client) TranscribeWithRetry(
	ctx context.Context,
	apiKey string,
	req *TranscribeRequest,
	rc RetryConfig,
	onKeyError func(kind ErrorKind) (newKey string, ok bool),
) (*TranscribeResponse, int, error) {
	currentKey := apiKey
	attempts := 0

	for attempt := 0; attempt <= rc.MaxRetries; attempt++ {
		attempts++

		resp, err := c.Transcribe(ctx, currentKey, req)
		if err == nil {
			return resp, attempts, nil
		}

		apiErr, ok := err.(*APIError)
		if !ok {
			return nil, attempts, err // non-API error, don't retry
		}

		switch apiErr.Kind {
		case ErrRetryable:
			// exponential backoff with jitter
			delay := time.Duration(float64(rc.BaseDelay) * math.Pow(2, float64(attempt)))
			jitter := time.Duration(rand.Int63n(int64(rc.BaseDelay)))
			delay += jitter

			select {
			case <-ctx.Done():
				return nil, attempts, ctx.Err()
			case <-time.After(delay):
				continue
			}

		case ErrKeyQuota, ErrKeyInvalid:
			if onKeyError != nil {
				newKey, switched := onKeyError(apiErr.Kind)
				if switched {
					currentKey = newKey
					attempt = -1 // reset retry counter for new key
					continue
				}
			}
			return nil, attempts, apiErr // no more keys

		case ErrBadRequest:
			return nil, attempts, apiErr // don't retry bad params

		default:
			return nil, attempts, apiErr
		}
	}

	return nil, attempts, fmt.Errorf("max retries (%d) exceeded", rc.MaxRetries)
}
