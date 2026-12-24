package prometheus

import (
	"net/http/httptest"
	"testing"

	"github.com/nlewo/comin/pkg/protobuf"
	"github.com/stretchr/testify/assert"
)

func TestSetLastDeployment(t *testing.T) {
	metrics := New()
	scrape := func() string {
		w := httptest.NewRecorder()
		metrics.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
		return w.Body.String()
	}
	deployment := func(commitId, status string) *protobuf.Deployment {
		return &protobuf.Deployment{
			Status: status,
			Generation: &protobuf.Generation{
				Source: &protobuf.Source{
					Source: &protobuf.Source_Git{
						Git: &protobuf.Git{SelectedCommitId: commitId},
					},
				},
			},
		}
	}

	metrics.SetLastDeployment(deployment("commit-1", "failed"))
	assert.Contains(t, scrape(), "comin_last_deployment_failed 1\n")
	assert.Contains(t, scrape(), `comin_deployment_info{commit_id="commit-1",status="failed"} 1`)

	metrics.SetLastDeployment(deployment("commit-2", "done"))
	assert.Contains(t, scrape(), "comin_last_deployment_failed 0\n")
	assert.Contains(t, scrape(), `comin_deployment_info{commit_id="commit-2",status="done"} 1`)
	assert.NotContains(t, scrape(), "commit-1")
}
