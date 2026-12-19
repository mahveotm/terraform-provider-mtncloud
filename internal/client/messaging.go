package client

import (
	"context"
	"fmt"
	"strings"
)

const (
	RabbitMQCode   = "MQS001"
	KafkaCode      = "kaf01"
	KafkaMinRootGB = 100
)

// MessagingOrder uses the catalog placement widgets without assuming that
// the resulting workflow owns a standalone VM or an application.
func (c *Client) MessagingOrder(ctx context.Context, code string, in CatalogVMInput, user, password string) (CatalogOrderRequest, error) {
	var empty CatalogOrderRequest
	if strings.TrimSpace(user) == "" || strings.TrimSpace(password) == "" {
		return empty, fmt.Errorf("administrator credentials are required")
	}
	if len(in.DataVolumes) > 0 {
		return empty, fmt.Errorf("additional messaging disks are managed by MTN")
	}
	var version catalogVersion
	switch code {
	case RabbitMQCode:
		version = catalogVersion{"rabbitmqVersion", "msg_engine", "rabbit"}
	case KafkaCode:
		// The nested disk widget defaults to 10. Both the service description
		// and the volume instructions require 100 plus an MTN-created 60 GB disk.
		if in.RootVolumeSize < KafkaMinRootGB || len(in.SecurityGroups) == 0 {
			return empty, fmt.Errorf("the Kafka order requires at least %d GB of root storage and an explicit security group", KafkaMinRootGB)
		}
		version = catalogVersion{field: "kafkaVersion"}
	default:
		return empty, fmt.Errorf("unsupported messaging product")
	}
	if err := c.checkAppName(ctx, in.Name); err != nil {
		return empty, err
	}
	order, err := c.catalogVersionOrder(ctx, code, version, in, nil)
	if err != nil {
		return empty, err
	}
	if code == RabbitMQCode {
		order.lockedNumbers = map[string]int64{"no_nodes": 1}
	} else {
		order.disallowDefaults = append(order.disallowDefaults, "no_nodes")
	}
	order.Values["adminUsername"] = user
	order.Values["adminPassword"] = catalogPassword(password)
	return order, nil
}
