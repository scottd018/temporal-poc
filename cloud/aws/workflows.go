package aws

import (
	"fmt"
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

func (cloud *aws) ProvisionAccount(ctx workflow.Context, input State) (State, error) {
	logger := workflow.GetLogger(ctx)

	s := input
	s.Name = cloud.resolveName(input)

	// execute account provisioning activities

	// this sets the retry policy to try for a maximum of 3 attempts.  in the provision account
	// workflow we purposefully simulate a couple of failures and continue before the retry
	// maximum attempts are exhausted.
	activityOptions := &workflow.ActivityOptions{
		StartToCloseTimeout: 3600 * time.Second,
		RetryPolicy: &temporal.RetryPolicy{
			MaximumAttempts:    3,
			InitialInterval:    5 * time.Second,
			BackoffCoefficient: 1.5,
		},
	}

	accountResult, err := cloud.runActivities(
		ctx,
		"account",
		&s,
		activityOptions,
		cloud.ProvisionAccountActivities,
	)
	if err != nil {
		logger.Error("account execution failure", "error", err)

		return accountResult, err
	}

	s = accountResult

	// execute network child workflow
	networkChild := workflow.ChildWorkflowOptions{
		WorkflowID: "aws-network",
	}
	ctx = workflow.WithChildOptions(ctx, networkChild)

	var networkResult State

	err = workflow.ExecuteChildWorkflow(ctx, cloud.ProvisionNetwork, s).Get(
		ctx,
		&networkResult,
	)
	if err != nil {
		logger.Error("network child execution failure", "error", err)

		return networkResult, err
	}

	s = networkResult

	logger.Info("network execution completed.", "result", networkResult)

	// execute application provisioning child workflow
	appChild := workflow.ChildWorkflowOptions{
		WorkflowID: "aws-app",
	}
	ctx = workflow.WithChildOptions(ctx, appChild)

	var appResult State

	err = workflow.ExecuteChildWorkflow(ctx, cloud.ProvisionApplications, s).Get(
		ctx,
		&appResult,
	)
	if err != nil {
		logger.Error("app child execution failure", "error", err)

		return appResult, err
	}

	logger.Info("application execution completed.", "result", appResult)

	// log and return
	logger.Info("account execution completed.", "result", appResult)

	return appResult, nil
}

// ProvisionNetwork provisions the vpc, igw, subnet, and nat gateway generically, then
// waits for the nat gateway to become available before provisioning the route table,
// since the default route it creates depends on the nat gateway being usable.
func (cloud *aws) ProvisionNetwork(ctx workflow.Context, input State) (State, error) {
	s := input
	s.Name = cloud.resolveName(input)

	result, err := cloud.runActivities(ctx, "network", &s, nil, cloud.ProvisionNetworkActivities)
	if err != nil {
		return result, err
	}

	s = result

	if err := cloud.waitForNATReady(ctx, &s); err != nil {
		return s, err
	}

	return cloud.runActivities(ctx, "network", &s, nil, cloud.provisionRouteTableActivities)
}

func (cloud *aws) ProvisionApplications(ctx workflow.Context, input State) (State, error) {
	s := input
	s.Name = cloud.resolveName(input)

	return cloud.runActivities(
		ctx,
		"applications",
		&s,
		nil,
		cloud.ProvisionApplicationActivities,
	)
}

/*
	retirement workflows
*/

type Approval struct {
	Approved bool   `json:"approved"`
	Reason   string `json:"reason"`
}

func (cloud *aws) RetireAccount(ctx workflow.Context, input State) (State, error) {
	logger := workflow.GetLogger(ctx)

	s := input
	s.Name = cloud.resolveName(input)

	// wait for approval
	var approval *Approval
	status := "PENDING"

	// Query handler: expose current status without mutating state
	err := workflow.SetQueryHandler(ctx, "getStatus", func() (string, error) {
		return status, nil
	})
	if err != nil {
		return s, err
	}

	// Receive the approval signal in a goroutine
	workflow.Go(ctx, func(ctx workflow.Context) {
		signalChan := workflow.GetSignalChannel(ctx, "submitApproval")
		signalChan.Receive(ctx, &approval)
	})

	// Block until the signal sets approvalData, or time out (ok=false)
	timeout := 10 * time.Minute
	_, err = workflow.AwaitWithTimeout(ctx, timeout, func() bool {
		return approval != nil
	})
	if err != nil {
		return s, err
	}

	if !approval.Approved {
		logger.Warn("Request not approved", "reason", approval.Reason)

		s.Message = fmt.Sprintf("request not approved for reason: %s", approval.Reason)

		return s, nil
	}

	// execute application retirement child workflow
	appChild := workflow.ChildWorkflowOptions{
		WorkflowID: "aws-app",
	}
	ctx = workflow.WithChildOptions(ctx, appChild)

	var appResult State

	err = workflow.ExecuteChildWorkflow(ctx, cloud.RetireApplications, s).Get(
		ctx,
		&appResult,
	)
	if err != nil {
		logger.Error("app child execution failure", "error", err)

		return appResult, err
	}

	s = appResult

	logger.Info("application execution completed.", "result", appResult)

	// execute network child workflow
	networkChild := workflow.ChildWorkflowOptions{
		WorkflowID: "aws-network",
	}
	ctx = workflow.WithChildOptions(ctx, networkChild)

	var networkResult State

	err = workflow.ExecuteChildWorkflow(ctx, cloud.RetireNetwork, s).Get(
		ctx,
		&networkResult,
	)
	if err != nil {
		logger.Error("network child execution failure", "error", err)

		return networkResult, err
	}

	s = networkResult

	logger.Info("network execution completed.", "result", networkResult)

	// execute account provisioning activities
	accountResult, err := cloud.runActivities(ctx, "account", &s, nil, cloud.RetireAccountActivities)
	if err != nil {
		logger.Error("account execution failure", "error", err)

		return accountResult, err
	}

	// log and return
	logger.Info("account execution completed.", "result", accountResult)

	return accountResult, nil
}

func (cloud *aws) RetireApplications(ctx workflow.Context, input State) (State, error) {
	s := input
	s.Name = cloud.resolveName(input)

	return cloud.runActivities(
		ctx,
		"applications",
		&s,
		nil,
		cloud.RetireApplicationActivities,
	)
}

func (cloud *aws) RetireNetwork(ctx workflow.Context, input State) (State, error) {
	s := input
	s.Name = cloud.resolveName(input)

	return cloud.runActivities(
		ctx,
		"network",
		&s,
		nil,
		cloud.RetireNetworkActivities,
	)
}

/*
	child workflows
*/

func (cloud *aws) ProvisionAccountActivities() [][]interface{} {
	return [][]interface{}{
		{cloud.provisionOrganization},
		{cloud.provisionAccount},
		{cloud.waitForAccountReady},
		{cloud.assumeAccountRole},
	}
}

// ProvisionNetworkActivities excludes the route tables, which ProvisionNetwork runs
// separately once waitForNATReady confirms the nat gateway is available. The public and
// private subnets only depend on the vpc, so they run in parallel; provisionIGW and
// provisionNAT then run in parallel since neither depends on the other (provisionNAT
// depends on the public subnet, which is already provisioned by this point).
func (cloud *aws) ProvisionNetworkActivities() [][]interface{} {
	return [][]interface{}{
		{cloud.provisionVPC},
		{cloud.provisionPublicSubnet, cloud.provisionPrivateSubnet},
		{cloud.provisionIGW, cloud.provisionNAT},
	}
}

// provisionRouteTableActivities runs the public and private route tables in parallel:
// neither depends on the other, only on resources already provisioned by this point.
func (cloud *aws) provisionRouteTableActivities() [][]interface{} {
	return [][]interface{}{
		{cloud.provisionPublicRouteTable, cloud.provisionPrivateRouteTable},
	}
}

func (cloud *aws) ProvisionApplicationActivities() [][]interface{} {
	return [][]interface{}{
		{cloud.provisionVirtualMachine},
		{cloud.waitForVirtualMachineReady},
	}
}

func (cloud *aws) RetireApplicationActivities() [][]interface{} {
	return [][]interface{}{
		{cloud.retireVirtualMachine},
		{cloud.waitForVirtualMachineTerminated},
	}
}

func (cloud *aws) RetireNetworkActivities() [][]interface{} {
	return [][]interface{}{
		{cloud.retirePublicRouteTable},
		{cloud.retirePrivateRouteTable},
		{cloud.retireNAT},
		{cloud.retirePublicSubnet},
		{cloud.retirePrivateSubnet},
		{cloud.retireIGW},
		{cloud.retireVPC},
	}
}

func (cloud *aws) RetireAccountActivities() [][]interface{} {
	return [][]interface{}{
		{cloud.retireAccount},
		{cloud.retireOrganization},
	}
}
