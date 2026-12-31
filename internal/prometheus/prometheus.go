package prometheus

import (
	"net/http"

	brokerPkg "github.com/nlewo/comin/internal/broker"
	"github.com/nlewo/comin/pkg/protobuf"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// getGitFromGeneration is a helper function to safely extract Git source from a Generation
func getGitFromGeneration(g *protobuf.Generation) *protobuf.Git {
	if g != nil && g.Source != nil {
		return g.Source.GetGit()
	}
	return &protobuf.Git{}
}

type Prometheus struct {
	promRegistry         *prometheus.Registry
	buildInfo            *prometheus.GaugeVec
	deploymentInfo       *prometheus.GaugeVec
	fetchCounter         *prometheus.CounterVec
	isSuspended          prometheus.Gauge
	needToReboot         prometheus.Gauge
	lastFetchFailed      *prometheus.GaugeVec
	lastEvalFailed       prometheus.Gauge
	lastBuildFailed      prometheus.Gauge
	lastDeploymentFailed prometheus.Gauge

	deploymentTimestamp *prometheus.GaugeVec
	buildTimestamp      *prometheus.GaugeVec
	lastFetchTimestamp  *prometheus.GaugeVec
}

func New() Prometheus {
	promReg := prometheus.NewRegistry()
	buildInfo := prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "comin_build_info",
		Help: "Build info for comin.",
	}, []string{"version"})
	deploymentInfo := prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "comin_deployment_info",
		Help: "Info of the last deployment.",
	}, []string{"commit_id", "status"})
	fetchCounter := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "comin_fetch_count",
		Help: "Number of fetches per status",
	}, []string{"remote_name", "status"})
	isSuspended := prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "comin_is_suspended",
		Help: "Whether the host is suspended (1) or not (0).",
	})
	needToReboot := prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "comin_need_to_reboot",
		Help: "Whether the host needs to reboot (1) or not (0).",
	})

	lastFetchFailed := prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "comin_last_fetch_failed",
		Help: "Whether the last fetch (all of the repositories) failed (1) or not (0).",
	}, []string{"remote_name"})
	lastEvalFailed := prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "comin_last_eval_failed",
		Help: "Whether the last evaluation failed (1) or not (0).",
	})
	lastBuildFailed := prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "comin_last_build_failed",
		Help: "Whether the last build failed (1) or not (0).",
	})
	lastDeploymentFailed := prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "comin_last_deployment_failed",
		Help: "Whether the last deployment failed (1) or not (0).",
	})
	deploymentTimestamp := prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "comin_last_deployment_timestamp",
		Help: "Unix timestamp (seconds) of the end of the last deployment.",
	}, []string{"commit_id", "commit_msg", "status"})
	buildTimestamp := prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "comin_last_build_timestamp",
		Help: "Unix timestamp (seconds) of the end of the last build.",
	}, []string{"commit_id", "status"})
	lastFetchTimestamp := prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "comin_last_fetch_timestamp",
		Help: "Unix timestamp (seconds) of the last successful fetch per remote.",
	}, []string{"remote_name"})
	promReg.MustRegister(buildInfo)
	promReg.MustRegister(deploymentInfo)
	promReg.MustRegister(fetchCounter)
	promReg.MustRegister(isSuspended)
	promReg.MustRegister(needToReboot)
	promReg.MustRegister(lastFetchFailed)
	promReg.MustRegister(lastEvalFailed)
	promReg.MustRegister(lastBuildFailed)
	promReg.MustRegister(lastDeploymentFailed)
	promReg.MustRegister(deploymentTimestamp)
	promReg.MustRegister(buildTimestamp)
	promReg.MustRegister(lastFetchTimestamp)
	return Prometheus{
		promRegistry:         promReg,
		buildInfo:            buildInfo,
		deploymentInfo:       deploymentInfo,
		fetchCounter:         fetchCounter,
		isSuspended:          isSuspended,
		needToReboot:         needToReboot,
		lastFetchFailed:      lastFetchFailed,
		lastEvalFailed:       lastEvalFailed,
		lastBuildFailed:      lastBuildFailed,
		lastDeploymentFailed: lastDeploymentFailed,
		deploymentTimestamp:  deploymentTimestamp,
		buildTimestamp:       buildTimestamp,
		lastFetchTimestamp:   lastFetchTimestamp,
	}
}

