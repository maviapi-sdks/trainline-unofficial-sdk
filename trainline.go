// Package trainline is an unofficial Trainline API client.
//
// Train ticket fares and departure times between any two stations on Trainline
// (thetrainline.com).
//
// Not affiliated with Trainline. Endpoint reference: https://maviapi.com/apis/thetrainline
package trainline

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	Version = "0.1.0"
	// DemoKey is the shared demo key a client uses when it is given no key.
	DemoKey = "mvk_test_playground_5f3c1a8d"
)

// Params are an endpoint's parameters by name. Those named in the endpoint's
// path go there, the rest in the query string.
type Params map[string]any

// Error is an error status answered by the API.
type Error struct {
	Status  int
	Code    string
	Message string
}

func (e *Error) Error() string { return fmt.Sprintf("%d %s: %s", e.Status, e.Code, e.Message) }

// Client calls the Trainline API. Its fields may be changed after New.
type Client struct {
	APIKey     string
	BaseURL    string
	HTTPClient *http.Client
}

// New returns a client. With an empty apiKey it uses the MAVIAPI_API_KEY
// environment variable, then the shared demo key.
func New(apiKey string) *Client {
	if apiKey == "" {
		apiKey = os.Getenv("MAVIAPI_API_KEY")
	}
	if apiKey == "" {
		apiKey = DemoKey
	}
	root := os.Getenv("MAVIAPI_BASE_URL")
	if root == "" {
		root = "https://api.maviapi.com"
	}
	return &Client{
		APIKey:     apiKey,
		BaseURL:    strings.TrimRight(root, "/") + "/v1/sites/thetrainline",
		HTTPClient: &http.Client{Timeout: 120 * time.Second},
	}
}

// Fares: The fare window between two places: the cheapest single (one-way) fare per day, with
// the cheapest day and price.
//
// days is in date order, each day with the departure times of the cheapest trains.
// Days Trainline holds no fare data for may be missing or come back with date and
// cheapest_price null.
//
// Each successful request uses 5 credits.
//
// An answer is kept up to 6 hours and given again to the same request; `age` (or the
// `Age` header) says how old it is. Send `max_age` in seconds for a younger one, or
// `max_age=0` to read the site now.
//
// Parameters:
//
//   - from (string): origin, a place or station name (best match is used, as in
//     /locations) or a Trainline urn code
//   - to (string): destination, a place or station name or a Trainline urn code
//   - date (string): first day of the window, YYYY-MM-DD (UTC); defaults to today
//   - days (integer): number of days to price starting at `date`, 1-14
//   - currency (string): currency of the fares (GBP, EUR, USD, CHF, DKK, SEK or NOK).
//     One of: GBP, EUR, USD, CHF, DKK, SEK, NOK
//   - limit (integer): Rows in one page, 1 to 200 (default 50)
//   - offset (integer): Rows to skip before the page starts (default 0)
//   - fields (string): Row fields to keep in a list answer, comma separated (at most
//     50). A dot reaches into an object, or into each object of an array (venue.city).
//     A name no row has is a 400 that lists the fields a row has
//   - cursor (string): pagination.next_cursor of the previous page, sent with the same
//     other params: the next page of the same stored copy of the list, so a walk never
//     skips or repeats a row when the cache refreshes or the site reorders. A cursor
//     for other params is 400 invalid_cursor; a copy that is gone is 410
//     cursor_expired (start again without cursor)
//   - max_age (integer): Serve a stored answer only when it was read at most this many
//     seconds ago (0 to 86400); older, the site is read again. Without it a stored
//     answer is served up to the operation's x-maviapi-stored-for seconds old. 0 is
//     refresh=true. Any other value is 400 invalid_max_age
func (c *Client) Fares(ctx context.Context, params Params) (json.RawMessage, error) {
	return c.get(ctx, "/fares", params)
}

// Locations: Trainline stations and places matching a name, best match first, with the urn codes
// that /fares accepts.
//
// Each successful request uses 5 credits.
//
// An answer is kept up to 6 hours and given again to the same request; `age` (or the
// `Age` header) says how old it is. Send `max_age` in seconds for a younger one, or
// `max_age=0` to read the site now.
//
// Parameters:
//
//   - q (string): search term, a station or place name (e.g. "london", "paris nord")
//   - limit (integer): Rows in one page, 1 to 200 (default 50)
//   - offset (integer): Rows to skip before the page starts (default 0)
//   - fields (string): Row fields to keep in a list answer, comma separated (at most
//     50). A dot reaches into an object, or into each object of an array (venue.city).
//     A name no row has is a 400 that lists the fields a row has
//   - cursor (string): pagination.next_cursor of the previous page, sent with the same
//     other params: the next page of the same stored copy of the list, so a walk never
//     skips or repeats a row when the cache refreshes or the site reorders. A cursor
//     for other params is 400 invalid_cursor; a copy that is gone is 410
//     cursor_expired (start again without cursor)
//   - max_age (integer): Serve a stored answer only when it was read at most this many
//     seconds ago (0 to 86400); older, the site is read again. Without it a stored
//     answer is served up to the operation's x-maviapi-stored-for seconds old. 0 is
//     refresh=true. Any other value is 400 invalid_max_age
func (c *Client) Locations(ctx context.Context, params Params) (json.RawMessage, error) {
	return c.get(ctx, "/locations", params)
}

func (c *Client) get(ctx context.Context, path string, params Params, required ...string) (json.RawMessage, error) {
	for _, name := range required {
		if params[name] == nil {
			return nil, fmt.Errorf("missing required parameter: %s", name)
		}
	}
	query := url.Values{}
	for name, value := range params {
		if value == nil {
			continue
		}
		text := fmt.Sprint(value)
		if token := "{" + name + "}"; strings.Contains(path, token) {
			path = strings.ReplaceAll(path, token, url.PathEscape(text))
		} else {
			query.Set(name, text)
		}
	}
	target := c.BaseURL + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "trainline-unofficial-sdk/0.1.0 (go)")
	res, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	if res.StatusCode >= 400 {
		failure := &Error{Status: res.StatusCode, Code: "http_error", Message: string(body)}
		var detail struct{ Error, Message string }
		if json.Unmarshal(body, &detail) == nil && detail.Error != "" {
			failure.Code, failure.Message = detail.Error, detail.Message
		}
		return nil, failure
	}
	return body, nil
}
