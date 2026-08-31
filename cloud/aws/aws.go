package aws

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
)

type aws struct {
	name      string
	client    client.Client
	ec2Client *ec2.Client
}

// NewCloud returns a new instance of an AWS cloud that pre-registers its workflow.
func NewCloud(name string, c client.Client, w worker.Worker) (*aws, error) {
	cfg, err := config.LoadDefaultConfig(context.Background())
	if err != nil {
		return nil, fmt.Errorf("unable to load aws config: %w", err)
	}

	cloud := &aws{
		name:      name,
		client:    c,
		ec2Client: ec2.NewFromConfig(cfg),
	}

	// register provision workflows and activities
	w.RegisterWorkflow(cloud.ProvisionAccount)
	w.RegisterActivity(cloud.provisionOrganization)
	w.RegisterActivity(cloud.provisionAccount)
	w.RegisterActivity(cloud.waitForAccountReady)
	w.RegisterActivity(cloud.assumeAccountRole)

	w.RegisterWorkflow(cloud.ProvisionNetwork)
	w.RegisterActivity(cloud.provisionVPC)
	w.RegisterActivity(cloud.provisionIGW)
	w.RegisterActivity(cloud.provisionPublicSubnet)
	w.RegisterActivity(cloud.provisionPrivateSubnet)
	w.RegisterActivity(cloud.provisionNAT)
	w.RegisterActivity(cloud.checkNATReady)
	w.RegisterActivity(cloud.provisionPublicRouteTable)
	w.RegisterActivity(cloud.provisionPrivateRouteTable)

	w.RegisterWorkflow(cloud.ProvisionApplications)
	w.RegisterActivity(cloud.provisionVirtualMachine)
	w.RegisterActivity(cloud.waitForVirtualMachineReady)

	// register retire workflows and activities
	w.RegisterWorkflow(cloud.RetireAccount)
	w.RegisterActivity(cloud.retireAccount)
	w.RegisterActivity(cloud.retireOrganization)

	w.RegisterWorkflow(cloud.RetireNetwork)
	w.RegisterActivity(cloud.retireVPC)
	w.RegisterActivity(cloud.retireIGW)
	w.RegisterActivity(cloud.retirePublicSubnet)
	w.RegisterActivity(cloud.retirePrivateSubnet)
	w.RegisterActivity(cloud.retireNAT)
	w.RegisterActivity(cloud.retirePublicRouteTable)
	w.RegisterActivity(cloud.retirePrivateRouteTable)

	w.RegisterWorkflow(cloud.RetireApplications)
	w.RegisterActivity(cloud.retireVirtualMachine)
	w.RegisterActivity(cloud.waitForVirtualMachineTerminated)

	return cloud, nil
}

// activityFunc returns the activities for one workflow phase, grouped into sequential
// batches: activities within a batch run in parallel, and each batch only starts once
// the previous one has fully completed.
type activityFunc func() [][]interface{}

func (cloud *aws) runActivities(
	ctx workflow.Context,
	workflowName string,
	s *State,
	opts *workflow.ActivityOptions,
	activities ...activityFunc,
) (State, error) {
	logger := workflow.GetLogger(ctx)

	logger.Info("started provisioning",
		"name", s.Name,
		"workflow", workflowName,
	)

	// set the activity options.  default to a sane set of options if
	// no external activity options are provided.
	activityOptions := opts
	if opts == nil {
		activityOptions = &workflow.ActivityOptions{
			StartToCloseTimeout: 3600 * time.Second,
		}
	}

	ctx = workflow.WithActivityOptions(ctx, *activityOptions)

	for _, provider := range activities {
		for _, batch := range provider() {
			futures := make([]workflow.Future, len(batch))
			for i, act := range batch {
				futures[i] = workflow.ExecuteActivity(ctx, act, *s)
			}

			// wait for every activity in the batch regardless of individual failures, so
			// state from every activity that succeeded is captured before the workflow
			// reports the batch as failed.
			var batchErr error
			for _, f := range futures {
				var result State
				if err := f.Get(ctx, &result); err != nil {
					batchErr = errors.Join(batchErr, err)

					continue
				}

				s.merge(result)
			}

			if batchErr != nil {
				logger.Error("error in activity execution", "error", batchErr)

				return *s, batchErr
			}
		}
	}

	logger.Info("finished provisioning",
		"name", s.Name,
		"workflow", workflowName,
	)

	return *s, nil
}

// resolveName returns the workflow input's cloud name override, if given, falling back
// to the name this worker was started with.
func (cloud *aws) resolveName(input State) string {
	if input.Name != "" {
		return input.Name
	}

	return cloud.name
}

// vpcName returns the Name tag used to both create and look up this cloud's VPC.
func (s State) vpcName() string {
	return fmt.Sprintf("%s-vpc", s.Name)
}

// igwName returns the Name tag used to both create and look up this cloud's internet gateway.
func (s State) igwName() string {
	return fmt.Sprintf("%s-igw", s.Name)
}

// subnetName returns the Name tag used to both create and look up this cloud's subnet of
// the given kind ("public" or "private").
func (s State) subnetName(kind string) string {
	return fmt.Sprintf("%s-subnet-%s", s.Name, kind)
}

// natGatewayName returns the Name tag used to both create and look up this cloud's nat gateway and its elastic ip.
func (s State) natGatewayName() string {
	return fmt.Sprintf("%s-natgw", s.Name)
}

// routeTableName returns the Name tag used to both create and look up this cloud's route
// table of the given kind ("public" or "private").
func (s State) routeTableName(kind string) string {
	return fmt.Sprintf("%s-rt-%s", s.Name, kind)
}

// vmName returns the Name tag used to both create and look up this cloud's virtual machine.
func (s State) vmName() string {
	return fmt.Sprintf("%s-vm", s.Name)
}
