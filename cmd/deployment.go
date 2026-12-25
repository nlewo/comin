package cmd

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/nlewo/comin/pkg/client"
	"github.com/nlewo/comin/pkg/protobuf"
	"github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
)

var deploymentCmd = &cobra.Command{
	Use: "deployment",
}

var bootOnly bool

var deploymentListCmd = &cobra.Command{
	Use:  "list",
	Args: cobra.MinimumNArgs(0),
	Run: func(cmd *cobra.Command, args []string) {
		opts := client.ClientOpts{
			UnixSocketPath: "/run/comin-grpc.sock",
		}
		c, err := client.New(opts)
		if err != nil {
			logrus.Fatal(err)
		}
		status, err := c.GetManagerState()
		if err != nil {
			logrus.Fatal(err)
		}
		dpls := status.Store.Deployments
		if bootOnly {
			dpls = filterBootEntryDeployments(dpls, status.Store)
		}
		deploymentList(dpls, status.Store, bootOnly)
	},
}

func retentionListsForDeployment(uuid string, store *protobuf.Store) (result []string) {
	if store.DeploymentSwitched == uuid {
		result = append(result, "switched")
	}
	if store.DeploymentBooted == uuid {
		result = append(result, "booted")
	}
	if slices.Contains(store.DeploymentsBootEntry, uuid) {
		result = append(result, "boot")
	}
	if slices.Contains(store.DeploymentsSuccessful, uuid) {
		result = append(result, "successful")
	}
	if slices.Contains(store.DeploymentsAny, uuid) {
		result = append(result, "any")
	}
	return
}

func filterBootEntryDeployments(dpls []*protobuf.Deployment, store *protobuf.Store) []*protobuf.Deployment {
	bootUUIDs := make(map[string]struct{})
	if store.DeploymentSwitched != "" {
		bootUUIDs[store.DeploymentSwitched] = struct{}{}
	}
	if store.DeploymentBooted != "" {
		bootUUIDs[store.DeploymentBooted] = struct{}{}
	}
	for _, uuid := range store.DeploymentsBootEntry {
		bootUUIDs[uuid] = struct{}{}
	}
	var filtered []*protobuf.Deployment
	for _, dpl := range dpls {
		if _, ok := bootUUIDs[dpl.Uuid]; ok {
			filtered = append(filtered, dpl)
		}
	}
	return filtered
}

func deploymentList(dpls []*protobuf.Deployment, store *protobuf.Store, newestFirst bool) {
	endedAtCmp := func(a, b *protobuf.Deployment) int {
		return a.EndedAt.AsTime().Compare(b.EndedAt.AsTime())
	}
	slices.SortFunc(dpls, endedAtCmp)
	if newestFirst {
		slices.Reverse(dpls)
	}

	for _, dpl := range dpls {
		fmt.Printf("%s\n", dpl.Uuid)
		fmt.Printf("  status             %s\n", dpl.Status)
		fmt.Printf("  ended at           %s\n", dpl.EndedAt.AsTime().Format(time.DateTime))
		fmt.Printf("  operation          %s\n", dpl.Operation)
		if dpl.ProfilePath != "" {
			fmt.Printf("  profile path       %s\n", dpl.ProfilePath)
		}
		fmt.Printf("  out path           %s\n", dpl.Generation.OutPath)
		fmt.Printf("  generation uuid    %s\n", dpl.Generation.Uuid)
		if dpl.Generation.Source != nil && dpl.Generation.Source.GetGit() != nil {
			git := dpl.Generation.Source.GetGit()
			fmt.Printf("    commit id        %s\n", git.SelectedCommitId)
		}
		if pin := dpl.Generation.GetSource().GetNiks3(); pin != nil {
			fmt.Printf("    niks3 pin        %s\n", pin.RemoteName)
		}
		if lists := retentionListsForDeployment(dpl.Uuid, store); len(lists) > 0 {
			fmt.Printf("  part of retention  %s\n", strings.Join(lists, ", "))
		}
		fmt.Print("\n")
	}
}

var deploymentLatestCmd = &cobra.Command{
	Use:  "latest",
	Args: cobra.MinimumNArgs(0),
	Run: func(cmd *cobra.Command, args []string) {
		opts := client.ClientOpts{
			UnixSocketPath: "/run/comin-grpc.sock",
		}
		c, err := client.New(opts)
		if err != nil {
			logrus.Fatal(err)
		}
		status, err := c.GetManagerState()
		if err != nil {
			logrus.Fatal(err)
		}
		dpls := status.Store.Deployments
		if len(dpls) == 0 {
			fmt.Println("No deployment found")
			return
		}
		slices.SortFunc(dpls, func(a, b *protobuf.Deployment) int {
			return a.EndedAt.AsTime().Compare(b.EndedAt.AsTime())
		})
		latest := dpls[len(dpls)-1]
		deploymentList([]*protobuf.Deployment{latest}, status.Store, false)
	},
}

