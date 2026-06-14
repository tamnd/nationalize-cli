package nationalize_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/tamnd/nationalize-cli/nationalize"
)

func newTestClient(t *testing.T, handler http.HandlerFunc) *nationalize.Client {
	t.Helper()
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)
	cfg := nationalize.DefaultConfig()
	cfg.BaseURL = ts.URL
	cfg.Rate = 0
	return nationalize.NewClient(cfg)
}

func TestPredict_basic(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("name") != "Michael" {
			t.Errorf("expected name=Michael, got %q", r.URL.Query().Get("name"))
		}
		_, _ = w.Write([]byte(`{"count":2540137,"name":"Michael","country":[{"country_id":"US","probability":0.271268},{"country_id":"DE","probability":0.100369}]}`))
	})
	p, err := c.Predict(context.Background(), "Michael")
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "Michael" {
		t.Errorf("Name = %q, want %q", p.Name, "Michael")
	}
	if p.Count != 2540137 {
		t.Errorf("Count = %d, want 2540137", p.Count)
	}
	if len(p.Country) != 2 {
		t.Fatalf("len(Country) = %d, want 2", len(p.Country))
	}
	if p.Country[0].CountryID != "US" {
		t.Errorf("Country[0].CountryID = %q, want US", p.Country[0].CountryID)
	}
}

func TestPredict_topCountry(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"count":1000,"name":"test","country":[{"country_id":"GB","probability":0.5},{"country_id":"US","probability":0.3},{"country_id":"AU","probability":0.2}]}`))
	})
	p, err := c.Predict(context.Background(), "test")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Country) == 0 {
		t.Fatal("expected at least one country")
	}
	// The first country should have the highest probability.
	top := p.Country[0].Probability
	for _, c := range p.Country[1:] {
		if c.Probability > top {
			t.Errorf("country %q probability %f > top %f: result not sorted", c.CountryID, c.Probability, top)
		}
	}
}

func TestBatch_multiple(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		names := r.Form["name[]"]
		if len(names) != 2 {
			t.Errorf("expected 2 names in batch, got %d: %v", len(names), names)
		}
		_, _ = w.Write([]byte(`[{"count":50000,"name":"alice","country":[{"country_id":"GB","probability":0.42}]},{"count":40000,"name":"bob","country":[{"country_id":"US","probability":0.38}]}]`))
	})
	ps, err := c.Batch(context.Background(), []string{"alice", "bob"})
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) != 2 {
		t.Fatalf("got %d predictions, want 2", len(ps))
	}
	if ps[0].Name != "alice" {
		t.Errorf("ps[0].Name = %q, want alice", ps[0].Name)
	}
	if ps[1].Name != "bob" {
		t.Errorf("ps[1].Name = %q, want bob", ps[1].Name)
	}
}

func TestPredict_retry503(t *testing.T) {
	var hits int
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(`{"count":100,"name":"retry","country":[{"country_id":"FR","probability":0.6}]}`))
	}))
	defer ts.Close()

	cfg := nationalize.DefaultConfig()
	cfg.BaseURL = ts.URL
	cfg.Rate = 0
	cfg.Retries = 5
	c := nationalize.NewClient(cfg)

	start := time.Now()
	p, err := c.Predict(context.Background(), "retry")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Country) == 0 || p.Country[0].CountryID != "FR" {
		t.Errorf("unexpected result: %+v", p)
	}
	if hits != 3 {
		t.Errorf("server hits = %d, want 3", hits)
	}
	if time.Since(start) < 500*time.Millisecond {
		t.Error("retries did not back off")
	}
}

func TestPredict_http404(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	_, err := c.Predict(context.Background(), "nobody")
	if err == nil {
		t.Fatal("expected error on 404, got nil")
	}
}

func TestPredict_userAgent(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("request carried no User-Agent header")
		}
		_, _ = w.Write([]byte(`{"count":1,"name":"test","country":[]}`))
	})
	_, err := c.Predict(context.Background(), "test")
	if err != nil {
		t.Fatal(err)
	}
}

func TestBatch_empty(t *testing.T) {
	called := false
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		called = true
		_, _ = w.Write([]byte(`[]`))
	})
	ps, err := c.Batch(context.Background(), []string{})
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) != 0 {
		t.Errorf("expected 0 predictions, got %d", len(ps))
	}
	if called {
		t.Error("expected no network call for empty batch")
	}
}
