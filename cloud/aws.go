package cloud

// import (
// 	"context"
// 	"encoding/json"
// 	"fmt"
// 	"time"

// 	awssdk "github.com/aws/aws-sdk-go-v2/aws"
// 	"github.com/aws/aws-sdk-go-v2/config"
// 	"github.com/aws/aws-sdk-go-v2/service/ec2"
// 	ec2types "github.com/aws/aws-sdk-go-v2/service/ec2/types"

// 	"go.temporal.io/sdk/activity"
// 	"go.temporal.io/sdk/client"
// 	"go.temporal.io/sdk/temporal"
// 	"go.temporal.io/sdk/worker"
// 	"go.temporal.io/sdk/workflow"
// )

// // vpcCIDRBlock is the IPv4 range assigned to every VPC this POC provisions.
// const vpcCIDRBlock = "10.0.0.0/16"

// // subnetCIDRBlock is the IPv4 range assigned to this POC's single public subnet.
// const subnetCIDRBlock = "10.0.1.0/24"

// type aws struct {
// 	name      string
// 	client    client.Client
// 	ec2Client *ec2.Client
// }

// // state threads resource IDs discovered by one activity to later activities in the same workflow; fields must stay exported so Temporal can serialize them across the activity boundary.
// type state struct {
// 	Name                    string `json:"name"`
// 	VpcID                   string `json:"vpcId"`
// 	IgwID                   string `json:"igwId"`
// 	SubnetID                string `json:"subnetId"`
// 	NatGatewayID            string `json:"natGatewayId"`
// 	NatGatewayAllocationID  string `json:"natGatewayAllocationId"`
// 	RouteTableID            string `json:"routeTableId"`
// 	RouteTableAssociationID string `json:"routeTableAssociationId"`
// }

// func newAWSCloud(name string, c client.Client, w worker.Worker) (*aws, error) {
// 	cfg, err := config.LoadDefaultConfig(context.Background())
// 	if err != nil {
// 		return nil, fmt.Errorf("unable to load aws config: %w", err)
// 	}

// 	cloud := &aws{
// 		name:      name,
// 		client:    c,
// 		ec2Client: ec2.NewFromConfig(cfg),
// 	}

// 	// register provision workflows and activities
// 	w.RegisterWorkflow(cloud.ProvisionAccount)
// 	w.RegisterActivity(cloud.provisionOrganization)

// 	w.RegisterWorkflow(cloud.ProvisionNetwork)
// 	w.RegisterActivity(cloud.provisionVPC)
// 	w.RegisterActivity(cloud.provisionIGW)
// 	w.RegisterActivity(cloud.provisionSubnet)
// 	w.RegisterActivity(cloud.provisionNAT)
// 	w.RegisterActivity(cloud.checkNATReady)
// 	w.RegisterActivity(cloud.provisionRouteTable)

// 	w.RegisterWorkflow(cloud.ProvisionApplications)
// 	w.RegisterActivity(cloud.provisionVirtualMachine)

// 	// register retire workflows and activities
// 	w.RegisterWorkflow(cloud.RetireAccount)
// 	w.RegisterActivity(cloud.retireOrganization)

// 	w.RegisterWorkflow(cloud.RetireNetwork)
// 	w.RegisterActivity(cloud.retireVPC)
// 	w.RegisterActivity(cloud.retireIGW)
// 	w.RegisterActivity(cloud.retireSubnet)
// 	w.RegisterActivity(cloud.retireNAT)
// 	w.RegisterActivity(cloud.retireRouteTable)

// 	w.RegisterWorkflow(cloud.RetireApplications)
// 	w.RegisterActivity(cloud.retireVirtualMachine)

// 	return cloud, nil
// }

// /*
// 	parent workflows
// */

// func (cloud *aws) ProvisionAccount(ctx workflow.Context, input WorkflowInput) (string, error) {
// 	logger := workflow.GetLogger(ctx)

// 	name := cloud.resolveName(input)

// 	// execute account provisioning activities
// 	accountResult, err := cloud.runActivities(ctx, "account", &state{Name: name}, cloud.ProvisionAccountActivities)
// 	if err != nil {
// 		logger.Error("account execution failure", "error", err)

// 		return accountResult, err
// 	}

// 	// execute network child workflow
// 	networkChild := workflow.ChildWorkflowOptions{
// 		WorkflowID: "aws-network",
// 	}
// 	ctx = workflow.WithChildOptions(ctx, networkChild)

