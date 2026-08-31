package aws

import (
	"context"
	"fmt"
	"time"

	"go.temporal.io/sdk/activity"
)

var retries int

// provisionOrganization provisions an AWS organization.
func (cloud *aws) provisionOrganization(ctx context.Context, s State) (State, error) {
	logger := activity.GetLogger(ctx)
	logger.Info("organization")

	// simulate a failure up to the maximum retry count.
	if retries < 2 {
		retries++

		return State{}, fmt.Errorf("simulated failure : retries [%d]", retries)
	}

	s.OrganizationID = "o-scaffold"

	logger.Info("organization created", "organizationId", s.OrganizationID)

	return s, nil
}

// provisionAccount provisions a new AWS account within the organization.
func (cloud *aws) provisionAccount(ctx context.Context, s State) (State, error) {
	logger := activity.GetLogger(ctx)

	if s.OrganizationID == "" {
		return s, fmt.Errorf("organization id is required to provision an account")
	}

	s.AccountID = "123456789012"

	logger.Info("account creation requested", "accountId", s.AccountID)

	return s, nil
}

// waitForAccountReady is polled after provisionAccount.
func (cloud *aws) waitForAccountReady(ctx context.Context, s State) (State, error) {
	logger := activity.GetLogger(ctx)

	if s.AccountID == "" {
		return s, fmt.Errorf("account id is required to check readiness")
	}

	// NOTE: this is only to simulate waiting for account readiness in the temporal UI.
	// It is not wise nor desirable in a real scenario.
	time.Sleep(10 * time.Second)

	logger.Info("account ready", "accountId", s.AccountID)

	return s, nil
}

// assumeAccountRole assumes the OrganizationAccountAccessRole into the new account.
func (cloud *aws) assumeAccountRole(ctx context.Context, s State) (State, error) {
	logger := activity.GetLogger(ctx)

	if s.AccountID == "" {
		return s, fmt.Errorf("account id is required to assume the account access role")
	}

	s.AssumeRoleArn = fmt.Sprintf("arn:aws:iam::%s:role/OrganizationAccountAccessRole", s.AccountID)

	logger.Info("assumed account role", "roleArn", s.AssumeRoleArn)

	return s, nil
}

// retireAccount retires the AWS account.
func (cloud *aws) retireAccount(ctx context.Context, s State) (State, error) {
	logger := activity.GetLogger(ctx)
	logger.Info("retire account", "accountId", s.AccountID)

	return s, nil
}

// retireOrganization retires an AWS organization.
func (cloud *aws) retireOrganization(ctx context.Context, s State) (State, error) {
	logger := activity.GetLogger(ctx)
	logger.Info("retire organization")

	return s, nil
}
