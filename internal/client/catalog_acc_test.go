package client

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Keep the live form check independent of Terraform acceptance and its writes.
type catalogReadTransport struct{ http.RoundTripper }

var catalogReadPath = regexp.MustCompile(`^/api/(catalog-item-types|catalog/types(/[1-9][0-9]*)?)$`)

func (tr catalogReadTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Method != http.MethodGet || r.URL.Scheme != "https" || r.Body != nil || !catalogReadPath.MatchString(r.URL.EscapedPath()) {
		return nil, fmt.Errorf("catalog check blocked a request outside read-only discovery")
	}
	return tr.RoundTripper.RoundTrip(r)
}

func TestLiveCatalogContracts(t *testing.T) {
	if os.Getenv("MTN_CHECK_CATALOG") != "1" {
		t.Skip("use make catalog-check")
	}
	cfg := Config{URL: os.Getenv("MTN_CLOUD_URL"), Token: os.Getenv("MTN_CLOUD_TOKEN"), TokenFile: os.Getenv("MTN_CLOUD_TOKEN_FILE")}
	if (cfg.Token == "") == (cfg.TokenFile == "") {
		t.Fatal("set exactly one of MTN_CLOUD_TOKEN or MTN_CLOUD_TOKEN_FILE")
	}
	api, err := New(cfg)
	if err != nil {
		t.Fatal("cannot configure catalog client")
	}
	api.httpClient.Transport = catalogReadTransport{api.httpClient.Transport}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	items, err := api.ListCatalogItems(ctx)
	if err != nil {
		t.Fatal("cannot read catalog products")
	}
	for code, specific := range map[string]string{
		"MySQLINST01":   "mysqlVersion dbPassword hostCIDRs",
		"Valkey01":      "valkeyVersion adminPassword",
		"PoSQLINST01":   "pgVersion dbPassword hostCIDRs",
		"MariaDB2378":   "mariadbVersion dbPassword hostCIDRs",
		"MongoDBINST01": "mongodbVersion adminPassword hostCIDRs enableAuth",
		"MDBS001":       "db_engine pgVersion mysqlVersion no_nodes adminPassword",
		"MQS001":        "msg_engine rabbitmqVersion no_nodes adminPassword",
		"kaf01":         "kafkaVersion adminPassword",
		"K8S":           "master_plan master_volumes master_network master_securitygroups worker_plan worker_volumes worker_network worker_securitygroups single_node_cluster k8s_master_count k8s_worker_count cni_provider k8s_api_endpoint",
		"mks":           "cluster_layout k8s_version worker_plan worker_volumes wsecuritygroups workerCount podCidr serviceCidr enableAutoscaler autoscalerMinNodes autoscalerMaxNodes",
	} {
		item, err := findCatalogItem(items, 0, code, "")
		if err != nil || !formFlag(item.Enabled) || item.Type != "workflow" || item.Context != "appliance" {
			t.Errorf("cannot verify enabled appliance workflow %s", code)
			continue
		}
		fields, err := api.CatalogFields(ctx, item.ID)
		if err != nil {
			t.Errorf("cannot read catalog form for %s", code)
			continue
		}
		counts := map[string]int{}
		for _, field := range fields {
			counts[field.FieldName]++
		}
		expected := "group-vpn cloud resourcepool name " + specific
		if code != "K8S" {
			expected += " plan networks volumes securitygroups"
		}
		for _, k := range strings.Fields(expected) {
			if counts[k] != 1 {
				t.Errorf("catalog contract changed for %s field %s", code, k)
			}
		}
	}
}