// 	var networkResult string

// 	err = workflow.ExecuteChildWorkflow(ctx, cloud.ProvisionNetwork, WorkflowInput{Name: name}).Get(
// 		ctx,
// 		&networkResult,
// 	)
// 	if err != nil {
// 		logger.Error("network child execution failure", "error", err)

// 		return networkResult, err
// 	}

// 	logger.Info("network execution completed.", "result", networkResult)

// 	// execute application provisioning child workflow
// 	appChild := workflow.ChildWorkflowOptions{
// 		WorkflowID: "aws-app",
// 	}
// 	ctx = workflow.WithChildOptions(ctx, appChild)

// 	var appResult string

// 	err = workflow.ExecuteChildWorkflow(ctx, cloud.ProvisionApplications, WorkflowInput{Name: name}).Get(
// 		ctx,
// 		&appResult,
// 	)
// 	if err != nil {
// 		logger.Error("app child execution failure", "error", err)

// 		return appResult, err
// 	}

// 	logger.Info("application execution completed.", "result", appResult)

// 	// log and return
// 	logger.Info("account execution completed.", "result", appResult)

// 	return appResult, nil
// }

// // ProvisionNetwork provisions the vpc, igw, subnet, and nat gateway generically, then
// // waits for the nat gateway to become available before provisioning the route table,
// // since the default route it creates depends on the nat gateway being usable.
// func (cloud *aws) ProvisionNetwork(ctx workflow.Context, input WorkflowInput) (string, error) {
// 	s := &state{Name: cloud.resolveName(input)}

// 	if _, err := cloud.runActivities(ctx, "network", s, cloud.ProvisionNetworkActivities); err != nil {
// 		return "", err
// 	}

// 	if err := cloud.waitForNATReady(ctx, s); err != nil {
// 		return "", err
// 	}

// 	return cloud.runActivities(ctx, "network", s, cloud.provisionRouteTableActivities)
// }

// func (cloud *aws) ProvisionApplications(ctx workflow.Context, input WorkflowInput) (string, error) {
// 	return cloud.runActivities(ctx, "applications", &state{Name: cloud.resolveName(input)}, cloud.ProvisionApplicationActivities)
// }

// /*
// 	retirement workflows
// */

// func (cloud *aws) RetireApplications(ctx workflow.Context, input WorkflowInput) (string, error) {
// 	return cloud.runActivities(ctx, "applications", &state{Name: cloud.resolveName(input)}, cloud.RetireApplicationActivities)
// }

// func (cloud *aws) RetireNetwork(ctx workflow.Context, input WorkflowInput) (string, error) {
// 	return cloud.runActivities(ctx, "network", &state{Name: cloud.resolveName(input)}, cloud.RetireNetworkActivities)
// }

// func (cloud *aws) RetireAccount(ctx workflow.Context, input WorkflowInput) (string, error) {
// 	logger := workflow.GetLogger(ctx)

// 	name := cloud.resolveName(input)

// 	// execute application retirement child workflow
// 	appChild := workflow.ChildWorkflowOptions{
// 		WorkflowID: "aws-app",
// 	}
// 	ctx = workflow.WithChildOptions(ctx, appChild)

// 	var appResult string

// 	err := workflow.ExecuteChildWorkflow(ctx, cloud.RetireApplications, WorkflowInput{Name: name}).Get(
// 		ctx,
// 		&appResult,
// 	)
// 	if err != nil {
// 		logger.Error("app child execution failure", "error", err)

// 		return appResult, err
// 	}

// 	logger.Info("application execution completed.", "result", appResult)

// 	// execute network child workflow
// 	networkChild := workflow.ChildWorkflowOptions{
// 		WorkflowID: "aws-network",
// 	}
// 	ctx = workflow.WithChildOptions(ctx, networkChild)

// 	var networkResult string

// 	err = workflow.ExecuteChildWorkflow(ctx, cloud.RetireNetwork, WorkflowInput{Name: name}).Get(
// 		ctx,
// 		&networkResult,
// 	)
// 	if err != nil {
// 		logger.Error("network child execution failure", "error", err)

// 		return networkResult, err
// 	}

// 	logger.Info("network execution completed.", "result", networkResult)

// 	// execute account provisioning activities
// 	accountResult, err := cloud.runActivities(ctx, "account", &state{Name: name}, cloud.RetireAccountActivities)
// 	if err != nil {
// 		logger.Error("account execution failure", "error", err)