func getDeployment(store *protobuf.Store, uuid string) (dpl *protobuf.Deployment) {
	for _, d := range store.Deployments {
		if d.Uuid == uuid {
			return d
		}
	}
	return
}

func printDeployments(store *protobuf.Store, uuids []string) {
	for _, u := range uuids {
		dpl := getDeployment(store, u)
		str := fmt.Sprintf(" deployment with %s doesn't exist in the store, this should never happen.", u)
		if dpl != nil {
			str = fmt.Sprintf("ended_at=%s operation=%s status=%s reason=%s", dpl.EndedAt.AsTime().Format(time.DateTime), dpl.Operation, dpl.Status, dpl.Reason)
		}
		fmt.Printf("  - %s: %s\n", u, str)
	}
}

var deploymentRetentionList = &cobra.Command{
	Use:  "retention-list",
	Args: cobra.MinimumNArgs(0),
	Run: func(cmd *cobra.Command, args []string) {
		opts := client.ClientOpts{
			UnixSocketPath: "/run/comin-grpc.sock",
		}
		c, err := client.New(opts)
		if err != nil {
			logrus.Fatal(err)
		}
		status, err := c.GetManagerState()
		if err != nil {
			logrus.Fatal(err)
		}
		st := status.Store

		fmt.Printf("Currently booted deployment:\n")
		printDeployments(st, []string{st.DeploymentBooted})
		fmt.Printf("\n")

		fmt.Printf("Currently switched deployment:\n")
		printDeployments(st, []string{st.DeploymentSwitched})
		fmt.Printf("\n")

		fmt.Printf("Retention for the boot entries deployments (capacity: %d)\n", st.DeploymentBootEntryCapacity)
		printDeployments(st, st.DeploymentsBootEntry)
		fmt.Printf("\n")

		fmt.Printf("Retention for the successful deployments (capacity: %d)\n", st.DeploymentSuccessfulCapacity)
		printDeployments(st, st.DeploymentsSuccessful)
		fmt.Printf("\n")

		fmt.Printf("Retention for the deployments history (capacity: %d)\n", st.DeploymentAnyCapacity)
		printDeployments(st, st.DeploymentsAny)
		fmt.Printf("\n")

		fmt.Printf("Deployments marked for garbage collection:\n")
		printDeployments(st, st.DeploymentsGc)
		fmt.Printf("\n")
	},
}

var deploymentLatestSubmitCmd = &cobra.Command{
	Use:   "submit-latest",
	Short: "Submit the latest deployment",
	Long:  "Submit the latest deployment for a redeployment. When the operation argument is not specified, it reuses the latest deployment operation.",
	Args:  cobra.MinimumNArgs(0),
	Run: func(cmd *cobra.Command, args []string) {
		operation, _ := cmd.Flags().GetString("operation")
		// If operation is not provided, use empty string which will trigger default behavior
		if operation != "" && !slices.Contains([]string{"test", "switch", "boot"}, operation) {
			logrus.Fatalf("The operation is '%s' while it must be one of [test, switch, boot]", operation)
		}
		opts := client.ClientOpts{
			UnixSocketPath: "/run/comin-grpc.sock",
		}
		c, err := client.New(opts)
		if err != nil {
			logrus.Fatal(err)
		}
		err = c.DeploymentLatestSubmit(operation)
		if err != nil {
			logrus.Fatal(err)
		}
	},
}

// TODO: remove this two releases after v0.12.0
var deploymentLatestSwitchCmd = &cobra.Command{
	Use:        "switch-latest",
	Deprecated: "use 'submit-latest' instead",
	Args:       cobra.MinimumNArgs(0),
}

func init() {
	rootCmd.AddCommand(deploymentCmd)
	deploymentCmd.AddCommand(deploymentListCmd)
	deploymentListCmd.Flags().BoolVar(&bootOnly, "boot", false, "only show boot entry deployments, newest first")
	deploymentCmd.AddCommand(deploymentLatestCmd)
	deploymentLatestSubmitCmd.Flags().StringP("operation", "", "", "the deployment operation: [boot, test, switch]")
	deploymentCmd.AddCommand(deploymentLatestSubmitCmd)
	deploymentCmd.AddCommand(deploymentLatestSwitchCmd)
	deploymentCmd.AddCommand(deploymentRetentionList)
}
