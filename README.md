# Summary

This is a quick POC using [Temporal](https://temporal.io/) to demonstrate a durable
workflow using the Go SDK.

This POC demonstrates a modular and resilient approach to provisioning Cloud resources.  The 
workflow specifically sets up an AWS organization (simulated), AWS networking, and provisions a new
virtual machine instance.

> **NOTE:** the demonstration was tested against [LocalStack](https://www.localstack.cloud/).  It
runs real AWS SDK code against the mock LocalStack AWS API, but would most likely work against a 
real AWS API, however it is untested for the purposes of doing a simple POC and keeping costs low.  It 
should be noted that AWS organziation provisioning is skipped because LocalStack does not support 
it.  If one were to run this against a real AWS environment, it would simply be run against 
the account the user is authenticated against rather 
than a provisioned organization as part of this workflow.


## Quickstart

Prereqs:

* _**Go >= 1.25.11**_:  Temporal worker code
* _**Make**_:           Run make targets
* _**Docker Compose**_: Run local infrastructure
* _**Temporal CLI**_:   Run demo workflows
* _**AWS CLI**_:        Needed if testing connectivity to LocalStack


### Setup

To get started:

1. Start the Temporal Server locally.  This uses Git submodules to reference the 
upstream Temporal samples from GitHub for ease of standing up the service for
testing purposes:

```
make temporal-up
```

2. Start the LocalStack instance locally.  This starts a mock AWS API instance
used for mocking the Temporal workflow:

```
make localstack-up
```

You can test connectivity to LocalStack using the AWS CLI:

> **NOTE:** the following does not contain REAL credentials to AWS.  These are the credentials
expected by the LocalStack service.

```
export AWS_ACCESS_KEY_ID=test
export AWS_SECRET_ACCESS_KEY=test
export AWS_REGION=us-east-1
export AWS_ENDPOINT_URL=http://localhost:4566

aws sts get-caller-identity
{
    "UserId": "AKIAIOSFODNN7EXAMPLE",
    "Account": "000000000000",
    "Arn": "arn:aws:iam::000000000000:root"
}
```

3. Run the worker:

> **NOTE:** we need to export the AWS variables here for connectivity to LocalStack so
that the worker can reach the local AWS API instance:

```
export AWS_ACCESS_KEY_ID=test
export AWS_SECRET_ACCESS_KEY=test
export AWS_REGION=us-east-1
export AWS_ENDPOINT_URL=http://localhost:4566

make run
```


### Demonstration

_*Temporal Concepts Demonstrated*_ - the following is demonstrated via the Temporal SDK for Go:

1. [Child Workflows](https://docs.temporal.io/design-patterns/child-workflows) - the provisioning process is 
broken into several child workflows.  The purpose of this was to be able to visually see how each workflow 
is performing and to show the portability for these workflows to be consumed (potentially by other 
durable workflows as well).

2. [Retries and Error Handling](https://docs.temporal.io/design-patterns/fixed-count-retries) - a fault is 
automatically injected into the process to demonstrate how durable execution patterns and the ability 
for Temporal to retry when an error is detected.  The fault is injected into the `provisionOrganization` 
method and uses a fixed number of attempts with specific backoff retry settings.

3. [Approval](https://docs.temporal.io/design-patterns/approval) - when running the `RetireAccount` workflow, the
workflow waits for a signal from an external entity to approve the retirement.  This simulates a protection from 
deleting critical resources in an environment.

4. [Parallel Execution](https://docs.temporal.io/design-patterns/parallel-execution) - with this POC, we 
provision both AWS NAT Gateway and Internet Gateway resources in parallel to demonstrate parallel
execution of acitivites.

5. External Input (see `aws.WorkflowInput`) - for this provisioning process, it is unlikely that we want a 
static name for all resources.  To show the ability to make a workflow dynamic, we have a `WorkflowInput` 
object which defines the inputs that may be used in the workflow.  In this case, we simply take in the 
`name` input for demonstration purposes.


_*Other Considerations*_

1. `cloud.Cloud` interface - this is an interface in Go that implements a `Cloud`.  The idea behind this is that 
a new Cloud could satisfy the interface and could follow the same patterns to keep the business logic consistent 
between different cloud types.  Only a single `aws` type is demonstrated in this POC.

2. Shared state via the `aws.state` object - this is a local in-memory state to show that we can set the state
and share across workflows/activities.  In reality, when workers are distributed and must share state, an 
external service such as Redis is likely a better solution as this `aws.state` object sits in memory, local 
to the worker that is running the workflow.  When distributed architectures are considered, an external, shared 
state should be considered.

3. Testing - in a normal scenario, linting, unit and integration tests would be written for these to improve 
reliability of the worker code.  For the purposes of this POC, the testing process was skipped.

4. AWS Organizations - because LocalStack does not support AWS organizations and assume role locally, the 
process is simply scaffoled with no real AWS code.  There is a wait in place so that the Temporal UI will 
display a "waitForAccount".


#### Demonstrate Provisioning

Simply run the following to demonstrate provisioning against the local Temporal instance:

```
make provision
```

You will see an injected error in the `provisionOrganization` step.  This is a purposeful error 
to demonstrate error retry handling.


**Workflow Diagram:**

This is the provision workflow visualized in a diagram:

![Provisioning Workflow](images/provision-account-workflow.svg)

**Temporal UI:**

This is the provisioning workflow as displayed from Temporal UI:

![Provisioning Workflow](images/provision-workflow.png)


#### Demonstrate Retirement

Simply run the following to demonstrate provisioning against the local Temporal instance:

```
make retire
```

This step is waiting for approval.  Run one of the following to either approve or reject the 
retirement workflow:

```
make retire-approve
make retire-reject
```


**Workflow Diagram:**

This is the retirement workflow visualized in a diagram.  Note that the retirement workflow
was intentionally left without parallelism as this is demonstrated elsewhere in the
POC:

![Retirement Workflow](images/retire-account-workflow.svg)

**Temporal UI:**

This is the retirement workflow as displayed from Temporal UI:

![Retirement Workflow](images/retire-workflow.png)


## Cleanup

To cleanup, simply stop both LocalStack and Temporal services:

```
make localstack-down
make temporal-down
```

Remove the `.localstack` directory if you need a fresh AWS account with no resources:

```
rm -rf .localstack
```


## Additional Credit

* [Claude](https://claude.ai/) - Claude assisted in writing this, and helped refactor to expedite the process of this POC.  Claude 
was mainly responsible for writing the individual AWS API calls but did some other small refactors.  @scottd018 
wrote the majority of the workflow wiring including the workflow scaffolding/design.  Claude was not used in agent 
mode rather used by giving direct workspact context via a prompt in VScode.  Claude also drew the Mermaid diagrams
based on a human-input workflow description.

* [Mermaid](https://mermaid.ai/) - Mermaid was responsible for drawing said diagrams as created by Claude above.