// 		return accountResult, err
// 	}

// 	// log and return
// 	logger.Info("account execution completed.", "result", appResult)

// 	return appResult, nil
// }

// /*
// 	child workflows
// */

// func (cloud *aws) ProvisionAccountActivities() []interface{} {
// 	return []interface{}{
// 		cloud.provisionOrganization,
// 	}
// }

// // ProvisionNetworkActivities excludes provisionRouteTable, which ProvisionNetwork runs
// // separately once waitForNATReady confirms the nat gateway is available.
// func (cloud *aws) ProvisionNetworkActivities() []interface{} {
// 	return []interface{}{
// 		cloud.provisionVPC,
// 		cloud.provisionIGW,
// 		cloud.provisionSubnet,
// 		cloud.provisionNAT,
// 	}
// }

// func (cloud *aws) provisionRouteTableActivities() []interface{} {
// 	return []interface{}{
// 		cloud.provisionRouteTable,
// 	}
// }

// func (cloud *aws) ProvisionApplicationActivities() []interface{} {
// 	return []interface{}{
// 		cloud.provisionVirtualMachine,
// 	}
// }

// func (cloud *aws) RetireApplicationActivities() []interface{} {
// 	return []interface{}{
// 		cloud.retireVirtualMachine,
// 	}
// }

// func (cloud *aws) RetireNetworkActivities() []interface{} {
// 	return []interface{}{
// 		cloud.retireRouteTable,
// 		cloud.retireNAT,
// 		cloud.retireSubnet,
// 		cloud.retireIGW,
// 		cloud.retireVPC,
// 	}
// }

// func (cloud *aws) RetireAccountActivities() []interface{} {
// 	return []interface{}{
// 		cloud.retireOrganization,
// 	}
// }

// /*
// 	provision activities
// */

// // account activities
// func (cloud *aws) provisionOrganization(ctx context.Context, s state) (state, error) {
// 	logger := activity.GetLogger(ctx)
// 	logger.Info("organization")

// 	return s, nil
// }

// // network activities
// func (cloud *aws) provisionVPC(ctx context.Context, s state) (state, error) {
// 	logger := activity.GetLogger(ctx)

// 	name := s.vpcName()

// 	logger.Info("vpc creation starting", "name", name)

// 	output, err := cloud.ec2Client.CreateVpc(ctx, &ec2.CreateVpcInput{
// 		CidrBlock: awssdk.String(vpcCIDRBlock),
// 		TagSpecifications: []ec2types.TagSpecification{
// 			{
// 				ResourceType: ec2types.ResourceTypeVpc,
// 				Tags: []ec2types.Tag{
// 					{
// 						Key:   awssdk.String("Name"),
// 						Value: awssdk.String(name),
// 					},
// 				},
// 			},
// 		},
// 	})
// 	if err != nil {
// 		return s, fmt.Errorf("unable to create vpc %q: %w", name, err)
// 	}

// 	s.VpcID = awssdk.ToString(output.Vpc.VpcId)

// 	logger.Info("vpc created", "vpcId", s.VpcID, "name", name)

// 	return s, nil
// }

// func (cloud *aws) provisionIGW(ctx context.Context, s state) (state, error) {
// 	logger := activity.GetLogger(ctx)

// 	if s.VpcID == "" {
// 		return s, fmt.Errorf("vpc id is required to provision an internet gateway")
// 	}

// 	name := s.igwName()

// 	logger.Info("igw creation starting", "name", name, "vpcId", s.VpcID)

// 	createOutput, err := cloud.ec2Client.CreateInternetGateway(ctx, &ec2.CreateInternetGatewayInput{
// 		TagSpecifications: []ec2types.TagSpecification{
// 			{
// 				ResourceType: ec2types.ResourceTypeInternetGateway,
// 				Tags: []ec2types.Tag{
// 					{
// 						Key:   awssdk.String("Name"),
// 						Value: awssdk.String(name),
// 					},
// 				},
// 			},
// 		},
// 	})
// 	if err != nil {
// 		return s, fmt.Errorf("unable to create internet gateway %q: %w", name, err)
// 	}

// 	s.IgwID = awssdk.ToString(createOutput.InternetGateway.InternetGatewayId)

