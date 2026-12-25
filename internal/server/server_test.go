package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/nlewo/comin/internal/broker"
	"github.com/nlewo/comin/internal/builder"
	"github.com/nlewo/comin/internal/deployer"
	"github.com/nlewo/comin/internal/executor"
	"github.com/nlewo/comin/internal/fetcher"
	"github.com/nlewo/comin/internal/manager"
	"github.com/nlewo/comin/internal/prometheus"
	"github.com/nlewo/comin/internal/scheduler"
	"github.com/nlewo/comin/internal/store"
	"github.com/nlewo/comin/internal/types"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/emptypb"
)

func TestFetchNiks3Remotes(t *testing.T) {
	fetched := make(chan struct{}, 1)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
		fetched <- struct{}{}
	}))
	defer ts.Close()

	tmp := t.TempDir()
	bk := broker.New()
	bk.Start()
	s, err := store.New(bk, tmp+"/state.json", tmp+"/gcroots", 1, 1, 1, 1)
	require.NoError(t, err)
	e, err := executor.NewNiks3()
	require.NoError(t, err)
	f := fetcher.NewNiks3Fetcher(types.Niks3Fetcher{
		Remotes: map[string]types.Niks3Remote{"main": {URL: ts.URL}},
	}, bk)
	f.Start(t.Context())
	b := builder.New(s, e, bk, "", "", "", "my-machine", false, time.Second, time.Second, 0, time.Second, "")
	d := deployer.New(s, e.Deploy, nil, "", bk)
	c := manager.NewConfirmer(bk, manager.Without, 0, "")
	c.Start()
	m := manager.New(s, prometheus.New(), scheduler.New(), f, b, d, "", "", e, c, c, bk, manager.ConfigurationOperations{})
	go m.Run(t.Context())

	_, err = New(bk, m, "", "", "").Fetch(t.Context(), &emptypb.Empty{})
	require.NoError(t, err)
	select {
	case <-fetched:
	case <-time.After(5 * time.Second):
		t.Fatal("the niks3 remote has not been fetched")
	}
}