func Subscribe(broker *brokerPkg.Broker, metrics *Prometheus) {
	filterEvents := func(event *protobuf.Event) bool {
		switch {
		case event.GetFetched() != nil,
			event.GetEvalFinishedType() != nil,
			event.GetBuildFinishedType() != nil,
			event.GetDeploymentFinishedType() != nil,
			event.GetSuspend() != nil,
			event.GetResume() != nil,
			event.GetRebootRequired() != nil:
			return true
		}
		return false
	}

	go (func() {
		c := broker.SubscribeWithFilter("prometheus", filterEvents)

		for {
			m := <-c
			switch {
			case m.GetFetched() != nil:
				updateFetched(m, metrics)

			case m.GetEvalFinishedType() != nil:
				metrics.lastEvalFailed.Set(boolToFloat64(
					m.GetEvalFinishedType().GetGeneration().GetEvalStatus() == "failed",
				))

			case m.GetBuildFinishedType() != nil:
				metrics.lastBuildFailed.Set(boolToFloat64(
					m.GetBuildFinishedType().GetGeneration().GetBuildStatus() == "failed",
				))
				g := m.GetBuildFinishedType().GetGeneration()
				git := getGitFromGeneration(g)
				if ts := g.GetBuildEndedAt(); ts != nil {
					metrics.SetBuildTimestamp(git.GetSelectedCommitId(), g.GetBuildStatus(), ts.AsTime().Unix())
				}

			case m.GetDeploymentFinishedType() != nil:
				d := m.GetDeploymentFinishedType().GetDeployment()
				metrics.lastDeploymentFailed.Set(boolToFloat64(d.GetStatus() == "failed"))
				git := getGitFromGeneration(d.GetGeneration())
				metrics.SetDeploymentInfo(git.GetSelectedCommitId(), d.GetStatus())
				if ts := d.GetEndedAt(); ts != nil {
					metrics.SetDeploymentTimestamp(git.GetSelectedCommitId(), git.GetSelectedCommitMsg(), d.GetStatus(), ts.AsTime().Unix())
				}

			case m.GetSuspend() != nil:
				metrics.isSuspended.Set(boolToFloat64(true))

			case m.GetResume() != nil:
				metrics.isSuspended.Set(boolToFloat64(false))

			case m.GetRebootRequired() != nil:
				metrics.needToReboot.Set(boolToFloat64(true))
			}
		}
	})()
}

func updateFetched(event *protobuf.Event, metrics *Prometheus) {
	metrics.lastFetchFailed.Reset()
	for _, repo := range event.GetFetched().GetGitRepositoryStatus().GetRemotes() {
		status := "failed"
		success := repo.GetFetched().GetValue()
		if success {
			status = "succeeded"
		}

		metrics.IncFetchCounter(repo.GetName(), status)
		metrics.lastFetchFailed.With(prometheus.Labels{"remote_name": repo.GetName()}).Set(boolToFloat64(!success))
		if success {
			if ts := event.GetCreatedAt(); ts != nil {
				metrics.SetLastFetchTimestamp(repo.GetName(), ts.AsTime().Unix())
			}
		}
	}
}

func (m Prometheus) Handler() http.Handler {
	return promhttp.HandlerFor(
		m.promRegistry,
		promhttp.HandlerOpts{
			EnableOpenMetrics: false,
		})
}

func (m Prometheus) IncFetchCounter(remoteName, status string) {
	m.fetchCounter.With(prometheus.Labels{"remote_name": remoteName, "status": status}).Inc()
}

func (m Prometheus) SetBuildInfo(version string) {
	m.buildInfo.Reset()
	m.buildInfo.With(prometheus.Labels{"version": version}).Set(1)
}

func (m Prometheus) SetDeploymentInfo(commitId, status string) {
	m.deploymentInfo.Reset()
	m.deploymentInfo.With(prometheus.Labels{"commit_id": commitId, "status": status}).Set(1)
}

// SetNeedToReboot synchronizes the gauge with the actual manager state.
// The RebootRequired event is only emitted when a reboot is required, so
// resetting the gauge to its current value must not rely on events:
// otherwise it would never go back to 0 after the reboot happened.
func (m Prometheus) SetNeedToReboot(needToReboot bool) {
	m.needToReboot.Set(boolToFloat64(needToReboot))
}

// SetLastDeploymentFailed restores the failure state of the last
// deployment from the persisted store. Without this, the metric is lost
// when comin restarts.
func (m Prometheus) SetLastDeploymentFailed(failed bool) {
	m.lastDeploymentFailed.Set(boolToFloat64(failed))
}

func (m Prometheus) SetDeploymentTimestamp(commitId, commitMsg, status string, timestamp int64) {
	m.deploymentTimestamp.Reset()
	m.deploymentTimestamp.With(prometheus.Labels{"commit_id": commitId, "commit_msg": commitMsg, "status": status}).Set(float64(timestamp))
}

func (m Prometheus) SetBuildTimestamp(commitId, status string, timestamp int64) {
	m.buildTimestamp.Reset()
	m.buildTimestamp.With(prometheus.Labels{"commit_id": commitId, "status": status}).Set(float64(timestamp))
}

func (m Prometheus) SetLastFetchTimestamp(remoteName string, timestamp int64) {
	m.lastFetchTimestamp.With(prometheus.Labels{"remote_name": remoteName}).Set(float64(timestamp))
}

func boolToFloat64(b bool) float64 {
	if b {
		return 1
	}
	return 0
}