// 	if _, err := cloud.ec2Client.AttachInternetGateway(ctx, &ec2.AttachInternetGatewayInput{
// 		InternetGatewayId: createOutput.InternetGateway.InternetGatewayId,
// 		VpcId:             awssdk.String(s.VpcID),
// 	}); err != nil {
// 		return s, fmt.Errorf("unable to attach internet gateway %q to vpc %q: %w", s.IgwID, s.VpcID, err)
// 	}

// 	logger.Info("igw created and attached", "igwId", s.IgwID, "vpcId", s.VpcID, "name", name)

// 	return s, nil
// }

// func (cloud *aws) provisionSubnet(ctx context.Context, s state) (state, error) {
// 	logger := activity.GetLogger(ctx)

// 	if s.VpcID == "" {
// 		return s, fmt.Errorf("vpc id is required to provision a subnet")
// 	}

// 	name := s.subnetName()

// 	logger.Info("subnet creation starting", "name", name, "vpcId", s.VpcID)

// 	output, err := cloud.ec2Client.CreateSubnet(ctx, &ec2.CreateSubnetInput{
// 		VpcId:     awssdk.String(s.VpcID),
// 		CidrBlock: awssdk.String(subnetCIDRBlock),
// 		TagSpecifications: []ec2types.TagSpecification{
// 			{
// 				ResourceType: ec2types.ResourceTypeSubnet,
// 				Tags: []ec2types.Tag{
// 					{
// 						Key:   awssdk.String("Name"),
// 						Value: awssdk.String(name),
// 					},
// 				},
// 			},
// 		},
// 	})
// 	if err != nil {
// 		return s, fmt.Errorf("unable to create subnet %q: %w", name, err)
// 	}

// 	s.SubnetID = awssdk.ToString(output.Subnet.SubnetId)

// 	// this poc has a single subnet, so it's marked public: instances launched into it
// 	// receive a public ip automatically.
// 	if _, err := cloud.ec2Client.ModifySubnetAttribute(ctx, &ec2.ModifySubnetAttributeInput{
// 		SubnetId:            awssdk.String(s.SubnetID),
// 		MapPublicIpOnLaunch: &ec2types.AttributeBooleanValue{Value: awssdk.Bool(true)},
// 	}); err != nil {
// 		return s, fmt.Errorf("unable to mark subnet %q as public: %w", s.SubnetID, err)
// 	}

// 	logger.Info("subnet created", "subnetId", s.SubnetID, "vpcId", s.VpcID, "name", name)

// 	return s, nil
// }

// func (cloud *aws) provisionNAT(ctx context.Context, s state) (state, error) {
// 	logger := activity.GetLogger(ctx)

// 	if s.SubnetID == "" {
// 		return s, fmt.Errorf("subnet id is required to provision a nat gateway")
// 	}

// 	name := s.natGatewayName()

// 	logger.Info("nat gateway eip allocation starting", "name", name)

// 	eipOutput, err := cloud.ec2Client.AllocateAddress(ctx, &ec2.AllocateAddressInput{
// 		Domain: ec2types.DomainTypeVpc,
// 		TagSpecifications: []ec2types.TagSpecification{
// 			{
// 				ResourceType: ec2types.ResourceTypeElasticIp,
// 				Tags: []ec2types.Tag{
// 					{
// 						Key:   awssdk.String("Name"),
// 						Value: awssdk.String(name),
// 					},
// 				},
// 			},
// 		},
// 	})
// 	if err != nil {
// 		return s, fmt.Errorf("unable to allocate elastic ip for nat gateway %q: %w", name, err)
// 	}

// 	s.NatGatewayAllocationID = awssdk.ToString(eipOutput.AllocationId)

// 	logger.Info("nat gateway creation starting", "name", name, "subnetId", s.SubnetID, "allocationId", s.NatGatewayAllocationID)

// 	natOutput, err := cloud.ec2Client.CreateNatGateway(ctx, &ec2.CreateNatGatewayInput{
// 		SubnetId:         awssdk.String(s.SubnetID),
// 		AllocationId:     awssdk.String(s.NatGatewayAllocationID),
// 		ConnectivityType: ec2types.ConnectivityTypePublic,
// 		TagSpecifications: []ec2types.TagSpecification{
// 			{
// 				ResourceType: ec2types.ResourceTypeNatgateway,
// 				Tags: []ec2types.Tag{
// 					{
// 						Key:   awssdk.String("Name"),
// 						Value: awssdk.String(name),
// 					},
// 				},
// 			},
// 		},
// 	})
// 	if err != nil {
// 		return s, fmt.Errorf("unable to create nat gateway %q: %w", name, err)
// 	}

