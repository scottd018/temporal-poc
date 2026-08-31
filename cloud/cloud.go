package cloud

import (
	"errors"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"

	"github.com/scottd018/temporal-poc/cloud/aws"
)

type Type int

var (
	ErrUnknownCloudType = errors.New("unknown cloud type")
	ErrMissingClient    = errors.New("missing temporal client")
)

const (
	CloudTypeUnknown = iota
	CloudTypeAWS
)

// WorkflowInput is the JSON payload every top-level workflow in this package accepts and
// returns, e.g. via the Temporal Web UI's "Start Workflow" Input field (`{"name":
// "myaccount"}`) — every field besides Name is optional and simply zero-values when
// omitted. It's an alias for aws.State (rather than a distinct type) so that whichever
// cloud implementation is registered can use it directly as its own workflows'
// parameter/return type without importing this package and creating an import cycle.
type WorkflowInput = aws.State

type Cloud interface {
	// provision workflows
	ProvisionAccount(ctx workflow.Context, input WorkflowInput) (WorkflowInput, error)
	ProvisionAccountActivities() [][]interface{}

	ProvisionNetwork(ctx workflow.Context, input WorkflowInput) (WorkflowInput, error)
	ProvisionNetworkActivities() [][]interface{}

	ProvisionApplications(ctx workflow.Context, input WorkflowInput) (WorkflowInput, error)
	ProvisionApplicationActivities() [][]interface{}

	// retirement workflows
	RetireApplications(ctx workflow.Context, input WorkflowInput) (WorkflowInput, error)
	RetireApplicationActivities() [][]interface{}

	RetireNetwork(ctx workflow.Context, input WorkflowInput) (WorkflowInput, error)
	RetireNetworkActivities() [][]interface{}

	RetireAccount(ctx workflow.Context, input WorkflowInput) (WorkflowInput, error)
	RetireAccountActivities() [][]interface{}
}

func NewCloud(cloudType Type, cloudName string, c client.Client, w worker.Worker) (Cloud, error) {
	switch cloudType {
	case CloudTypeAWS:
		return aws.NewCloud(cloudName, c, w)
	default:
		return nil, ErrUnknownCloudType
	}
}
