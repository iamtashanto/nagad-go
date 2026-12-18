// Package nagad communicates with a merchant-operated payment bridge.
package nagad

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
	"regexp"
	"strings"
	"time"
)

type Client struct {
	baseURL string
	token   string
	http    *http.Client
}

type Checkout struct {
	PaymentID   string `json:"paymentId"`
	OrderID     string `json:"orderId"`
	RedirectURL string `json:"redirectUrl"`
}

type Payment struct {
	PaymentID     string  `json:"paymentId"`
	OrderID       string  `json:"orderId"`
	Amount        string  `json:"amount"`
	Currency      string  `json:"currency"`
	Paid          bool    `json:"paid"`
	Status        string  `json:"status"`
	TransactionID *string `json:"transactionId"`
}

type BridgeError struct {
	Status int
	Code   string
}

func (e *BridgeError) Error() string {
	return fmt.Sprintf("payment bridge HTTP %d (%s)", e.Status, e.Code)
}

var tokenPattern = regexp.MustCompile(`^[!-~]{32,256}$`)
var codePattern = regexp.MustCompile(`^[a-z_]{1,64}$`)

// New makes a client with the supplied transport options. The client always refuses redirects.
// A nil HTTP client uses a 30-second timeout.
func New(baseURL, token string, client *http.Client) (*Client, error) {
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return nil, errors.New("invalid bridge URL")
	}
	hostname := parsed.Hostname()
	local := parsed.Scheme == "http" && (hostname == "localhost" || hostname == "127.0.0.1" || hostname == "::1")
	if (parsed.Scheme != "https" && !local) || hostname == "" || parsed.User != nil ||
		parsed.ForceQuery || parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, errors.New("expected an HTTPS bridge URL or an HTTP loopback URL")
	}
	if !tokenPattern.MatchString(token) {
		return nil, errors.New("invalid bridge token")
	}
	options := http.Client{Timeout: 30 * time.Second}
	if client != nil {
		options = *client
	}
	options.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Client{strings.TrimRight(parsed.String(), "/"), token, &options}, nil
}

func FromEnv(client *http.Client) (*Client, error) {
	return New(os.Getenv("NAGAD_BRIDGE_URL"), os.Getenv("NAGAD_BRIDGE_TOKEN"), client)
}

func (c *Client) Create(ctx context.Context, orderID, amount string, options map[string]any) (Checkout, error) {
	var checkout Checkout
	err := c.post(ctx, "create", map[string]any{"orderId": orderID, "amount": amount, "options": options}, &checkout)
	if err == nil && (checkout.PaymentID == "" || checkout.OrderID != orderID || checkout.RedirectURL == "") {
		err = errors.New("invalid checkout response")
	}
	return checkout, err
}

func (c *Client) Verify(ctx context.Context, paymentID string) (Payment, error) {
	return c.payment(ctx, "verify", paymentID)
}

func (c *Client) Reconcile(ctx context.Context, paymentID string) (Payment, error) {
	return c.payment(ctx, "reconcile", paymentID)
}

func (c *Client) payment(ctx context.Context, action, paymentID string) (Payment, error) {
	var payment Payment
	err := c.post(ctx, action, map[string]string{"paymentId": paymentID}, &payment)
	if err == nil && (payment.PaymentID == "" || payment.PaymentID != paymentID ||
		payment.OrderID == "" || payment.Amount == "" || payment.Currency != "BDT" || payment.Status == "") {
		err = errors.New("invalid payment response")
	}
	if err != nil {
		return Payment{}, err
	}
	return payment, nil
}

func (c *Client) post(ctx context.Context, action string, payload, output any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/v1/payments/"+action, bytes.NewReader(data))
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+c.token)
	request.Header.Set("Content-Type", "application/json")
	response, err := c.http.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 65537))
	if err != nil {
		return err
	}
	if len(body) > 65536 {
		return errors.New("payment bridge response exceeds limit")
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		var payload struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(body, &payload) != nil || !codePattern.MatchString(payload.Error) {
			payload.Error = "http_error"
		}
		return &BridgeError{response.StatusCode, payload.Error}
	}
	return json.Unmarshal(body, output)
}
