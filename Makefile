#
# temporal server
#
TEMPORAL_COMPOSE_DIR ?= modules/samples-server/compose
temporal-up:
	cd $(TEMPORAL_COMPOSE_DIR) && \
		docker compose up -d

temporal-down:
	cd $(TEMPORAL_COMPOSE_DIR) && \
		docker compose down

#
# localstack server
#
localstack-up:
	docker compose -f localstack.yml up -d

localstack-down:
	docker compose -f localstack.yml down

#
# custom worker
#
run:
	go run main.go

#
# demo workflows
#
TEMPORAL_TASK_QUEUE ?= aws
TEMPORAL_WORKFLOW_PROVISON ?= ProvisionAccount
TEMPORAL_WORKFLOW_RETIRE ?= RetireAccount
TEMPORAL_WORKFLOW_ID_PROVISION ?= aws-provision
TEMPORAL_WORKFLOW_ID_RETIRE ?= aws-retire
TEMPORAL_WORKFLOW_INPUT_FILE ?= testdata/input.json
TEMPORAL_SIGNAL_RETIRE_APPROVED_FILE ?= testdata/approved.json
TEMPORAL_SIGNAL_RETIRE_REJECTED_FILE ?= testdata/rejected.json
TEMPORAL_SIGNAL_RETIRE_NAME ?= submitApproval

provision:
	temporal workflow start \
		--workflow-id $(TEMPORAL_WORKFLOW_ID_PROVISION) \
		--type $(TEMPORAL_WORKFLOW_PROVISON) \
		--task-queue $(TEMPORAL_TASK_QUEUE) \
		--input-file $(TEMPORAL_WORKFLOW_INPUT_FILE)

retire:
	temporal workflow start \
		--workflow-id $(TEMPORAL_WORKFLOW_ID_RETIRE) \
		--type $(TEMPORAL_WORKFLOW_RETIRE) \
		--task-queue $(TEMPORAL_TASK_QUEUE) \
		--input-file $(TEMPORAL_WORKFLOW_INPUT_FILE)

retire-approve:
	temporal workflow signal \
		--workflow-id $(TEMPORAL_WORKFLOW_ID_RETIRE) \
		--name $(TEMPORAL_SIGNAL_RETIRE_NAME) \
		--input-file $(TEMPORAL_SIGNAL_RETIRE_APPROVED_FILE)

retire-reject:
	temporal workflow signal \
		--workflow-id $(TEMPORAL_WORKFLOW_ID_RETIRE) \
		--name $(TEMPORAL_SIGNAL_RETIRE_NAME) \
		--input-file $(TEMPORAL_SIGNAL_RETIRE_REJECTED_FILE)
