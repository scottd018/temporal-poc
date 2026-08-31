package aws

import (
	"context"
	"errors"
	"fmt"
	"time"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	ec2types "github.com/aws/aws-sdk-go-v2/service/ec2/types"
	"github.com/aws/smithy-go"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

// vpcCIDRBlock is the IPv4 range assigned to every VPC this POC provisions.
const vpcCIDRBlock = "10.0.0.0/16"

// publicSubnetCIDRBlock is the IPv4 range assigned to this POC's public subnet.
const publicSubnetCIDRBlock = "10.0.1.0/24"

// privateSubnetCIDRBlock is the IPv4 range assigned to this POC's private subnet.
const privateSubnetCIDRBlock = "10.0.2.0/24"

//
// provision activities
//

// provisionVPC runs the provision logic for an AWS VPC.
func (cloud *aws) provisionVPC(ctx context.Context, s State) (State, error) {
	logger := activity.GetLogger(ctx)

	name := s.vpcName()
	s.VpcName = name

	logger.Info("vpc creation starting", "name", name)

	output, err := cloud.ec2Client.CreateVpc(ctx, &ec2.CreateVpcInput{
		CidrBlock: awssdk.String(vpcCIDRBlock),
		TagSpecifications: []ec2types.TagSpecification{
			{
				ResourceType: ec2types.ResourceTypeVpc,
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
		return s, fmt.Errorf("unable to create vpc %q: %w", name, err)
	}

	s.VpcID = awssdk.ToString(output.Vpc.VpcId)

	logger.Info("vpc created", "vpcId", s.VpcID, "name", name)

	return s, nil
}

// provisionIGW runs the provisioning logic for an AWS internet gateway.
func (cloud *aws) provisionIGW(ctx context.Context, s State) (State, error) {
	logger := activity.GetLogger(ctx)

	if s.VpcID == "" {
		return s, fmt.Errorf("vpc id is required to provision an internet gateway")
	}

	name := s.igwName()
	s.IgwName = name

	logger.Info("igw creation starting", "name", name, "vpcId", s.VpcID)

	createOutput, err := cloud.ec2Client.CreateInternetGateway(ctx, &ec2.CreateInternetGatewayInput{
		TagSpecifications: []ec2types.TagSpecification{
			{
				ResourceType: ec2types.ResourceTypeInternetGateway,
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
		return s, fmt.Errorf("unable to create internet gateway %q: %w", name, err)
	}

	s.IgwID = awssdk.ToString(createOutput.InternetGateway.InternetGatewayId)

	if _, err := cloud.ec2Client.AttachInternetGateway(ctx, &ec2.AttachInternetGatewayInput{
		InternetGatewayId: createOutput.InternetGateway.InternetGatewayId,
		VpcId:             awssdk.String(s.VpcID),
	}); err != nil {
		return s, fmt.Errorf("unable to attach internet gateway %q to vpc %q: %w", s.IgwID, s.VpcID, err)
	}

	logger.Info("igw created and attached", "igwId", s.IgwID, "vpcId", s.VpcID, "name", name)

	return s, nil
}

// provisionNAT runs the provisioning logic for provisioning a NAT GW.
func (cloud *aws) provisionNAT(ctx context.Context, s State) (State, error) {
	logger := activity.GetLogger(ctx)

	if s.PublicSubnetID == "" {
		return s, fmt.Errorf("public subnet id is required to provision a nat gateway")
	}

	name := s.natGatewayName()
	s.NatGatewayName = name

	logger.Info("nat gateway eip allocation starting", "name", name)

	eipOutput, err := cloud.ec2Client.AllocateAddress(ctx, &ec2.AllocateAddressInput{
		Domain: ec2types.DomainTypeVpc,
		TagSpecifications: []ec2types.TagSpecification{
			{
				ResourceType: ec2types.ResourceTypeElasticIp,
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
		return s, fmt.Errorf("unable to allocate elastic ip for nat gateway %q: %w", name, err)
	}

	s.NatGatewayAllocationID = awssdk.ToString(eipOutput.AllocationId)

	logger.Info("nat gateway creation starting", "name", name, "subnetId", s.PublicSubnetID, "allocationId", s.NatGatewayAllocationID)

	natOutput, err := cloud.ec2Client.CreateNatGateway(ctx, &ec2.CreateNatGatewayInput{
		SubnetId:         awssdk.String(s.PublicSubnetID),
		AllocationId:     awssdk.String(s.NatGatewayAllocationID),
		ConnectivityType: ec2types.ConnectivityTypePublic,
		TagSpecifications: []ec2types.TagSpecification{
			{
				ResourceType: ec2types.ResourceTypeNatgateway,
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
		return s, fmt.Errorf("unable to create nat gateway %q: %w", name, err)
	}

	s.NatGatewayID = awssdk.ToString(natOutput.NatGateway.NatGatewayId)

	logger.Info("nat gateway creation requested", "natGatewayId", s.NatGatewayID, "name", name)

	return s, nil
}

// checkNATReady is polled by ProvisionNetwork's waitForNATReady phases; it fails until
// the nat gateway created by provisionNAT reaches the available state.
func (cloud *aws) checkNATReady(ctx context.Context, s State) (State, error) {
	logger := activity.GetLogger(ctx)

	if s.NatGatewayID == "" {
		return s, fmt.Errorf("nat gateway id is required to check readiness")
	}

	output, err := cloud.ec2Client.DescribeNatGateways(ctx, &ec2.DescribeNatGatewaysInput{
		NatGatewayIds: []string{s.NatGatewayID},
	})
	if err != nil {
		return s, fmt.Errorf("unable to describe nat gateway %q: %w", s.NatGatewayID, err)
	}

	if len(output.NatGateways) == 0 {
		return s, fmt.Errorf("nat gateway %q not found", s.NatGatewayID)
	}

	natState := output.NatGateways[0].State
	if natState != ec2types.NatGatewayStateAvailable {
		return s, fmt.Errorf("nat gateway %q not ready: state=%s", s.NatGatewayID, natState)
	}

	logger.Info("nat gateway ready", "natGatewayId", s.NatGatewayID)

	return s, nil
}

// waitForNATReady polls checkNATReady using Temporal's fast/slow retry pattern: an
// aggressive, bounded phase for the common case, falling back to a patient, unbounded
// phase since nat gateways can take several minutes to become available.
// https://docs.temporal.io/design-patterns/fast-slow-retries?language=go
func (cloud *aws) waitForNATReady(ctx workflow.Context, s *State) error {
	logger := workflow.GetLogger(ctx)

	fastCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: 30 * time.Second,
		RetryPolicy: &temporal.RetryPolicy{
			InitialInterval:    time.Second,
			BackoffCoefficient: 1.5,
			MaximumInterval:    30 * time.Second,
			MaximumAttempts:    10,
		},
	})

	err := workflow.ExecuteActivity(fastCtx, cloud.checkNATReady, *s).Get(fastCtx, s)
	if err == nil {
		return nil
	}

	logger.Warn("nat gateway not ready after fast retries, switching to slow retry phase", "natGatewayId", s.NatGatewayID, "error", err)

	slowCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: 30 * time.Second,
		RetryPolicy: &temporal.RetryPolicy{
			InitialInterval:    5 * time.Minute,
			BackoffCoefficient: 1.0,
		},
	})

	return workflow.ExecuteActivity(slowCtx, cloud.checkNATReady, *s).Get(slowCtx, s)
}

// provisionSubnet is a helper shared by provisionPublicSubnet and provisionPrivateSubnet:
// it creates a subnet in vpcID, tags it name, and marks it public if requested.
func (cloud *aws) provisionSubnet(ctx context.Context, vpcID, name, cidrBlock string, public bool) (string, error) {
	logger := activity.GetLogger(ctx)

	logger.Info("subnet creation starting", "name", name, "vpcId", vpcID)

	output, err := cloud.ec2Client.CreateSubnet(ctx, &ec2.CreateSubnetInput{
		VpcId:     awssdk.String(vpcID),
		CidrBlock: awssdk.String(cidrBlock),
		TagSpecifications: []ec2types.TagSpecification{
			{
				ResourceType: ec2types.ResourceTypeSubnet,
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
		return "", fmt.Errorf("unable to create subnet %q: %w", name, err)
	}

	subnetID := awssdk.ToString(output.Subnet.SubnetId)

	if public {
		if _, err := cloud.ec2Client.ModifySubnetAttribute(ctx, &ec2.ModifySubnetAttributeInput{
			SubnetId:            awssdk.String(subnetID),
			MapPublicIpOnLaunch: &ec2types.AttributeBooleanValue{Value: awssdk.Bool(true)},
		}); err != nil {
			return "", fmt.Errorf("unable to mark subnet %q as public: %w", subnetID, err)
		}
	}

	logger.Info("subnet created", "subnetId", subnetID, "vpcId", vpcID, "name", name)

	return subnetID, nil
}

// provisionPublicSubnet runs the provisioning logic for this cloud's public subnet.
func (cloud *aws) provisionPublicSubnet(ctx context.Context, s State) (State, error) {
	if s.VpcID == "" {
		return s, fmt.Errorf("vpc id is required to provision a public subnet")
	}

	name := s.subnetName("public")

	subnetID, err := cloud.provisionSubnet(ctx, s.VpcID, name, publicSubnetCIDRBlock, true)
	if err != nil {
		return s, err
	}

	s.PublicSubnetID = subnetID
	s.PublicSubnetName = name

	return s, nil
}

// provisionPrivateSubnet runs the provisioning logic for this cloud's private subnet.
func (cloud *aws) provisionPrivateSubnet(ctx context.Context, s State) (State, error) {
	if s.VpcID == "" {
		return s, fmt.Errorf("vpc id is required to provision a private subnet")
	}

	name := s.subnetName("private")

	subnetID, err := cloud.provisionSubnet(ctx, s.VpcID, name, privateSubnetCIDRBlock, false)
	if err != nil {
		return s, err
	}

	s.PrivateSubnetID = subnetID
	s.PrivateSubnetName = name

	return s, nil
}

// provisionRouteTable is a helper shared by provisionPublicRouteTable and
// provisionPrivateRouteTable: it creates a route table in vpcID, associates it with
// subnetID, and gives it a default route via gatewayID (an internet gateway) or
// natGatewayID (a nat gateway) — exactly one of which must be set.
func (cloud *aws) provisionRouteTable(ctx context.Context, vpcID, subnetID, name, gatewayID, natGatewayID string) (string, string, error) {
	logger := activity.GetLogger(ctx)

	logger.Info("route table creation starting", "name", name, "vpcId", vpcID)

	output, err := cloud.ec2Client.CreateRouteTable(ctx, &ec2.CreateRouteTableInput{
		VpcId: awssdk.String(vpcID),
		TagSpecifications: []ec2types.TagSpecification{
			{
				ResourceType: ec2types.ResourceTypeRouteTable,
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
		return "", "", fmt.Errorf("unable to create route table %q: %w", name, err)
	}

	routeTableID := awssdk.ToString(output.RouteTable.RouteTableId)

	routeInput := &ec2.CreateRouteInput{
		RouteTableId:         awssdk.String(routeTableID),
		DestinationCidrBlock: awssdk.String("0.0.0.0/0"),
	}

	switch {
	case natGatewayID != "":
		routeInput.NatGatewayId = awssdk.String(natGatewayID)
	case gatewayID != "":
		routeInput.GatewayId = awssdk.String(gatewayID)
	default:
		return "", "", fmt.Errorf("an internet gateway or nat gateway id is required for route table %q's default route", name)
	}

	if _, err := cloud.ec2Client.CreateRoute(ctx, routeInput); err != nil {
		return "", "", fmt.Errorf("unable to create default route on route table %q: %w", name, err)
	}

	assocOutput, err := cloud.ec2Client.AssociateRouteTable(ctx, &ec2.AssociateRouteTableInput{
		RouteTableId: awssdk.String(routeTableID),
		SubnetId:     awssdk.String(subnetID),
	})
	if err != nil {
		return "", "", fmt.Errorf("unable to associate route table %q with subnet %q: %w", routeTableID, subnetID, err)
	}

	associationID := awssdk.ToString(assocOutput.AssociationId)

	logger.Info("route table created", "routeTableId", routeTableID, "subnetId", subnetID, "name", name)

	return routeTableID, associationID, nil
}

// provisionPublicRouteTable runs the provisioning logic for the public route table, whose
// default route targets the internet gateway.
func (cloud *aws) provisionPublicRouteTable(ctx context.Context, s State) (State, error) {
	if s.VpcID == "" || s.PublicSubnetID == "" || s.IgwID == "" {
		return s, fmt.Errorf("vpc, public subnet, and internet gateway ids are required to provision the public route table")
	}

	name := s.routeTableName("public")

	routeTableID, associationID, err := cloud.provisionRouteTable(ctx, s.VpcID, s.PublicSubnetID, name, s.IgwID, "")
	if err != nil {
		return s, err
	}

	s.PublicRouteTableID = routeTableID
	s.PublicRouteTableName = name
	s.PublicRouteTableAssociationID = associationID

	return s, nil
}

// provisionPrivateRouteTable runs the provisioning logic for the private route table,
// whose default route targets the nat gateway.
func (cloud *aws) provisionPrivateRouteTable(ctx context.Context, s State) (State, error) {
	if s.VpcID == "" || s.PrivateSubnetID == "" || s.NatGatewayID == "" {
		return s, fmt.Errorf("vpc, private subnet, and nat gateway ids are required to provision the private route table")
	}

	name := s.routeTableName("private")

	routeTableID, associationID, err := cloud.provisionRouteTable(ctx, s.VpcID, s.PrivateSubnetID, name, "", s.NatGatewayID)
	if err != nil {
		return s, err
	}

	s.PrivateRouteTableID = routeTableID
	s.PrivateRouteTableName = name
	s.PrivateRouteTableAssociationID = associationID

	return s, nil
}

//
// retire activities
//

func (cloud *aws) retireVPC(ctx context.Context, s State) (State, error) {
	logger := activity.GetLogger(ctx)

	name := s.vpcName()
	s.VpcName = name

	output, err := cloud.ec2Client.DescribeVpcs(ctx, &ec2.DescribeVpcsInput{
		Filters: []ec2types.Filter{
			{
				Name:   awssdk.String("tag:Name"),
				Values: []string{name},
			},
		},
	})
	if err != nil {
		return s, fmt.Errorf("unable to describe vpc %q: %w", name, err)
	}

	for _, vpc := range output.Vpcs {
		vpcID := awssdk.ToString(vpc.VpcId)

		if _, err := cloud.ec2Client.DeleteVpc(ctx, &ec2.DeleteVpcInput{
			VpcId: vpc.VpcId,
		}); err != nil {
			return s, fmt.Errorf("unable to delete vpc %q: %w", vpcID, err)
		}

		logger.Info("vpc deleted", "vpcId", vpcID, "name", name)
	}

	return s, nil
}

func (cloud *aws) retireIGW(ctx context.Context, s State) (State, error) {
	logger := activity.GetLogger(ctx)

	name := s.igwName()
	s.IgwName = name

	output, err := cloud.ec2Client.DescribeInternetGateways(ctx, &ec2.DescribeInternetGatewaysInput{
		Filters: []ec2types.Filter{
			{
				Name:   awssdk.String("tag:Name"),
				Values: []string{name},
			},
		},
	})
	if err != nil {
		return s, fmt.Errorf("unable to describe internet gateway %q: %w", name, err)
	}

	for _, igw := range output.InternetGateways {
		igwID := awssdk.ToString(igw.InternetGatewayId)

		// an igw is not detached automatically on delete, so every attachment must be detached first or the delete call fails with a dependency violation.
		for _, attachment := range igw.Attachments {
			vpcID := awssdk.ToString(attachment.VpcId)

			if _, err := cloud.ec2Client.DetachInternetGateway(ctx, &ec2.DetachInternetGatewayInput{
				InternetGatewayId: igw.InternetGatewayId,
				VpcId:             attachment.VpcId,
			}); err != nil {
				return s, fmt.Errorf("unable to detach internet gateway %q from vpc %q: %w", igwID, vpcID, err)
			}

			logger.Info("igw detached", "igwId", igwID, "vpcId", vpcID, "name", name)

			if s.VpcID == "" {
				s.VpcID = vpcID
			}
		}

		if _, err := cloud.ec2Client.DeleteInternetGateway(ctx, &ec2.DeleteInternetGatewayInput{
			InternetGatewayId: igw.InternetGatewayId,
		}); err != nil {
			return s, fmt.Errorf("unable to delete internet gateway %q: %w", igwID, err)
		}

		logger.Info("igw deleted", "igwId", igwID, "name", name)
	}

	return s, nil
}

// retireSubnet is a helper shared by retirePublicSubnet and retirePrivateSubnet: it finds
// the subnet tagged name and deletes it.
func (cloud *aws) retireSubnet(ctx context.Context, name string) error {
	logger := activity.GetLogger(ctx)

	output, err := cloud.ec2Client.DescribeSubnets(ctx, &ec2.DescribeSubnetsInput{
		Filters: []ec2types.Filter{
			{
				Name:   awssdk.String("tag:Name"),
				Values: []string{name},
			},
		},
	})
	if err != nil {
		return fmt.Errorf("unable to describe subnet %q: %w", name, err)
	}

	for _, subnet := range output.Subnets {
		subnetID := awssdk.ToString(subnet.SubnetId)

		if _, err := cloud.ec2Client.DeleteSubnet(ctx, &ec2.DeleteSubnetInput{
			SubnetId: subnet.SubnetId,
		}); err != nil {
			return fmt.Errorf("unable to delete subnet %q: %w", subnetID, err)
		}

		logger.Info("subnet deleted", "subnetId", subnetID, "name", name)
	}

	return nil
}

func (cloud *aws) retirePublicSubnet(ctx context.Context, s State) (State, error) {
	name := s.subnetName("public")
	s.PublicSubnetName = name

	return s, cloud.retireSubnet(ctx, name)
}

func (cloud *aws) retirePrivateSubnet(ctx context.Context, s State) (State, error) {
	name := s.subnetName("private")
	s.PrivateSubnetName = name

	return s, cloud.retireSubnet(ctx, name)
}

func (cloud *aws) retireNAT(ctx context.Context, s State) (State, error) {
	logger := activity.GetLogger(ctx)

	name := s.natGatewayName()
	s.NatGatewayName = name

	output, err := cloud.ec2Client.DescribeNatGateways(ctx, &ec2.DescribeNatGatewaysInput{
		Filter: []ec2types.Filter{
			{
				Name:   awssdk.String("tag:Name"),
				Values: []string{name},
			},
		},
	})
	if err != nil {
		return s, fmt.Errorf("unable to describe nat gateway %q: %w", name, err)
	}

	for _, nat := range output.NatGateways {
		natID := awssdk.ToString(nat.NatGatewayId)

		if nat.State != ec2types.NatGatewayStateDeleted && nat.State != ec2types.NatGatewayStateDeleting {
			if _, err := cloud.ec2Client.DeleteNatGateway(ctx, &ec2.DeleteNatGatewayInput{
				NatGatewayId: nat.NatGatewayId,
			}); err != nil {
				return s, fmt.Errorf("unable to delete nat gateway %q: %w", natID, err)
			}

			logger.Info("nat gateway deletion requested", "natGatewayId", natID, "name", name)
		}

		// the elastic ip bound to a nat gateway is not released automatically, and can
		// only be released once the nat gateway has fully finished deleting; returning
		// an error here lets temporal's activity retry keep polling until it has.
		if nat.State != ec2types.NatGatewayStateDeleted {
			return s, fmt.Errorf("nat gateway %q not yet deleted: state=%s", natID, nat.State)
		}

		for _, address := range nat.NatGatewayAddresses {
			allocationID := awssdk.ToString(address.AllocationId)
			if allocationID == "" {
				continue
			}

			// a retry of this activity after a prior attempt already released the address
			// (e.g. a later address or step in the same attempt failed) will find the same
			// allocation id, since describe still reports it against the deleted nat
			// gateway; the address is already gone, which is the desired end state, so
			// InvalidAllocationID.NotFound here is success, not a failure.
			if _, err := cloud.ec2Client.ReleaseAddress(ctx, &ec2.ReleaseAddressInput{
				AllocationId: address.AllocationId,
			}); err != nil && !isEC2ErrorCode(err, "InvalidAllocationID.NotFound") {
				return s, fmt.Errorf("unable to release elastic ip %q for nat gateway %q: %w", allocationID, natID, err)
			}

			logger.Info("elastic ip released", "allocationId", allocationID, "natGatewayId", natID, "name", name)
		}
	}

	return s, nil
}

// retireRouteTable is a helper shared by retirePublicRouteTable and
// retirePrivateRouteTable: it finds the route table tagged name, disassociates it from
// any subnet, and deletes it.
func (cloud *aws) retireRouteTable(ctx context.Context, name string) error {
	logger := activity.GetLogger(ctx)

	output, err := cloud.ec2Client.DescribeRouteTables(ctx, &ec2.DescribeRouteTablesInput{
		Filters: []ec2types.Filter{
			{
				Name:   awssdk.String("tag:Name"),
				Values: []string{name},
			},
		},
	})
	if err != nil {
		return fmt.Errorf("unable to describe route table %q: %w", name, err)
	}

	for _, rt := range output.RouteTables {
		rtID := awssdk.ToString(rt.RouteTableId)

		for _, assoc := range rt.Associations {
			if awssdk.ToBool(assoc.Main) {
				continue
			}

			assocID := awssdk.ToString(assoc.RouteTableAssociationId)

			if _, err := cloud.ec2Client.DisassociateRouteTable(ctx, &ec2.DisassociateRouteTableInput{
				AssociationId: assoc.RouteTableAssociationId,
			}); err != nil {
				return fmt.Errorf("unable to disassociate route table %q association %q: %w", rtID, assocID, err)
			}

			logger.Info("route table disassociated", "routeTableId", rtID, "associationId", assocID, "name", name)
		}

		if _, err := cloud.ec2Client.DeleteRouteTable(ctx, &ec2.DeleteRouteTableInput{
			RouteTableId: rt.RouteTableId,
		}); err != nil {
			return fmt.Errorf("unable to delete route table %q: %w", rtID, err)
		}

		logger.Info("route table deleted", "routeTableId", rtID, "name", name)
	}

	return nil
}

func (cloud *aws) retirePublicRouteTable(ctx context.Context, s State) (State, error) {
	name := s.routeTableName("public")
	s.PublicRouteTableName = name

	return s, cloud.retireRouteTable(ctx, name)
}

func (cloud *aws) retirePrivateRouteTable(ctx context.Context, s State) (State, error) {
	name := s.routeTableName("private")
	s.PrivateRouteTableName = name

	return s, cloud.retireRouteTable(ctx, name)
}

// isEC2ErrorCode reports whether err is an AWS API error with the given EC2 error code.
func isEC2ErrorCode(err error, code string) bool {
	var apiErr smithy.APIError

	return errors.As(err, &apiErr) && apiErr.ErrorCode() == code
}
