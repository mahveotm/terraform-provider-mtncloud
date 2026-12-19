package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

type messagingOrder struct {
	vmOrderResource
	suffix string
}

type MessagingModel struct {
	CatalogOrderModel
	AdminOrderInput
}

type rabbitMQModel struct{ MessagingModel }
type kafkaModel struct{ MessagingModel }

func (*MessagingModel) vm() *VMOrderModel         { return nil }
func (*MessagingModel) deleteTarget() types.Int64 { return types.Int64Null() }

const rabbitEnv = "MTN_CLOUD_RABBITMQ_PASSWORD"
const kafkaEnv = "MTN_CLOUD_KAFKA_PASSWORD"

func NewRabbitMQOrderResource() resource.Resource {
	return &messagingOrder{suffix: "_rabbitmq_order", vmOrderResource: vmOrderResource{code: client.RabbitMQCode, label: "RabbitMQ", passwordAttr: "admin_password_wo", newModel: func() vmOrderModel {
		return &rabbitMQModel{MessagingModel{AdminOrderInput: newAdminOrderInput()}}
	}}}
}

func NewKafkaOrderResource() resource.Resource {
	return &messagingOrder{suffix: "_kafka_order", vmOrderResource: vmOrderResource{code: client.KafkaCode, label: "Kafka", passwordAttr: "admin_password_wo", newModel: func() vmOrderModel {
		return &kafkaModel{MessagingModel{AdminOrderInput: newAdminOrderInput()}}
	}}}
}

func (r *messagingOrder) Metadata(_ context.Context, q resource.MetadataRequest, o *resource.MetadataResponse) {
	o.TypeName = q.ProviderTypeName + r.suffix
}

func (r *messagingOrder) Schema(_ context.Context, _ resource.SchemaRequest, o *resource.SchemaResponse) {
	a := vmOrderAttributes(r.code)
	for _, key := range []string{"instance_id", "creation_instance_id", "delete_instance_id"} {
		delete(a, key)
	}
	a["creation_execution_id"] = schema.Int64Attribute{Computed: true, Description: "Workflow ID observed at creation, when available. Imported receipts have no creation evidence."}
	a["provisioning_status"] = schema.StringAttribute{Computed: true, Description: "Receipt assessment. Pending while waiting for execution, failed on a confirmed rejection, otherwise unverified. Workflow completion cannot establish service readiness."}
	desc := "Preview a billable " + r.label + " catalog order. Inputs are immutable. Terraform tracks only the inventory receipt. Forgetting it leaves infrastructure and charges in place."
	if r.code == client.KafkaCode {
		addAdminOrderAttributes(a, kafkaEnv, true)
		a["root_volume_size_gb"] = schema.Int64Attribute{Required: true, Validators: []validator.Int64{int64validator.AtLeast(client.KafkaMinRootGB)}, Description: "Request at least 100 GB. MTN adds a separate 60 GB data disk automatically. Account for both disks when estimating charges."}
		a["plan"] = schema.StringAttribute{Required: true, Description: "Exact catalog plan label or value. MTN recommends G4S8."}
	} else {
		addAdminOrderAttributes(a, rabbitEnv, false)
		desc += " Only the locked single-node RabbitMQ configuration is supported."
	}
	o.Schema = schema.Schema{Description: desc, Attributes: a}
}

func (m *rabbitMQModel) request(ctx context.Context, c *client.Client, group, password string) (client.CatalogOrderRequest, error) {
	return m.order(ctx, c, group, password, client.RabbitMQCode, rabbitEnv)
}

func (m *kafkaModel) request(ctx context.Context, c *client.Client, group, password string) (client.CatalogOrderRequest, error) {
	return m.order(ctx, c, group, password, client.KafkaCode, kafkaEnv)
}

func (m *MessagingModel) order(ctx context.Context, c *client.Client, group, password, code, env string) (client.CatalogOrderRequest, error) {
	in, secret, err := m.values(ctx, m.base(), group, password, env)
	if err != nil {
		return client.CatalogOrderRequest{}, err
	}
	return c.MessagingOrder(ctx, code, in, m.User.ValueString(), secret)
}