// 	s.NatGatewayID = awssdk.ToString(natOutput.NatGateway.NatGatewayId)

// 	logger.Info("nat gateway creation requested", "natGatewayId", s.NatGatewayID, "name", name)

// 	return s, nil
// }

// // checkNATReady is polled by ProvisionNetwork's waitForNATReady phases; it fails until
// // the nat gateway created by provisionNAT reaches the available state.
// func (cloud *aws) checkNATReady(ctx context.Context, s state) (state, error) {
// 	logger := activity.GetLogger(ctx)

// 	if s.NatGatewayID == "" {
// 		return s, fmt.Errorf("nat gateway id is required to check readiness")
// 	}

// 	output, err := cloud.ec2Client.DescribeNatGateways(ctx, &ec2.DescribeNatGatewaysInput{
// 		NatGatewayIds: []string{s.NatGatewayID},
// 	})
// 	if err != nil {
// 		return s, fmt.Errorf("unable to describe nat gateway %q: %w", s.NatGatewayID, err)
// 	}

// 	if len(output.NatGateways) == 0 {
// 		return s, fmt.Errorf("nat gateway %q not found", s.NatGatewayID)
// 	}

// 	natState := output.NatGateways[0].State
// 	if natState != ec2types.NatGatewayStateAvailable {
// 		return s, fmt.Errorf("nat gateway %q not ready: state=%s", s.NatGatewayID, natState)
// 	}

// 	logger.Info("nat gateway ready", "natGatewayId", s.NatGatewayID)

// 	return s, nil
// }

// func (cloud *aws) provisionRouteTable(ctx context.Context, s state) (state, error) {
// 	logger := activity.GetLogger(ctx)

// 	if s.VpcID == "" || s.SubnetID == "" || s.NatGatewayID == "" {
// 		return s, fmt.Errorf("vpc, subnet, and nat gateway ids are required to provision a route table")
// 	}

// 	name := s.routeTableName()

// 	logger.Info("route table creation starting", "name", name, "vpcId", s.VpcID)

// 	output, err := cloud.ec2Client.CreateRouteTable(ctx, &ec2.CreateRouteTableInput{
// 		VpcId: awssdk.String(s.VpcID),
// 		TagSpecifications: []ec2types.TagSpecification{
// 			{
// 				ResourceType: ec2types.ResourceTypeRouteTable,
// 				Tags: []ec2types.Tag{
// 					{
// 						Key:   awssdk.String("Name"),
// 						Value: awssdk.String(name),
// 					},
// 				},
// 			},
// 		},
// 	})
// 	if err != nil {
// 		return s, fmt.Errorf("unable to create route table %q: %w", name, err)
// 	}

// 	s.RouteTableID = awssdk.ToString(output.RouteTable.RouteTableId)

// 	// the subnet is public, but its default route still targets the nat gateway per
// 	// this poc's requested network layout.
// 	if _, err := cloud.ec2Client.CreateRoute(ctx, &ec2.CreateRouteInput{
// 		RouteTableId:         awssdk.String(s.RouteTableID),
// 		DestinationCidrBlock: awssdk.String("0.0.0.0/0"),
// 		NatGatewayId:         awssdk.String(s.NatGatewayID),
// 	}); err != nil {
// 		return s, fmt.Errorf("unable to create default route via nat gateway %q on route table %q: %w", s.NatGatewayID, s.RouteTableID, err)
// 	}

// 	assocOutput, err := cloud.ec2Client.AssociateRouteTable(ctx, &ec2.AssociateRouteTableInput{
// 		RouteTableId: awssdk.String(s.RouteTableID),
// 		SubnetId:     awssdk.String(s.SubnetID),
// 	})
// 	if err != nil {
// 		return s, fmt.Errorf("unable to associate route table %q with subnet %q: %w", s.RouteTableID, s.SubnetID, err)
// 	}

// 	s.RouteTableAssociationID = awssdk.ToString(assocOutput.AssociationId)

// 	logger.Info("route table created", "routeTableId", s.RouteTableID, "subnetId", s.SubnetID, "natGatewayId", s.NatGatewayID, "name", name)

// 	return s, nil
// }

