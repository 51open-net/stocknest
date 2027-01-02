package provider

import (
	"context"
	"crypto"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/51open-net/stocknest/internal/logging"
	"github.com/51open-net/stocknest/internal/module/market"
	"github.com/51open-net/stocknest/internal/module/market/model"
)

// Futu fetches minute bars from the official Futu OpenAPI history-kline endpoint.
type Futu struct {
	client *http.Client
	apiKey string
	signer crypto.Signer
	keyErr error
	now    func() time.Time
	base
	warned sync.Once
}

// NewFutu creates a Futu minute-bar provider.
func NewFutu(client *http.Client, logger *slog.Logger, apiKey, privateKey string) *Futu {
	signer, err := parseFutuPrivateKey(privateKey)
	return &Futu{
		client: clientOrDefault(client), apiKey: strings.TrimSpace(apiKey), signer: signer, keyErr: err,
		now: time.Now, base: base{logger: providerLogger(logger, "futu"), name: "futu"},
	}
}

// warnCredentials records the missing credentials once, because the source is
// skipped for every stock until an operator configures it.
func (p *Futu) warnCredentials(ctx context.Context) {
	p.warned.Do(func() {
		reason := p.keyErr
		if reason == nil {
			reason = errors.New("the provider has no API key")
		}
		logging.Warn(ctx, p.log(ctx), "futu source skipped", reason, "provider", p.name, "stage", "credentials")
	})
}

func (p *Futu) Name() string { return "futu" }

var _ Provider = (*Futu)(nil)

type futuKLine struct {
	Time      string          `json:"time"`
	TimeKey   json.RawMessage `json:"time_key"`
	Timestamp json.RawMessage `json:"timestamp"`
	Open      json.RawMessage `json:"open"`
	High      json.RawMessage `json:"high"`
	Low       json.RawMessage `json:"low"`
	Close     json.RawMessage `json:"close"`
	Volume    json.RawMessage `json:"volume"`
}

type futuResponse struct {
	Code    *int `json:"code"`
	RetCode *int `json:"ret_code"`
	Data    struct {
		KLineList       []futuKLine `json:"kline_list"`
		Klines          []futuKLine `json:"klines"`
		VolumePrecision int         `json:"volume_precision"`
	} `json:"data"`
}

func (p *Futu) FetchMinutes(ctx context.Context, stock *model.Stock, start, end time.Time, days int) ([]model.MinuteKLine, error) {
	if stock == nil {
		return nil, market.ErrSymbol
	}
	symbol := stock.Symbol
	if p.apiKey == "" || p.signer == nil || p.keyErr != nil {
		p.warnCredentials(ctx)
		return nil, market.ErrUnavailable
	}
	_, zone, _, ok := futuMarket(symbol)
	if !ok {
		return nil, p.skip(symbol, fmt.Errorf("the symbol is not listed by a supported market"))
	}
	if end.IsZero() {
		end = time.Now()
	}
	if start.IsZero() {
		if days < 1 {
			days = 1
		}
		start = end.Add(-time.Duration(days) * 24 * time.Hour)
	}
	if !start.Before(end) {
		return nil, market.ErrRange
	}

	query := url.Values{}
	query.Set("ktype", "1")
	query.Set("start", start.In(zone).Format(time.RFC3339))
	query.Set("end", end.Add(time.Minute).In(zone).Format(time.RFC3339))
	query.Set("autype", "0")
	query.Set("extended_time", "0")
	endpoint := "https://webapi.futunn.com/api/v1.0/quote/" + url.PathEscape(stock.Symbol) + "/history-kline?" + query.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, p.failure(ctx, symbol, "request", fmt.Errorf("create request: %w", err))
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "StockNest/1.0")
	if err := p.signRequest(req); err != nil {
		return nil, p.failure(ctx, symbol, "request", fmt.Errorf("sign request: %w", err))
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, p.failure(ctx, symbol, "request", fmt.Errorf("request minute data: %w", err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, p.failure(ctx, symbol, "response", fmt.Errorf("minute HTTP status %d", resp.StatusCode))
	}
	var payload futuResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&payload); err != nil {
		return nil, p.failure(ctx, symbol, "decode", fmt.Errorf("decode response: %w", err))
	}
	if !futuSuccess(payload) {
		return nil, p.failure(ctx, symbol, "response", fmt.Errorf("the provider returned code %d", futuCode(payload)))
	}
	lines := payload.Data.KLineList
	if len(lines) == 0 {
		lines = payload.Data.Klines
	}
	if len(lines) == 0 {
		return nil, p.skip(symbol, fmt.Errorf("the response held no minute"))
	}
	return p.parseMinutes(ctx, symbol, stock.ID, lines, payload.Data.VolumePrecision, zone, start, end)
}

