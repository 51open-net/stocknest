package provider

import (
	"crypto"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/51open-net/stocknest/internal/module/market/model"
)

type futuTransport func(*http.Request) (*http.Response, error)

func (fn futuTransport) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

func TestFutuFetchMinutes(t *testing.T) {
	start := time.Date(2025, 7, 7, 13, 30, 0, 0, time.UTC)
	end := start.Add(time.Minute)
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	privateDER, err := x509.MarshalPKCS8PrivateKey(privateKey)
	if err != nil {
		t.Fatal(err)
	}
	privatePEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privateDER})
	provider := NewFutu(nil, nil, "test-api-key", string(privatePEM))
	provider.now = func() time.Time { return start }
	client := &http.Client{Transport: futuTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host != "webapi.futunn.com" || req.URL.Path != "/api/v1.0/quote/US.AAPL/history-kline" {
			t.Fatalf("unexpected URL: %s", req.URL)
		}
		query := req.URL.Query()
		if query.Get("ktype") != "1" || query.Get("start") != "2025-07-07T09:30:00-04:00" || query.Get("end") != "2025-07-07T09:32:00-04:00" || req.Header.Get("X-Api-Key") != "test-api-key" {
			t.Fatalf("unexpected query: %s", req.URL.RawQuery)
		}
		timestamp, err := strconv.ParseInt(req.Header.Get("X-Timestamp"), 10, 64)
		if err != nil || timestamp != start.UnixMilli() || req.Header.Get("X-Nonce") == "" {
			t.Fatalf("unexpected auth headers: timestamp=%q nonce=%q", req.Header.Get("X-Timestamp"), req.Header.Get("X-Nonce"))
		}
		signature, err := base64.StdEncoding.DecodeString(req.Header.Get("Authorization"))
		if err != nil || !ed25519.Verify(publicKey, []byte(req.Header.Get("X-Timestamp")+"\nGET\n"+req.URL.Path+"\n"+req.URL.RawQuery+"\n"), signature) {
			t.Fatal("invalid request signature")
		}
		body := `{"ret_code":0,"data":{"kline_list":[{"time_key":1751895000000,"open":"120","high":121,"low":"119","close":120.5,"volume":"100"},{"time_key":1751895060000,"open":"121","high":"122","low":"120","close":"121.5","volume":200}],"volume_precision":0}}`
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	provider.client = client
	rows, err := provider.FetchMinutes(t.Context(), &model.Stock{ID: 7, Symbol: "US.AAPL"}, start, end, 1)
	if err != nil || len(rows) != 2 {
		t.Fatalf("rows=%+v err=%v", rows, err)
	}
	if rows[0].Source != "futu" || rows[0].Close != "120.5" || rows[0].Open == nil || *rows[0].Open != "120" || rows[0].Volume != 100 {
		t.Fatalf("first row=%+v", rows[0])
	}
	if !rows[1].OpenTime.Equal(start.Add(time.Minute)) || rows[1].Close != "121.5" {
		t.Fatalf("second row=%+v", rows[1])
	}
}

func TestFutuRequiresAPIKeyPrivateKey(t *testing.T) {
	calls := 0
	client := &http.Client{Transport: futuTransport(func(*http.Request) (*http.Response, error) {
		calls++
		return nil, nil
	})}
	_, err := NewFutu(client, nil, "test-api-key", "").FetchMinutes(t.Context(), &model.Stock{Symbol: "US.AAPL"}, time.Now(), time.Now().Add(time.Minute), 1)
	if err == nil || calls != 0 {
		t.Fatalf("err=%v calls=%d", err, calls)
	}
}

func TestSignFutuMessageRSA(t *testing.T) {
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	message := []byte("1782357937000\nGET\n/api/v1.0/quote/trading-days\nmarket=HK\n")
	signature, err := signFutuMessage(privateKey, message)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(message)
	if err := rsa.VerifyPKCS1v15(&privateKey.PublicKey, crypto.SHA256, digest[:], signature); err != nil {
		t.Fatal(err)
	}
}

func TestFutuSkipsUnsupportedExchange(t *testing.T) {
	calls := 0
	client := &http.Client{Transport: futuTransport(func(*http.Request) (*http.Response, error) {
		calls++
		return nil, nil
	})}
	_, err := NewFutu(client, nil, "", "").FetchMinutes(t.Context(), &model.Stock{Symbol: "JP.7203"}, time.Now(), time.Now().Add(time.Minute), 1)
	if err == nil || calls != 0 {
		t.Fatalf("err=%v calls=%d", err, calls)
	}
}
