package netbox

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

// A dry run makes objects with negative ids; a lookup that filters on one
// cannot find anything, and NetBox would refuse it with HTTP 400.
func TestDryRunLookupOnMadeUpID(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Query().Get("manufacturer_id") == "-1" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"manufacturer_id":["Select a valid choice. -1 is not one of the available choices."]}`))
			return
		}
		_, _ = w.Write([]byte(`{"count":0,"next":null,"results":[]}`))
	}))
	defer srv.Close()

	c := NewClient(Config{URL: srv.URL, Token: "t"}, nil)
	c.DryRun = true
	ctx := context.Background()

	o, err := c.First(ctx, "/api/dcim/device-types/", url.Values{"model": {"X"}, "manufacturer_id": {"-1"}})
	if err != nil || o != nil {
		t.Fatalf("lookup on a made-up id: got %v, %v; want nothing, no error", o, err)
	}
	if calls != 0 {
		t.Fatalf("the lookup on a made-up id reached NetBox (%d calls)", calls)
	}
	if _, err := c.First(ctx, "/api/dcim/device-types/", url.Values{"model": {"X"}, "manufacturer_id": {"4"}}); err != nil || calls != 1 {
		t.Fatalf("a lookup on a real id must reach NetBox: err %v, %d calls", err, calls)
	}

	c.DryRun = false
	if _, err := c.First(ctx, "/api/dcim/device-types/", url.Values{"manufacturer_id": {"-1"}}); err == nil {
		t.Fatal("outside a dry run nothing is skipped: NetBox's answer counts")
	}
}