// futuCode returns the code the provider reported.
func futuCode(payload futuResponse) int {
	if payload.RetCode != nil {
		return *payload.RetCode
	}
	if payload.Code != nil {
		return *payload.Code
	}
	return -1
}

func parseFutuPrivateKey(value string) (crypto.Signer, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, errors.New("futu private key is empty")
	}
	block, _ := pem.Decode([]byte(value))
	if block == nil {
		return nil, errors.New("futu private key is not PEM encoded")
	}
	if key, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		switch key := key.(type) {
		case ed25519.PrivateKey:
			return key, nil
		case *rsa.PrivateKey:
			return key, nil
		}
	}
	if key, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return key, nil
	}
	return nil, errors.New("unsupported futu private key")
}

func (p *Futu) signRequest(req *http.Request) error {
	timestamp := p.now().UnixMilli()
	nonceBytes := make([]byte, 16)
	if _, err := rand.Read(nonceBytes); err != nil {
		return err
	}
	nonce := hex.EncodeToString(nonceBytes)
	message := fmt.Sprintf("%d\n%s\n%s\n%s\n", timestamp, req.Method, req.URL.Path, req.URL.RawQuery)
	signature, err := signFutuMessage(p.signer, []byte(message))
	if err != nil {
		return err
	}
	req.Header.Set("X-Api-Key", p.apiKey)
	req.Header.Set("X-Timestamp", strconv.FormatInt(timestamp, 10))
	req.Header.Set("X-Nonce", nonce)
	req.Header.Set("Authorization", base64.StdEncoding.EncodeToString(signature))
	return nil
}

func signFutuMessage(signer crypto.Signer, message []byte) ([]byte, error) {
	switch key := signer.(type) {
	case ed25519.PrivateKey:
		return key.Sign(rand.Reader, message, crypto.Hash(0))
	case *rsa.PrivateKey:
		digest := sha256.Sum256(message)
		return rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	default:
		return nil, errors.New("unsupported futu signing key")
	}
}

func futuSuccess(payload futuResponse) bool {
	if payload.RetCode != nil {
		return *payload.RetCode == 0
	}
	return payload.Code != nil && *payload.Code == 0
}

func futuMarket(symbol string) (string, *time.Location, string, bool) {
	exchange, code, ok := strings.Cut(symbol, ".")
	if !ok || code == "" {
		return "", nil, "", false
	}
	switch exchange {
	case "US":
		return "us", model.ExchangeZone("USD"), code, true
	case "HK":
		return "hk", model.ExchangeZone("CNY"), code, true
	case "SH":
		return "sh", model.ExchangeZone("CNY"), code, true
	case "SZ":
		return "sz", model.ExchangeZone("CNY"), code, true
	default:
		return "", nil, "", false
	}
}

