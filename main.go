package main

import (
	"log"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"

	"github.com/scottd018/temporal-poc/cloud"
)

// cloudName is the default used when a workflow starts without a cloud.WorkflowInput{Name: "..."} override.
const cloudName = "test"

func main() {
	c, err := client.Dial(client.Options{
		HostPort: client.DefaultHostPort,
	})
	if err != nil {
		log.Fatalln("unable to create temporal worker client", err)
	}
	defer c.Close()

	w := worker.New(c, "aws", worker.Options{})

	_, err = cloud.NewCloud(cloud.CloudTypeAWS, cloudName, c, w)
	if err != nil {
		log.Fatalln("unable to create aws cloud", err)
	}

	err = w.Run(worker.InterruptCh())
	if err != nil {
		log.Fatalln("unable to start worker", err)
	}
}
