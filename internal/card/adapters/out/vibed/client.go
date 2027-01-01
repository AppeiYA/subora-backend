package vibed

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	cardout "github.com/AppeiYA/subora-backend/internal/card/ports/out"
	customerrors "github.com/AppeiYA/subora-backend/internal/shared/infrastructure/errors"
)

const maxResponseBytes = 4 << 20

// Client talks to the Vibed Cards API from the server only. It never logs the
// API key, card details, verification codes or raw provider errors.
type Client struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
}

func NewClient(baseURL, apiKey string, timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return &Client{
		baseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		apiKey:  apiKey,
		httpClient: &http.Client{
			Timeout: timeout,
		},
	}
}

var _ cardout.CardProvider = (*Client)(nil)
var _ cardout.SandboxSimulator = (*Client)(nil)

func (c *Client) do(
	ctx context.Context,
	method, path string,
	body any,
	idempotencyKey string,
	out any,
) error {
	var reader io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			return cardout.ErrProviderUnavailable
		}
		reader = bytes.NewReader(payload)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return cardout.ErrProviderUnavailable
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if method == http.MethodPost {
		if idempotencyKey == "" {
			return customerrors.NewInternalServerError("card provider request needs an idempotency key")
		}
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		if ctx.Err() != nil && errors.Is(ctx.Err(), context.Canceled) {
			return ctx.Err()
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return cardout.ErrProviderTimeout
		}
		var netErr net.Error
		if errors.As(err, &netErr) && netErr.Timeout() {
			return cardout.ErrProviderTimeout
		}
		return cardout.ErrProviderUnavailable
	}
	defer resp.Body.Close()

	payload, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return cardout.ErrProviderTimeout
		}
		var netErr net.Error
		if errors.As(err, &netErr) && netErr.Timeout() {
			return cardout.ErrProviderTimeout
		}
		return cardout.ErrProviderUnavailable
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return mapProviderError(resp.StatusCode, resp.Header, payload)
	}

	if out != nil && len(payload) > 0 {
		if err := json.Unmarshal(payload, out); err != nil {
			return cardout.ErrProviderUnavailable
		}
	}
	return nil
}

type rawErrorEnvelope struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func mapProviderError(status int, header http.Header, payload []byte) error {
	var raw rawErrorEnvelope
	_ = json.Unmarshal(payload, &raw)
	code := strings.ToUpper(strings.TrimSpace(raw.Error.Code))
	retryAfter := parseRetryAfter(header.Get("Retry-After"))

	switch status {
	case http.StatusBadRequest:
		if code == "BAD_AMOUNT" {
			return customerrors.NewBadRequestError("amount is below the card minimum")
		}
		return customerrors.NewBadRequestError("invalid card request")
	case http.StatusPaymentRequired:
		return cardout.ErrProviderInsufficientBalance
	case http.StatusNotFound:
		switch code {
		case "PAYMENT_NOT_FOUND":
			return customerrors.NewNotFoundError("payment not found")
		case "CARD_NOT_FOUND", "":
			return cardout.ErrProviderCardNotFound
		default:
			// Vibed uses code NOT_FOUND for an unknown endpoint path (for
			// example VIBED_BASE_URL missing /api/v1). Treat that as provider
			// unavailability, never as proof that the card itself is gone.
			return cardout.ErrProviderUnavailable
		}
	case http.StatusConflict:
		switch code {
		case "CARD_NOT_ACTIVE":
			return cardout.ErrProviderCardNotActive
		case "CARD_NOT_READY":
			return cardout.ErrProviderCardNotReady
		default:
			return cardout.ErrProviderConflict
		}
	case http.StatusTooManyRequests:
		if retryAfter > 0 {
			return customerrors.NewRetryAfterError("card provider rate limit reached", http.StatusTooManyRequests, retryAfter)
		}
		return cardout.ErrProviderRateLimited
	case http.StatusServiceUnavailable:
		if retryAfter > 0 {
			return customerrors.NewRetryAfterError("card provider is busy, try again later", http.StatusServiceUnavailable, retryAfter)
		}
		return cardout.ErrProviderBusy
	default:
		return cardout.ErrProviderUnavailable
	}
}

func parseRetryAfter(value string) int {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	seconds, err := strconv.Atoi(value)
	if err != nil || seconds <= 0 {
		return 0
	}
	return seconds
}
