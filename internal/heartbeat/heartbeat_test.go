package heartbeat

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPinger(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = append(got, r.Method+" "+r.URL.Path+" "+string(b))
		if strings.HasSuffix(r.URL.Path, "/broken") {
			w.WriteHeader(500)
		}
	}))
	defer srv.Close()
	ctx := context.Background()

	p := New(srv.URL + "/ping/abc/")
	if err := p.Success(ctx); err != nil {
		t.Fatal(err)
	}
	if err := p.Failure(ctx, strings.Repeat("e", 20_000)); err != nil {
		t.Fatal(err)
	}
	if got[0] != "GET /ping/abc " {
		t.Errorf("success ping = %q", got[0])
	}
	if !strings.HasPrefix(got[1], "POST /ping/abc/fail eee") || len(got[1]) > 10_100 {
		t.Errorf("failure ping = %.40q (len %d)", got[1], len(got[1]))
	}

	if err := New(srv.URL + "/broken").Success(ctx); err == nil {
		t.Error("HTTP 500 should be an error")
	}
	if err := New("http://127.0.0.1:1").Success(ctx); err == nil {
		t.Error("unreachable monitor should be an error")
	}
	if err := New("://bad").Success(ctx); err == nil {
		t.Error("bad URL should be an error")
	}
}

func TestDisabled(t *testing.T) {
	var p *Pinger
	if p.Success(context.Background()) != nil || p.Failure(context.Background(), "x") != nil {
		t.Error("nil pinger is a no-op")
	}
	if New("").Success(context.Background()) != nil || New("").Failure(context.Background(), "x") != nil {
		t.Error("empty URL is a no-op")
	}
}