// // application activities
// func (cloud *aws) provisionVirtualMachine(ctx context.Context, s state) (state, error) {
// 	logger := activity.GetLogger(ctx)
// 	logger.Info("virual machine")

// 	return s, nil
// }

// /*
// 	retirement activities
// */

// // account activities
// func (cloud *aws) retireOrganization(ctx context.Context, s state) (state, error) {
// 	logger := activity.GetLogger(ctx)
// 	logger.Info("retire organization")

// 	return s, nil
// }

// // network activities
// func (cloud *aws) retireVPC(ctx context.Context, s state) (state, error) {
// 	logger := activity.GetLogger(ctx)

// 	name := s.vpcName()

// 	output, err := cloud.ec2Client.DescribeVpcs(ctx, &ec2.DescribeVpcsInput{
// 		Filters: []ec2types.Filter{
// 			{
// 				Name:   awssdk.String("tag:Name"),
// 				Values: []string{name},
// 			},
// 		},
// 	})
// 	if err != nil {
// 		return s, fmt.Errorf("unable to describe vpc %q: %w", name, err)
// 	}

// 	for _, vpc := range output.Vpcs {
// 		vpcID := awssdk.ToString(vpc.VpcId)

// 		if _, err := cloud.ec2Client.DeleteVpc(ctx, &ec2.DeleteVpcInput{
// 			VpcId: vpc.VpcId,
// 		}); err != nil {
// 			return s, fmt.Errorf("unable to delete vpc %q: %w", vpcID, err)
// 		}

// 		logger.Info("vpc deleted", "vpcId", vpcID, "name", name)
// 	}

// 	return s, nil
// }

// func (cloud *aws) retireIGW(ctx context.Context, s state) (state, error) {
// 	logger := activity.GetLogger(ctx)

// 	name := s.igwName()

// 	output, err := cloud.ec2Client.DescribeInternetGateways(ctx, &ec2.DescribeInternetGatewaysInput{
// 		Filters: []ec2types.Filter{
// 			{
// 				Name:   awssdk.String("tag:Name"),
// 				Values: []string{name},
// 			},
// 		},
// 	})
// 	if err != nil {
// 		return s, fmt.Errorf("unable to describe internet gateway %q: %w", name, err)
// 	}

// 	for _, igw := range output.InternetGateways {
// 		igwID := awssdk.ToString(igw.InternetGatewayId)

// 		// an igw is not detached automatically on delete, so every attachment must be detached first or the delete call fails with a dependency violation.
// 		for _, attachment := range igw.Attachments {
// 			vpcID := awssdk.ToString(attachment.VpcId)

// 			if _, err := cloud.ec2Client.DetachInternetGateway(ctx, &ec2.DetachInternetGatewayInput{
// 				InternetGatewayId: igw.InternetGatewayId,
// 				VpcId:             attachment.VpcId,
// 			}); err != nil {
// 				return s, fmt.Errorf("unable to detach internet gateway %q from vpc %q: %w", igwID, vpcID, err)
// 			}

// 			logger.Info("igw detached", "igwId", igwID, "vpcId", vpcID, "name", name)

// 			if s.VpcID == "" {
// 				s.VpcID = vpcID
// 			}
// 		}

// 		if _, err := cloud.ec2Client.DeleteInternetGateway(ctx, &ec2.DeleteInternetGatewayInput{
// 			InternetGatewayId: igw.InternetGatewayId,
// 		}); err != nil {
// 			return s, fmt.Errorf("unable to delete internet gateway %q: %w", igwID, err)
// 		}

// 		logger.Info("igw deleted", "igwId", igwID, "name", name)
// 	}

// 	return s, nil
// }

// func (cloud *aws) retireSubnet(ctx context.Context, s state) (state, error) {
// 	logger := activity.GetLogger(ctx)

// 	name := s.subnetName()

// 	output, err := cloud.ec2Client.DescribeSubnets(ctx, &ec2.DescribeSubnetsInput{
// 		Filters: []ec2types.Filter{
// 			{
// 				Name:   awssdk.String("tag:Name"),
// 				Values: []string{name},
// 			},
// 		},
// 	})
// 	if err != nil {
// 		return s, fmt.Errorf("unable to describe subnet %q: %w", name, err)
// 	}

// 	for _, subnet := range output.Subnets {
// 		subnetID := awssdk.ToString(subnet.SubnetId)

