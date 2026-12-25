// The manager is in charge of managing relationship between
// components. Basically, it receives new commits from the fetcher,
// call the builder to evaluate and build them. Finally, it submits
// these builds to the deployer.

package manager

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/nlewo/comin/internal/broker"
	"github.com/nlewo/comin/internal/builder"
	"github.com/nlewo/comin/internal/deployer"
	"github.com/nlewo/comin/internal/executor"
	"github.com/nlewo/comin/internal/fetcher"
	"github.com/nlewo/comin/internal/prometheus"
	"github.com/nlewo/comin/internal/scheduler"
	"github.com/nlewo/comin/internal/store"
	"github.com/nlewo/comin/pkg/protobuf"
	"github.com/sirupsen/logrus"
	"google.golang.org/protobuf/types/known/timestamppb"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

type Manager struct {
	// The machine id of the current host. It is used to ensure
	// the optionnal machine-id found at evaluation time
	// corresponds to the machine-id of this host.
	machineId string

	// The hostname of the current host.
	Hostname string

	stateRequestCh chan struct{}
	stateResultCh  chan *protobuf.State

	needToReboot bool

	prometheus      prometheus.Prometheus
	storage         *store.Store
	scheduler       scheduler.Scheduler
	Fetcher         fetcher.Fetcher
	Builder         *builder.Builder
	deployer        *deployer.Deployer
	executor        executor.Executor
	BuildConfirmer  *Confirmer
	DeployConfirmer *Confirmer

	configurationOperations ConfigurationOperations

	isSuspended bool

	// Store the last fetched repository state to detect updates
	lastFetchedCommitId        string
	lastFetchedBranchIsTesting *wrapperspb.BoolValue
	lastFetchedPin             *protobuf.PinInfo

	broker       *broker.Broker
	brokerEvents chan *protobuf.Event
}

func filterEvents(event *protobuf.Event) bool {
	_, ok := event.Type.(*protobuf.Event_Fetched_)
	return ok
}

func New(s *store.Store,
	p prometheus.Prometheus,
	sched scheduler.Scheduler,
	fetcher fetcher.Fetcher,
	builder *builder.Builder,
	deployer *deployer.Deployer,
	machineId string,
	hostname string,
	executor executor.Executor,
	buildConfirmer *Confirmer,
	deployConfirmer *Confirmer,
	broker *broker.Broker,
	configurationOperations ConfigurationOperations,
) *Manager {

	m := &Manager{
		machineId: machineId,
		Hostname:  hostname,

		stateRequestCh:          make(chan struct{}),
		stateResultCh:           make(chan *protobuf.State),
		prometheus:              p,
		storage:                 s,
		scheduler:               sched,
		Fetcher:                 fetcher,
		Builder:                 builder,
		deployer:                deployer,
		executor:                executor,
		BuildConfirmer:          buildConfirmer,
		DeployConfirmer:         deployConfirmer,
		broker:                  broker,
		configurationOperations: configurationOperations,
		brokerEvents:            broker.SubscribeWithFilter("manager", filterEvents),
	}
	return m
}

func (m *Manager) GetState() *protobuf.State {
	m.stateRequestCh <- struct{}{}
	return <-m.stateResultCh
}

func (m *Manager) toState() *protobuf.State {
	return &protobuf.State{
		NeedToReboot:    wrapperspb.Bool(m.needToReboot),
		IsSuspended:     wrapperspb.Bool(m.isSuspended),
		Builder:         m.Builder.State(),
		Deployer:        m.deployer.State(),
		Fetcher:         m.Fetcher.GetState(),
		Store:           m.storage.GetState(),
		BuildConfirmer:  m.BuildConfirmer.status(),
		DeployConfirmer: m.DeployConfirmer.status(),
	}
}

func (m *Manager) DeploymentLatestSubmit(operation string) error {
	latest := m.storage.GetDeploymentLastest()
	if latest == nil {
		return fmt.Errorf("manager: no previous deployment")
	}
	if operation == "" {
		operation = latest.OperationSubmitted
	}
	reason := fmt.Sprintf("The latest deployment %s has been resubmitted with operation %s", latest.Uuid, operation)
	m.deployer.Submit(latest.Generation, operation, true, reason)
	return nil
}

