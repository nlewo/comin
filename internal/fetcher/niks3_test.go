package fetcher

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nlewo/comin/internal/broker"
	"github.com/nlewo/comin/internal/types"
	"github.com/nlewo/comin/pkg/protobuf"
	"github.com/stretchr/testify/assert"
)

const testStorePath = "/nix/store/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa-system"

func TestFetch(t *testing.T) {
	// Create a test server
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(testStorePath + "\n")) // nolint: errcheck
	}))
	defer ts.Close()

	storePath, err := fetch(ts.URL)
	assert.NoError(t, err)
	assert.Equal(t, testStorePath, storePath)
}

func TestFetchInvalidStorePath(t *testing.T) {
	for _, body := range []string{
		"",
		"<html>",
		testStorePath + "\n" + testStorePath,
		testStorePath + "/bin",
		"/nix/store/../../tmp/evil",
		"/nix/store/short-system",
		"/nix/store/" + strings.Repeat("e", 32) + "-system",
		testStorePath + strings.Repeat("\n", maxPinSize),
	} {
		// Create a test server that doesn't return a store path
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/plain")
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(body)) // nolint: errcheck
		}))
		defer ts.Close()

		storePath, err := fetch(ts.URL)
		assert.Error(t, err)
		assert.Empty(t, storePath)
	}
}

func TestFetchServerError(t *testing.T) {
	// Create a test server that returns 500
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer ts.Close()

	storePath, err := fetch(ts.URL)
	assert.Error(t, err)
	assert.Empty(t, storePath)
}

func TestFetchInvalidURL(t *testing.T) {
	storePath, err := fetch("http://invalid-url-that-does-not-exist")
	assert.Error(t, err)
	assert.Empty(t, storePath)
}

func TestNiks3FetcherStart(t *testing.T) {
	// Create a test server
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(testStorePath)) // nolint: errcheck
	}))
	defer ts.Close()

	// Create broker and fetcher
	bk := broker.New()
	bk.Start()
	defer bk.Stop()

	config := types.Niks3Fetcher{
		Remotes: map[string]types.Niks3Remote{
			"test-remote": {URL: ts.URL},
		},
	}

	f := NewNiks3Fetcher(config, bk)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	f.Start(ctx)

	// Subscribe to broker events
	brokerEvents := bk.Subscribe("test")

	// Trigger fetch
	f.TriggerFetch([]string{"test-remote"})

	// Wait for the Fetched event
	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		e := <-brokerEvents
		fetched := e.GetFetched()
		assert.NotNil(c, fetched)
		assert.NotNil(c, fetched.Type)
		niks3Status := fetched.Type.(*protobuf.Event_Fetched_Niks3Status)
		assert.NotNil(c, niks3Status)
		assert.NotNil(c, niks3Status.Niks3Status)
		assert.Len(c, niks3Status.Niks3Status.Remotes, 1)
		assert.Equal(c, "test-remote", niks3Status.Niks3Status.Remotes[0].Name)
		assert.True(c, niks3Status.Niks3Status.Remotes[0].Fetched.GetValue())
		// Verify PinInfo is set
		assert.NotNil(c, niks3Status.Niks3Status.Remotes[0].Pininfo)
		assert.Equal(c, "test-remote", niks3Status.Niks3Status.Remotes[0].Pininfo.Name)
		assert.Equal(c, testStorePath, niks3Status.Niks3Status.Remotes[0].Pininfo.StorePath)
		assert.NotNil(c, niks3Status.Niks3Status.Remotes[0].Pininfo.CreatedAt)
		assert.NotNil(c, niks3Status.Niks3Status.Remotes[0].Pininfo.UpdatedAt)
		// Verify FetchedAt timestamp is set
		assert.NotNil(c, niks3Status.Niks3Status.Remotes[0].FetchedAt)
	}, 5*time.Second, 100*time.Millisecond, "expected Fetched event not received")

	// Verify the fetcher state
	state := f.GetState()
	assert.True(t, state.IsFetching.GetValue() == false)
	niks3Status := state.Status.(*protobuf.Fetcher_Niks3Status)
	assert.NotNil(t, niks3Status)
	assert.Len(t, niks3Status.Niks3Status.Remotes, 1)
	assert.Equal(t, "test-remote", niks3Status.Niks3Status.Remotes[0].Name)
	assert.True(t, niks3Status.Niks3Status.Remotes[0].Fetched.GetValue())
	// Verify PinInfo is set in state
	assert.NotNil(t, niks3Status.Niks3Status.Remotes[0].Pininfo)
	assert.Equal(t, "test-remote", niks3Status.Niks3Status.Remotes[0].Pininfo.Name)
	assert.Equal(t, testStorePath, niks3Status.Niks3Status.Remotes[0].Pininfo.StorePath)
	assert.NotNil(t, niks3Status.Niks3Status.Remotes[0].Pininfo.CreatedAt)
	assert.NotNil(t, niks3Status.Niks3Status.Remotes[0].Pininfo.UpdatedAt)
	// Verify FetchedAt timestamp is set
	assert.NotNil(t, niks3Status.Niks3Status.Remotes[0].FetchedAt)
}

func TestNiks3FetcherPinUpdate(t *testing.T) {
	const otherStorePath = "/nix/store/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb-system"
	var served atomic.Value
	served.Store(testStorePath)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(served.Load().(string))) // nolint: errcheck
	}))
	defer ts.Close()

	bk := broker.New()
	bk.Start()
	defer bk.Stop()
	f := NewNiks3Fetcher(types.Niks3Fetcher{
		Remotes: map[string]types.Niks3Remote{"main": {URL: ts.URL}},
	}, bk)
	f.Start(t.Context())
	events := bk.Subscribe("test")
	fetchRemote := func() *protobuf.Niks3Remote {
		f.TriggerFetch([]string{"main"})
		for {
			select {
			case e := <-events:
				if fetched := e.GetFetched(); fetched != nil {
					return fetched.GetNiks3Status().Remotes[0]
				}
			case <-time.After(5 * time.Second):
				t.Fatal("expected Fetched event not received")
			}
		}
	}

	first := fetchRemote()
	assert.Equal(t, testStorePath, first.Pininfo.StorePath)

	same := fetchRemote()
	assert.Equal(t, first.Pininfo.UpdatedAt.AsTime(), same.Pininfo.UpdatedAt.AsTime())

	served.Store(otherStorePath)
	other := fetchRemote()
	assert.Equal(t, otherStorePath, other.Pininfo.StorePath)

	// The last known pin is kept on error
	served.Store("<html>")
	failed := fetchRemote()
	assert.Equal(t, otherStorePath, failed.Pininfo.StorePath)
	assert.False(t, failed.Fetched.GetValue())
	assert.NotEmpty(t, failed.FetchErrorMsg)
}
