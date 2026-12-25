package protobuf

import "fmt"

// Origin returns where the generation comes from: <remote>/<branch> for
// Git and the remote name for niks3.
func (g *Generation) Origin() string {
	if niks3 := g.GetSource().GetNiks3(); niks3 != nil {
		return niks3.RemoteName
	}
	git := g.GetSource().GetGit()
	return fmt.Sprintf("%s/%s", git.GetSelectedRemoteName(), git.GetSelectedBranchName())
}

// refId returns the origin of the generation followed by what has been
// fetched from it: a commit ID or a store path.
func (g *Generation) refId() string {
	if niks3 := g.GetSource().GetNiks3(); niks3 != nil {
		return g.Origin() + niks3.StorePath
	}
	return fmt.Sprintf("%s/%s", g.Origin(), g.GetSource().GetGit().GetSelectedCommitId())
}

// Short return a short line for each logs.
// This function is experimental and subject to change.
func (event *Event) Short() string {
	var eventType, payload string
	switch t := event.Type.(type) {
	case *Event_EvalStartedType:
		eventType = "eval-started   "
		g := t.EvalStartedType.Generation
		payload = fmt.Sprintf("gen-uuid=%s ref-id=%s", g.Uuid, g.refId())
	case *Event_EvalFinishedType:
		eventType = "eval-finished  "
		g := t.EvalFinishedType.Generation
		payload = fmt.Sprintf("gen-uuid=%s ref-id=%s status=%s", g.Uuid, g.refId(), g.EvalStatus)
	case *Event_BuildStartedType:
		eventType = "build-started  "
		g := t.BuildStartedType.Generation
		payload = fmt.Sprintf("gen-uuid=%s ref-id=%s", g.Uuid, g.refId())
	case *Event_BuildFinishedType:
		eventType = "build-finished "
		g := t.BuildFinishedType.Generation
		payload = fmt.Sprintf("gen-uuid=%s ref-id=%s status=%s", g.Uuid, g.refId(), g.BuildStatus)
	case *Event_ConfirmationSubmittedType:
		eventType = "cf-submitted   "
	case *Event_ConfirmationCancelledType:
		eventType = "cf-cancelled   "
	case *Event_ConfirmationConfirmedType:
		eventType = "cf-confirmed   "
	case *Event_Resume_:
		eventType = "resume         "
	case *Event_Suspend_:
		eventType = "suspend        "
	case *Event_DeploymentStartedType:
		eventType = "dpl-started    "
		g := t.DeploymentStartedType.Deployment.Generation
		d := t.DeploymentStartedType.Deployment
		payload = fmt.Sprintf("gen-uuid=%s ref-id=%s op=%s", g.Uuid, g.refId(), d.Operation)
	case *Event_DeploymentFinishedType:
		eventType = "dpl-finished   "
		g := t.DeploymentFinishedType.Deployment.Generation
		d := t.DeploymentFinishedType.Deployment
		payload = fmt.Sprintf("gen-uuid=%s ref-id=%s op=%s status=%s", g.Uuid, g.refId(), d.Operation, d.Status)
	case *Event_RebootRequired_:
		eventType = "reboot-required"
	case *Event_ManagerState_:
		eventType = "manager-state  "
	case *Event_Fetched_:
		eventType = "fetched        "
	case *Event_Log_:
		eventType = "log            "
		switch l := t.Log.Type.(type) {
		case *Event_Log_Open_:
			payload = "open"
		case *Event_Log_Close_:
			payload = "close"
		case *Event_Log_Line_:
			payload = fmt.Sprintf("src=%s msg=%s", l.Line.Source, l.Line.Msg)
		}
	default:
		eventType = "unknown"
	}
	return fmt.Sprintf("%s %s", eventType, payload)
}