func (p *Futu) parseMinutes(ctx context.Context, symbol string, stockID int64, lines []futuKLine, volumePrecision int, zone *time.Location, start, end time.Time) ([]model.MinuteKLine, error) {
	var rows []model.MinuteKLine
	var previous time.Time
	for _, line := range lines {
		at, err := futuTime(line.Time, firstRaw(line.TimeKey, line.Timestamp), zone)
		if err != nil {
			return nil, p.failure(ctx, symbol, "parse", fmt.Errorf("the line held an invalid time: %w", err))
		}
		if at.Before(start) || at.After(end) {
			continue
		}
		if !previous.IsZero() && !previous.Before(at) {
			return nil, p.failure(ctx, symbol, "parse", fmt.Errorf("the lines were not in time order at %s", at.Format(time.RFC3339)))
		}
		open, ok := futuDecimal(line.Open)
		if !ok {
			return nil, p.failure(ctx, symbol, "parse", fmt.Errorf("the line held an invalid open price"))
		}
		high, ok := futuDecimal(line.High)
		if !ok {
			return nil, p.failure(ctx, symbol, "parse", fmt.Errorf("the line held an invalid high price"))
		}
		low, ok := futuDecimal(line.Low)
		if !ok {
			return nil, p.failure(ctx, symbol, "parse", fmt.Errorf("the line held an invalid low price"))
		}
		close, ok := futuDecimal(line.Close)
		if !ok {
			return nil, p.failure(ctx, symbol, "parse", fmt.Errorf("the line held an invalid close price"))
		}
		if strings.Trim(close, "0.") == "" {
			return nil, p.failure(ctx, symbol, "parse", fmt.Errorf("the line held no close price"))
		}
		volume, ok := futuVolume(line.Volume, volumePrecision)
		if !ok {
			return nil, p.failure(ctx, symbol, "parse", fmt.Errorf("the line held an invalid volume"))
		}
		rows = append(rows, model.MinuteKLine{
			StockID: stockID, OpenTime: at.UTC(), Source: "futu", Close: close, Volume: volume,
			Open: &open, High: &high, Low: &low,
		})
		previous = at
	}
	if len(rows) == 0 {
		return nil, p.skip(symbol, fmt.Errorf("the response held no minute in the requested range"))
	}
	return rows, nil
}

func futuTime(value string, timestamp json.RawMessage, zone *time.Location) (time.Time, error) {
	if len(timestamp) > 0 && string(timestamp) != "null" {
		seconds, err := strconv.ParseInt(strings.Trim(string(timestamp), `" `), 10, 64)
		if err != nil {
			return time.Time{}, err
		}
		if seconds > 1e11 || seconds < -1e11 {
			seconds /= 1000
		}
		return time.Unix(seconds, 0).UTC(), nil
	}
	for _, layout := range []string{time.RFC3339, time.DateTime, "2006-01-02 15:04"} {
		if at, err := time.ParseInLocation(layout, value, zone); err == nil {
			return at, nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid futu timestamp %q", value)
}

func firstRaw(primary, fallback json.RawMessage) json.RawMessage {
	if len(primary) > 0 && string(primary) != "null" {
		return primary
	}
	return fallback
}

func futuDecimal(raw json.RawMessage) (string, bool) {
	value := strings.TrimSpace(string(raw))
	if value == "" || value == "null" {
		return "", false
	}
	if strings.HasPrefix(value, `"`) {
		if err := json.Unmarshal(raw, &value); err != nil {
			return "", false
		}
	}
	if !decimalPattern.MatchString(value) {
		return "", false
	}
	return value, true
}

func futuVolume(raw json.RawMessage, precision int) (int64, bool) {
	value := strings.Trim(strings.TrimSpace(string(raw)), `"`)
	if value == "" || value == "null" {
		return 0, false
	}
	volume, err := strconv.ParseInt(value, 10, 64)
	if err == nil && volume >= 0 {
		if precision <= 0 {
			return volume, true
		}
		divisor := int64(1)
		for i := 0; i < precision; i++ {
			if divisor > 1_000_000_000_000_000_000/10 {
				return 0, false
			}
			divisor *= 10
		}
		if volume%divisor != 0 {
			return 0, false
		}
		return volume / divisor, true
	}
	number, err := strconv.ParseFloat(value, 64)
	if err != nil || number < 0 || number != float64(int64(number)) {
		return 0, false
	}
	if precision > 0 {
		for i := 0; i < precision; i++ {
			number /= 10
		}
	}
	return int64(number), true
}
