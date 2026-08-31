package aws

// State is both this package's workflow input/output type and the per-activity state
// threaded within a workflow: fields must stay exported so Temporal can serialize them
// across the workflow and activity boundaries.
type State struct {
	Name string `json:"name"`

	// Message carries a human-readable outcome note for a workflow that completes
	// successfully but with something worth surfacing (e.g. RetireAccount's approval
	// rejection). It's workflow-only: no activity ever sets it.
	Message string `json:"message,omitempty"`

	VpcID   string `json:"vpcId"`
	VpcName string `json:"vpcName"`

	IgwID   string `json:"igwId"`
	IgwName string `json:"igwName"`

	PublicSubnetID    string `json:"publicSubnetId"`
	PublicSubnetName  string `json:"publicSubnetName"`
	PrivateSubnetID   string `json:"privateSubnetId"`
	PrivateSubnetName string `json:"privateSubnetName"`

	NatGatewayID           string `json:"natGatewayId"`
	NatGatewayName         string `json:"natGatewayName"`
	NatGatewayAllocationID string `json:"natGatewayAllocationId"`

	PublicRouteTableID            string `json:"publicRouteTableId"`
	PublicRouteTableName          string `json:"publicRouteTableName"`
	PublicRouteTableAssociationID string `json:"publicRouteTableAssociationId"`

	PrivateRouteTableID            string `json:"privateRouteTableId"`
	PrivateRouteTableName          string `json:"privateRouteTableName"`
	PrivateRouteTableAssociationID string `json:"privateRouteTableAssociationId"`

	InstanceID   string `json:"instanceId"`
	InstanceName string `json:"instanceName"`

	OrganizationID string `json:"organizationId"`
	AccountID      string `json:"accountId"`
	AssumeRoleArn  string `json:"assumeRoleArn"`
}

// merge folds any of other's non-empty fields into s, so results from activities that ran
// in parallel from the same starting snapshot can be combined without one clobbering
// another's contribution. Name and Message are excluded since they're fixed for the run.
func (s *State) merge(other State) {
	if other.VpcID != "" {
		s.VpcID = other.VpcID
	}

	if other.VpcName != "" {
		s.VpcName = other.VpcName
	}

	if other.IgwID != "" {
		s.IgwID = other.IgwID
	}

	if other.IgwName != "" {
		s.IgwName = other.IgwName
	}

	if other.PublicSubnetID != "" {
		s.PublicSubnetID = other.PublicSubnetID
	}

	if other.PublicSubnetName != "" {
		s.PublicSubnetName = other.PublicSubnetName
	}

	if other.PrivateSubnetID != "" {
		s.PrivateSubnetID = other.PrivateSubnetID
	}

	if other.PrivateSubnetName != "" {
		s.PrivateSubnetName = other.PrivateSubnetName
	}

	if other.NatGatewayID != "" {
		s.NatGatewayID = other.NatGatewayID
	}

	if other.NatGatewayName != "" {
		s.NatGatewayName = other.NatGatewayName
	}

	if other.NatGatewayAllocationID != "" {
		s.NatGatewayAllocationID = other.NatGatewayAllocationID
	}

	if other.PublicRouteTableID != "" {
		s.PublicRouteTableID = other.PublicRouteTableID
	}

	if other.PublicRouteTableName != "" {
		s.PublicRouteTableName = other.PublicRouteTableName
	}

	if other.PublicRouteTableAssociationID != "" {
		s.PublicRouteTableAssociationID = other.PublicRouteTableAssociationID
	}

	if other.PrivateRouteTableID != "" {
		s.PrivateRouteTableID = other.PrivateRouteTableID
	}

	if other.PrivateRouteTableName != "" {
		s.PrivateRouteTableName = other.PrivateRouteTableName
	}

	if other.PrivateRouteTableAssociationID != "" {
		s.PrivateRouteTableAssociationID = other.PrivateRouteTableAssociationID
	}

	if other.InstanceID != "" {
		s.InstanceID = other.InstanceID
	}

	if other.InstanceName != "" {
		s.InstanceName = other.InstanceName
	}

	if other.OrganizationID != "" {
		s.OrganizationID = other.OrganizationID
	}

	if other.AccountID != "" {
		s.AccountID = other.AccountID
	}

	if other.AssumeRoleArn != "" {
		s.AssumeRoleArn = other.AssumeRoleArn
	}
}