// 		if _, err := cloud.ec2Client.DeleteSubnet(ctx, &ec2.DeleteSubnetInput{
// 			SubnetId: subnet.SubnetId,
// 		}); err != nil {
// 			return s, fmt.Errorf("unable to delete subnet %q: %w", subnetID, err)
// 		}

// 		logger.Info("subnet deleted", "subnetId", subnetID, "name", name)
// 	}

// 	return s, nil
// }

// func (cloud *aws) retireNAT(ctx context.Context, s state) (state, error) {
// 	logger := activity.GetLogger(ctx)

// 	name := s.natGatewayName()

// 	output, err := cloud.ec2Client.DescribeNatGateways(ctx, &ec2.DescribeNatGatewaysInput{
// 		Filter: []ec2types.Filter{
// 			{
// 				Name:   awssdk.String("tag:Name"),
// 				Values: []string{name},
// 			},
// 		},
// 	})
// 	if err != nil {
// 		return s, fmt.Errorf("unable to describe nat gateway %q: %w", name, err)
// 	}

// 	for _, nat := range output.NatGateways {
// 		natID := awssdk.ToString(nat.NatGatewayId)

// 		if nat.State != ec2types.NatGatewayStateDeleted && nat.State != ec2types.NatGatewayStateDeleting {
// 			if _, err := cloud.ec2Client.DeleteNatGateway(ctx, &ec2.DeleteNatGatewayInput{
// 				NatGatewayId: nat.NatGatewayId,
// 			}); err != nil {
// 				return s, fmt.Errorf("unable to delete nat gateway %q: %w", natID, err)
// 			}

// 			logger.Info("nat gateway deletion requested", "natGatewayId", natID, "name", name)
// 		}

// 		// the elastic ip bound to a nat gateway is not released automatically, and can
// 		// only be released once the nat gateway has fully finished deleting; returning
// 		// an error here lets temporal's activity retry keep polling until it has.
// 		if nat.State != ec2types.NatGatewayStateDeleted {
// 			return s, fmt.Errorf("nat gateway %q not yet deleted: state=%s", natID, nat.State)
// 		}

// 		for _, address := range nat.NatGatewayAddresses {
// 			allocationID := awssdk.ToString(address.AllocationId)
// 			if allocationID == "" {
// 				continue
// 			}

// 			if _, err := cloud.ec2Client.ReleaseAddress(ctx, &ec2.ReleaseAddressInput{
// 				AllocationId: address.AllocationId,
// 			}); err != nil {
// 				return s, fmt.Errorf("unable to release elastic ip %q for nat gateway %q: %w", allocationID, natID, err)
// 			}

// 			logger.Info("elastic ip released", "allocationId", allocationID, "natGatewayId", natID, "name", name)
// 		}
// 	}

// 	return s, nil
// }

// func (cloud *aws) retireRouteTable(ctx context.Context, s state) (state, error) {
// 	logger := activity.GetLogger(ctx)

// 	name := s.routeTableName()

// 	output, err := cloud.ec2Client.DescribeRouteTables(ctx, &ec2.DescribeRouteTablesInput{
// 		Filters: []ec2types.Filter{
// 			{
// 				Name:   awssdk.String("tag:Name"),
// 				Values: []string{name},
// 			},
// 		},
// 	})
// 	if err != nil {
// 		return s, fmt.Errorf("unable to describe route table %q: %w", name, err)
// 	}

// 	for _, rt := range output.RouteTables {
// 		rtID := awssdk.ToString(rt.RouteTableId)

// 		for _, assoc := range rt.Associations {
// 			if awssdk.ToBool(assoc.Main) {
// 				continue
// 			}

// 			assocID := awssdk.ToString(assoc.RouteTableAssociationId)

// 			if _, err := cloud.ec2Client.DisassociateRouteTable(ctx, &ec2.DisassociateRouteTableInput{
// 				AssociationId: assoc.RouteTableAssociationId,
// 			}); err != nil {
// 				return s, fmt.Errorf("unable to disassociate route table %q association %q: %w", rtID, assocID, err)
// 			}

// 			logger.Info("route table disassociated", "routeTableId", rtID, "associationId", assocID, "name", name)
// 		}

// 		if _, err := cloud.ec2Client.DeleteRouteTable(ctx, &ec2.DeleteRouteTableInput{
// 			RouteTableId: rt.RouteTableId,
// 		}); err != nil {
// 			return s, fmt.Errorf("unable to delete route table %q: %w", rtID, err)
// 		}

