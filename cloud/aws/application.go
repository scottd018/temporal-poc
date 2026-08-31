package aws

import (
	"context"
	"fmt"
	"time"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	ec2types "github.com/aws/aws-sdk-go-v2/service/ec2/types"
	"go.temporal.io/sdk/activity"
)

// virtualMachineAMI is a real Amazon Linux 2023 (x86_64) AMI id from LocalStack/moto's
// seeded us-east-1 data (moto validates RunInstances against its own known AMIs, so an
// arbitrary id fails with InvalidAMIID.NotFound). Swap this for a real, current AMI id
// when targeting actual AWS instead of LocalStack.
const virtualMachineAMI = "ami-08bc385c9fc5afc94"

// provisionVirtualMachine runs the logic to provision a virutal machine.
func (cloud *aws) provisionVirtualMachine(ctx context.Context, s State) (State, error) {
	logger := activity.GetLogger(ctx)

	if s.PrivateSubnetID == "" {
		return s, fmt.Errorf("private subnet id is required to provision a virtual machine")
	}

	name := s.vmName()
	s.InstanceName = name

	logger.Info("virtual machine creation starting", "name", name, "subnetId", s.PrivateSubnetID)

	output, err := cloud.ec2Client.RunInstances(ctx, &ec2.RunInstancesInput{
		ImageId:      awssdk.String(virtualMachineAMI),
		InstanceType: ec2types.InstanceTypeT2Micro,
		MinCount:     awssdk.Int32(1),
		MaxCount:     awssdk.Int32(1),
		SubnetId:     awssdk.String(s.PrivateSubnetID),
		TagSpecifications: []ec2types.TagSpecification{
			{
				ResourceType: ec2types.ResourceTypeInstance,
				Tags: []ec2types.Tag{
					{
						Key:   awssdk.String("Name"),
						Value: awssdk.String(name),
					},
				},
			},
		},
	})
	if err != nil {
		return s, fmt.Errorf("unable to run virtual machine %q: %w", name, err)
	}

	if len(output.Instances) == 0 {
		return s, fmt.Errorf("no instances returned for virtual machine %q", name)
	}

	s.InstanceID = awssdk.ToString(output.Instances[0].InstanceId)

	logger.Info("virtual machine created", "instanceId", s.InstanceID, "name", name)

	return s, nil
}

// waitForVirtualMachineReady is polled after provisionVirtualMachine.
func (cloud *aws) waitForVirtualMachineReady(ctx context.Context, s State) (State, error) {
	return cloud.waitForVirtualMachineState(ctx, s, ec2types.InstanceStateNameRunning)
}

// retireVirtualMachine runs the logic to retire a virtual machine. This poc expects at
// most one virtual machine per cloud, so only the first matching instance is tracked.
func (cloud *aws) retireVirtualMachine(ctx context.Context, s State) (State, error) {
	logger := activity.GetLogger(ctx)

	name := s.vmName()
	s.InstanceName = name

	output, err := cloud.ec2Client.DescribeInstances(ctx, &ec2.DescribeInstancesInput{
		Filters: []ec2types.Filter{
			{
				Name:   awssdk.String("tag:Name"),
				Values: []string{name},
			},
			{
				Name:   awssdk.String("instance-state-name"),
				Values: []string{"pending", "running", "stopping", "stopped"},
			},
		},
	})
	if err != nil {
		return s, fmt.Errorf("unable to describe virtual machine %q: %w", name, err)
	}

	var instanceIDs []string
	for _, reservation := range output.Reservations {
		for _, instance := range reservation.Instances {
			instanceIDs = append(instanceIDs, awssdk.ToString(instance.InstanceId))
		}
	}

	if len(instanceIDs) == 0 {
		return s, nil
	}

	if _, err := cloud.ec2Client.TerminateInstances(ctx, &ec2.TerminateInstancesInput{
		InstanceIds: instanceIDs,
	}); err != nil {
		return s, fmt.Errorf("unable to terminate virtual machine %q: %w", name, err)
	}

	s.InstanceID = instanceIDs[0]

	logger.Info("virtual machine termination requested", "instanceIds", instanceIDs, "name", name)

	return s, nil
}

// waitForVirtualMachineTerminated is polled after retireVirtualMachine. If
// retireVirtualMachine found no matching instance, s.InstanceID is empty and there's
// nothing to wait for.
func (cloud *aws) waitForVirtualMachineTerminated(ctx context.Context, s State) (State, error) {
	if s.InstanceID == "" {
		return s, nil
	}

	return cloud.waitForVirtualMachineState(ctx, s, ec2types.InstanceStateNameTerminated)
}

// waitForVirtualMachineState polls the instance until it reaches the desired state,
// returning an error until it does so Temporal's activity retry keeps polling.
func (cloud *aws) waitForVirtualMachineState(ctx context.Context, s State, desired ec2types.InstanceStateName) (State, error) {
	logger := activity.GetLogger(ctx)

	// NOTE: this is only to simulate waiting for a readiness state in the temporal UI.  It
	// is not wise nor desirable in a real scenario.
	time.Sleep(10 * time.Second)

	if s.InstanceID == "" {
		return s, fmt.Errorf("instance id is required to check state")
	}

	output, err := cloud.ec2Client.DescribeInstances(ctx, &ec2.DescribeInstancesInput{
		InstanceIds: []string{s.InstanceID},
	})
	if err != nil {
		return s, fmt.Errorf("unable to describe instance %q: %w", s.InstanceID, err)
	}

	if len(output.Reservations) == 0 || len(output.Reservations[0].Instances) == 0 {
		return s, fmt.Errorf("instance %q not found", s.InstanceID)
	}

	instanceState := output.Reservations[0].Instances[0].State.Name
	if instanceState != desired {
		return s, fmt.Errorf("instance %q not in state %q: state=%s", s.InstanceID, desired, instanceState)
	}

	logger.Info("virtual machine reached desired state", "instanceId", s.InstanceID, "name", s.InstanceName, "state", desired)

	return s, nil
}
