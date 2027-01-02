package prometheus

import (
	"net/http/httptest"
	"testing"

	"github.com/nlewo/comin/pkg/protobuf"
	"github.com/stretchr/testify/assert"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

func TestUpdateFetched(t *testing.T) {
	metrics := New()
	update := func(remote *protobuf.Remote) string {
		updateFetched(&protobuf.Event_Fetched{
			Type: &protobuf.Event_Fetched_GitRepositoryStatus{
				GitRepositoryStatus: &protobuf.GitRepositoryStatus{Remotes: []*protobuf.Remote{remote}},
			},
		}, &metrics)
		w := httptest.NewRecorder()
		metrics.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
		return w.Body.String()
	}

	// Another remote has been fetched, but not this one
	body := update(&protobuf.Remote{Name: "r1", Fetched: wrapperspb.Bool(false)})
	assert.NotContains(t, body, `remote_name="r1"`)

	body = update(&protobuf.Remote{Name: "r1", Fetched: wrapperspb.Bool(true), FetchErrorMsg: "unreachable"})
	assert.Contains(t, body, `comin_last_fetch_failed{remote_name="r1"} 1`)
	assert.Contains(t, body, `comin_fetch_count{remote_name="r1",status="failed"} 1`)
	assert.NotContains(t, body, `status="succeeded"`)

	body = update(&protobuf.Remote{Name: "r1", Fetched: wrapperspb.Bool(true)})
	assert.Contains(t, body, `comin_last_fetch_failed{remote_name="r1"} 0`)
	assert.Contains(t, body, `comin_fetch_count{remote_name="r1",status="succeeded"} 1`)
}