func (m *Manager) Suspend() error {
	if m.isSuspended {
		return fmt.Errorf("the manager is already suspended")
	}
	if err := m.Builder.Suspend(); err != nil {
		return err
	}
	m.deployer.Suspend("manager has been manually suspended")
	m.isSuspended = true
	m.broker.Publish(&protobuf.Event{Type: &protobuf.Event_Suspend_{Suspend: &protobuf.Event_Suspend{}}, CreatedAt: timestamppb.New(time.Now().UTC())})
	return nil
}

func (m *Manager) Resume(ctx context.Context) error {
	if !m.isSuspended {
		return fmt.Errorf("the manager is not suspended")
	}
	if err := m.Builder.Resume(ctx); err != nil {
		return err
	}
	m.deployer.Resume()
	m.isSuspended = false
	m.broker.Publish(&protobuf.Event{Type: &protobuf.Event_Resume_{Resume: &protobuf.Event_Resume{}}, CreatedAt: timestamppb.New(time.Now().UTC())})
	return nil
}

// FetchAndBuild fetches new commits. If a new commit is available, it
// evaluates and builds the derivation. Once built, it pushes the
// generation on a channel which is consumed by the deployer.
func (m *Manager) FetchAndBuild(ctx context.Context) {
	go func() {
		for {
			select {
			case e := <-m.brokerEvents:
				var eval bool
				var generation protobuf.Generation
				if fetched := e.GetFetched(); fetched != nil {
					switch t := fetched.Type.(type) {
					case *protobuf.Event_Fetched_GitRepositoryStatus:
						rs := t.GitRepositoryStatus
						// Check if the repository has been updated by comparing with last fetched state
						updated := m.lastFetchedCommitId != rs.SelectedCommitId ||
							(m.lastFetchedBranchIsTesting != nil && rs.SelectedBranchIsTesting != nil &&
								m.lastFetchedBranchIsTesting.GetValue() != rs.SelectedBranchIsTesting.GetValue())
						if !updated {
							continue
						}
						// Update the stored state for next comparison
						m.lastFetchedCommitId = rs.SelectedCommitId
						m.lastFetchedBranchIsTesting = rs.SelectedBranchIsTesting
						if fetched.Verified {
							logrus.Infof("manager: a generation is evaluating for commit %s", rs.SelectedCommitId)
							generation = m.storage.NewGenerationFromGit(m.Builder.GetHostname(), m.Builder.GetRepositoryDir(), m.Builder.GetSystemAttr(), rs, m.Builder.GetBuildAttemptsLimit())
							eval = true
						} else {
							logrus.Infof("manager: the commit %s is not evaluated because it is not signed", rs.SelectedCommitId)
						}
					case *protobuf.Event_Fetched_Niks3Status:
						// As for git, the pin is compared with the last fetched
						// one so that a lost event is caught by the next fetch
						// Only one niks3 remote can be configured
						var pin *protobuf.PinInfo
						if remotes := t.Niks3Status.GetRemotes(); len(remotes) > 0 {
							pin = remotes[0].GetPininfo()
						}
						if pin == nil || (pin.Name == m.lastFetchedPin.GetName() && pin.StorePath == m.lastFetchedPin.GetStorePath()) {
							continue
						}
						m.lastFetchedPin = pin
						logrus.Infof("manager: a generation is evaluating for the niks3 pin %s (%s)", pin.Name, pin.StorePath)
						generation = m.storage.NewGenerationFromNiks3(m.Builder.GetHostname(), pin, m.Builder.GetBuildAttemptsLimit())
						eval = true
					}
					if eval {
						err := m.Builder.Eval(ctx, &generation)
						if err != nil {
							logrus.Error(err)
						}
					}
				}
			case generationUUID := <-m.Builder.EvaluationDone:
				generation, err := m.storage.GenerationGet(generationUUID)
				if err != nil {
					logrus.Error(err)
					continue
				}
				if generation.EvalErr != "" {
					continue
				}
				if generation.MachineId != "" && m.machineId != generation.MachineId {
					logrus.Infof("manager: the comin.machineId %s is not the host machine-id %s", generation.MachineId, m.machineId)
				} else {
					logrus.Infof("manager: the build of the generation %s is submitted", generation.Uuid)
					m.BuildConfirmer.Submit(generationUUID)
				}
			case generationUUID := <-m.BuildConfirmer.confirmed:
				m.Builder.SubmitBuild(ctx, generationUUID)

			case generationUUID := <-m.Builder.BuildDone:
				generation, err := m.storage.GenerationGet(generationUUID)
				if err != nil {
					logrus.Error(err)
					continue
				}
				if generation.BuildErr == "" {
					logrus.Infof("manager: a generation is available for deployment from %s", describeSource(&generation))
					operation := m.getOperation(&generation)
					if !m.deployer.IsAlreadyDeployed(&generation, operation) {
						m.DeployConfirmer.Submit(generationUUID)
					}
				} else {
					logrus.Debugf("manager: the generation %s is not being deployed because it has the error: %s", generationUUID, generation.BuildErr)
				}
			case generationUUID := <-m.DeployConfirmer.confirmed:
				generation, err := m.storage.GenerationGet(generationUUID)
				if err != nil {
					logrus.Error(err)
					continue
				}
				operation := m.getOperation(&generation)
				reason := fmt.Sprintf("The generation %s needs to be deployed", generationUUID)
				m.deployer.Submit(&generation, operation, false, reason)
			}
		}
	}()
}