// 		logger.Info("route table deleted", "routeTableId", rtID, "name", name)
// 	}

// 	return s, nil
// }

// // application activities
// func (cloud *aws) retireVirtualMachine(ctx context.Context, s state) (state, error) {
// 	logger := activity.GetLogger(ctx)
// 	logger.Info("retire virtual machine")

// 	return s, nil
// }

// /*
// 	reusable functions for generic synchronous type workflows
// */

// // resolveName returns the workflow input's cloud name override, if given, falling back
// // to the name this worker was started with.
// func (cloud *aws) resolveName(input WorkflowInput) string {
// 	if input.Name != "" {
// 		return input.Name
// 	}

// 	return cloud.name
// }

// // vpcName returns the Name tag used to both create and look up this cloud's VPC.
// func (s state) vpcName() string {
// 	return fmt.Sprintf("%s-vpc", s.Name)
// }

// // igwName returns the Name tag used to both create and look up this cloud's internet gateway.
// func (s state) igwName() string {
// 	return fmt.Sprintf("%s-igw", s.Name)
// }

// // subnetName returns the Name tag used to both create and look up this cloud's public subnet.
// func (s state) subnetName() string {
// 	return fmt.Sprintf("%s-subnet-public", s.Name)
// }

// // natGatewayName returns the Name tag used to both create and look up this cloud's nat gateway and its elastic ip.
// func (s state) natGatewayName() string {
// 	return fmt.Sprintf("%s-natgw", s.Name)
// }

// // routeTableName returns the Name tag used to both create and look up this cloud's route table.
// func (s state) routeTableName() string {
// 	return fmt.Sprintf("%s-rt-public", s.Name)
// }

// // waitForNATReady polls checkNATReady using Temporal's fast/slow retry pattern: an
// // aggressive, bounded phase for the common case, falling back to a patient, unbounded
// // phase since nat gateways can take several minutes to become available.
// // https://docs.temporal.io/design-patterns/fast-slow-retries?language=go
// func (cloud *aws) waitForNATReady(ctx workflow.Context, s *state) error {
// 	logger := workflow.GetLogger(ctx)

// 	fastCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
// 		StartToCloseTimeout: 30 * time.Second,
// 		RetryPolicy: &temporal.RetryPolicy{
// 			InitialInterval:    time.Second,
// 			BackoffCoefficient: 1.5,
// 			MaximumInterval:    30 * time.Second,
// 			MaximumAttempts:    10,
// 		},
// 	})

// 	err := workflow.ExecuteActivity(fastCtx, cloud.checkNATReady, *s).Get(fastCtx, s)
// 	if err == nil {
// 		return nil
// 	}

// 	logger.Warn("nat gateway not ready after fast retries, switching to slow retry phase", "natGatewayId", s.NatGatewayID, "error", err)

// 	slowCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
// 		StartToCloseTimeout: 30 * time.Second,
// 		RetryPolicy: &temporal.RetryPolicy{
// 			InitialInterval:    5 * time.Minute,
// 			BackoffCoefficient: 1.0,
// 		},
// 	})

// 	return workflow.ExecuteActivity(slowCtx, cloud.checkNATReady, *s).Get(slowCtx, s)
// }

// type activityFunc func() []interface{}

// func (cloud *aws) runActivities(ctx workflow.Context, workflowName string, s *state, activities ...activityFunc) (string, error) {
// 	logger := workflow.GetLogger(ctx)

// 	logger.Info("started provisioning",
// 		"name", cloud.name,
// 		"workflow", workflowName,
// 	)

// 	// set the activity options
// 	activityOptions := workflow.ActivityOptions{
// 		StartToCloseTimeout: 3600 * time.Second,
// 	}
// 	ctx = workflow.WithActivityOptions(ctx, activityOptions)

// 	for _, activityGroup := range activities {
// 		for _, act := range activityGroup() {
// 			if err := workflow.ExecuteActivity(ctx, act, *s).Get(ctx, s); err != nil {
// 				logger.Error("error in activity execution", "error", err)

// 				return "", err
// 			}
// 		}
// 	}

// 	result, err := json.Marshal(s)
// 	if err != nil {
// 		return "", fmt.Errorf("unable to marshal workflow state: %w", err)
// 	}

// 	logger.Info("finished provisioning",
// 		"result", string(result),
// 		"name", cloud.name,
// 		"workflow", workflowName,
// 	)

// 	return string(result), nil
// }
