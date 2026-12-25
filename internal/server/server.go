package server

import (
	"context"
	"fmt"
	"net"
	"os"
	osutil "os/user"
	"strconv"
	"time"

	"github.com/nlewo/comin/internal/broker"
	"github.com/nlewo/comin/internal/manager"
	"github.com/nlewo/comin/pkg/protobuf"
	"github.com/sirupsen/logrus"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"google.golang.org/grpc"
)

type cominServer struct {
	protobuf.CominServer
	manager         *manager.Manager
	broker          *broker.Broker
	unixSocketPath  string
	unixSocketMode  string
	unixSocketGroup string
}

func (s *cominServer) Events(_ *emptypb.Empty, stream grpc.ServerStreamingServer[protobuf.Event]) error {
	logrus.Infof("server: start to stream events")

	subscriber := s.broker.Subscribe("server-events")
	state := s.manager.GetState()
	stateEvent := &protobuf.Event{Type: &protobuf.Event_ManagerState_{ManagerState: &protobuf.Event_ManagerState{State: state}}, CreatedAt: timestamppb.New(time.Now().UTC())}
	if err := stream.Send(stateEvent); err != nil {
		logrus.Infof("server: failed to send stream: %s", err)
		s.broker.Unsubscribe(subscriber)
		return err
	}

	for {

		event := <-subscriber
		if err := stream.Send(event); err != nil {
			logrus.Infof("server: failed to send stream: %s", err)
			s.broker.Unsubscribe(subscriber)
			return err
		}
	}
}

func (s *cominServer) GetState(ctx context.Context, empty *emptypb.Empty) (*protobuf.State, error) {
	return s.manager.GetState(), nil
}

func (s *cominServer) Fetch(ctx context.Context, empty *emptypb.Empty) (*emptypb.Empty, error) {
	fetcher := s.manager.GetState().Fetcher
	remotes := make([]string, 0)
	for _, r := range fetcher.GetGitRepositoryStatus().GetRemotes() {
		remotes = append(remotes, r.Name)
	}
	for _, r := range fetcher.GetNiks3Status().GetRemotes() {
		remotes = append(remotes, r.Name)
	}
	s.manager.Fetcher.TriggerFetch(remotes)
	return nil, nil
}

func (s *cominServer) DeploymentLatestSubmit(ctx context.Context, operation *protobuf.Operation) (*emptypb.Empty, error) {
	err := s.manager.DeploymentLatestSubmit(operation.OperationSubmitted)
	if err != nil {
		st := status.New(codes.Aborted, err.Error())
		err = st.Err()
	}
	return nil, err
}

func (s *cominServer) Suspend(ctx context.Context, empty *emptypb.Empty) (*emptypb.Empty, error) {
	err := s.manager.Suspend()
	if err != nil {
		st := status.New(codes.Aborted, err.Error())
		err = st.Err()
	}
	return nil, err
}
func (s *cominServer) Resume(ctx context.Context, empty *emptypb.Empty) (*emptypb.Empty, error) {
	err := s.manager.Resume(ctx)
	if err != nil {
		st := status.New(codes.Aborted, err.Error())
		err = st.Err()
	}
	return nil, err
}

func (s *cominServer) Confirm(ctx context.Context, req *protobuf.ConfirmRequest) (*emptypb.Empty, error) {
	switch req.For {
	case "build":
		s.manager.BuildConfirmer.Confirm(req.GenerationUuid)
	case "deploy":
		s.manager.DeployConfirmer.Confirm(req.GenerationUuid)
	case "all":
		s.manager.BuildConfirmer.Confirm(req.GenerationUuid)
		s.manager.DeployConfirmer.Confirm(req.GenerationUuid)
	}
	return nil, nil
}

func (c *cominServer) Init() (*grpc.Server, net.Listener, error) {
	if _, err := os.Stat(c.unixSocketPath); err == nil {
		conn, err := net.Dial("unix", c.unixSocketPath)
		if err == nil {
			_ = conn.Close()
			return nil, nil, fmt.Errorf("server: socket %s already in use by another server", c.unixSocketPath)
		}
	}
	if err := os.RemoveAll(c.unixSocketPath); err != nil {
		return nil, nil, fmt.Errorf("server: failed to remove existing socket file: %w", err)
	}
	logrus.Infof("server: GRPC server starts listening on the Unix socket %s", c.unixSocketPath)
	lis, err := net.Listen("unix", c.unixSocketPath)
	if err != nil {
		return nil, nil, fmt.Errorf("server: failed to listen on %s: %w", c.unixSocketPath, err)
	}
	// Parse the socket mode (e.g., "0770" -> 0770)
	mode, err := strconv.ParseInt(c.unixSocketMode, 8, 32)
	if err != nil {
		return nil, nil, fmt.Errorf("server: failed to parse socket mode %s: %w", c.unixSocketMode, err)
	}
	if err := os.Chmod(c.unixSocketPath, os.FileMode(mode)); err != nil {
		return nil, nil, fmt.Errorf("server: failed to change socket permissions: %w", err)
	}
	if c.unixSocketGroup != "" {
		gid, err := getGroupId(c.unixSocketGroup)
		if err != nil {
			return nil, nil, err
		}
		if err := os.Chown(c.unixSocketPath, -1, gid); err != nil {
			return nil, nil, fmt.Errorf("server: failed to change socket group: %w", err)
		}
	}
	var opts []grpc.ServerOption
	grpcServer := grpc.NewServer(opts...)
	protobuf.RegisterCominServer(grpcServer, c)
	return grpcServer, lis, nil
}

func (c *cominServer) Start(grpcServer *grpc.Server, socket net.Listener) {
	if err := grpcServer.Serve(socket); err != nil {
		logrus.Errorf("server: failed to serve: %s", err)
	}
}

func New(broker *broker.Broker, manager *manager.Manager, unixSocketPath string, unixSocketMode string, unixSocketGroup string) *cominServer {
	return &cominServer{
		manager:         manager,
		unixSocketPath:  unixSocketPath,
		broker:          broker,
		unixSocketMode:  unixSocketMode,
		unixSocketGroup: unixSocketGroup,
	}
}

// getGroupId returns the GID for a given group name
func getGroupId(groupName string) (int, error) {
	group, err := osutil.LookupGroup(groupName)
	if err != nil {
		return 0, fmt.Errorf("server: failed to lookup group %s: %w", groupName, err)
	}
	gid, err := strconv.Atoi(group.Gid)
	if err != nil {
		return 0, fmt.Errorf("server: failed to convert GID %s to int: %w", group.Gid, err)
	}
	return gid, nil
}