func describeSource(g *protobuf.Generation) string {
	if pin := g.GetSource().GetNiks3(); pin != nil {
		return fmt.Sprintf("the niks3 pin %s (%s)", pin.RemoteName, pin.StorePath)
	}
	if git := g.GetSource().GetGit(); git != nil {
		return fmt.Sprintf("the commit %s", git.SelectedCommitId)
	}
	return "an unknown source"
}

// getOperation returns the configured operation for the remote (and
// branch, for git) a generation comes from. niks3 remotes are stored in
// ConfigurationOperations with an empty branch name.
func (m *Manager) getOperation(g *protobuf.Generation) string {
	if pin := g.GetSource().GetNiks3(); pin != nil {
		return m.getOperationFromConfigurationOperations(pin.RemoteName, "")
	}
	git := g.GetSource().GetGit()
	return m.getOperationFromConfigurationOperations(git.GetSelectedRemoteName(), git.GetSelectedBranchName())
}

// ConfigurationOperations is a map describing the operation associated
// to each remote/branch. It is a map looking such as:
// { origin: { main: switch, testing: test }, local { main: switch }
type ConfigurationOperations map[string](map[string]string)

func (m *Manager) getOperationFromConfigurationOperations(remote, branch string) (operation string) {
	operation = "test"
	branches, ok := m.configurationOperations[remote]
	if !ok {
		logrus.Errorf("manager: could not get the remote %s. Assuming 'test' operation", remote)
		return
	}
	operation, ok = branches[branch]
	if !ok {
		logrus.Errorf("manager: could not get the operation for the branch %s/%s. Assuming test operation", remote, branch)
		return
	}
	return
}

func (m *Manager) Run(ctx context.Context) {
	logrus.Infof("manager: starting with machineId=%s", m.machineId)
	lastDpl := m.deployer.State().Deployment
	if lastDpl != nil {
		m.needToReboot = m.executor.NeedToReboot(lastDpl.Generation.OutPath, lastDpl.Operation)
	}

	m.FetchAndBuild(ctx)
	m.deployer.Run(ctx)

	for {
		select {
		case <-m.stateRequestCh:
			m.stateResultCh <- m.toState()
		case dpl := <-m.deployer.DeploymentDoneCh:
			m.needToReboot = m.executor.NeedToReboot(dpl.Generation.OutPath, dpl.Operation)
			if m.needToReboot {
				e := &protobuf.Event_RebootRequired{Deployment: dpl}
				m.broker.Publish(&protobuf.Event{Type: &protobuf.Event_RebootRequired_{RebootRequired: e}, CreatedAt: timestamppb.New(time.Now().UTC())})
			}
			if dpl.RestartComin.GetValue() {
				// TODO: stop contexts
				logrus.Infof("manager: comin needs to be restarted")
				logrus.Infof("manager: exiting comin to let the service manager restart it")
				os.Exit(0)
			}
		}
	}
}
