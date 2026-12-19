package client

import (
	"fmt"
	"net/http"
	"testing"
)

func TestContainerEngineOrder(t *testing.T) {
	c, stop := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /api/clusters":
			fmt.Fprint(w, `{"clusters":[],"meta":{"total":0}}`)
		case "GET /api/instances":
			fmt.Fprint(w, `{"instances":[]}`)
		case "GET /api/groups":
			fmt.Fprint(w, `{"meta":{"total":1},"groups":[{"id":1,"name":"site","cloudIds":[2]}]}`)
		case "GET /api/options/zonePools":
			fmt.Fprint(w, `{"data":[{"id":6,"name":"project","value":"pool-6"}]}`)
		case "GET /api/networks/10":
			fmt.Fprint(w, `{"network":{"id":10,"site":{"id":1},"zone":{"id":2},"zonePool":{"id":6},"cidr":"192.168.1.0/24","active":true}}`)
		case "GET /api/options/zoneSecurityGroup":
			fmt.Fprint(w, `{"data":[{"id":4,"name":"default"}]}`)
		case "GET /api/catalog-item-types":
			fmt.Fprint(w, `{"catalogItemTypes":[{"id":8,"name":"MTN Container Engine","code":"mks","enabled":true,"context":"appliance","type":"workflow"}]}`)
		case "GET /api/catalog/types/8":
			fmt.Fprint(w, `{"catalogItemType":{"id":8,"optionTypes":[
 {"fieldName":"group-vpn","type":"group"},{"fieldName":"cloud","type":"cloud"},
 {"fieldName":"resourcepool","type":"resourcePool"},{"fieldName":"name","type":"text"},
 {"id":11,"fieldName":"plan","type":"select","dependsOnCode":"resourcepool"},
 {"id":12,"fieldName":"worker_plan","type":"select","dependsOnCode":"resourcepool"},
 {"id":13,"fieldName":"k8s_version","type":"select"},{"id":14,"fieldName":"cluster_layout","type":"select"},
 {"fieldName":"volumes","type":"diskManager"},{"fieldName":"worker_volumes","type":"diskManager"},
 {"fieldName":"networks","type":"networkManager"},{"fieldName":"workerCount","type":"number","minVal":1},
 {"fieldName":"securitygroups","type":"secGroup"},{"fieldName":"wsecuritygroups","type":"secGroup"},
 {"fieldName":"podCidr","type":"text"},{"fieldName":"serviceCidr","type":"text"},
 {"fieldName":"enableAutoscaler","type":"checkbox"},
 {"fieldName":"autoscalerMinNodes","type":"number","defaultValue":"3","visibleOnCode":"enableAutoscaler"},
 {"fieldName":"autoscalerMaxNodes","type":"number","defaultValue":"10","visibleOnCode":"enableAutoscaler"}
 ]}}`)
		case "GET /api/options/list":
			options := map[string]string{"11": `{"name":"G2S2","value":25}`, "12": `{"name":"G2S2","value":28}`, "13": `{"name":"1.35.3","value":"1.35.3-1.1"}`, "14": `{"name":"Single","value":"single"}`}
			fmt.Fprintf(w, `{"data":[%s]}`, options[r.URL.Query().Get("optionTypeId")])
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
	})
	defer stop()
	in := ContainerEngineInput{CatalogVMInput: CatalogVMInput{Group: "site", CloudID: 2, ResourcePool: "pool-6", Name: "demo", Plan: "G2S2", Version: "1.35.3", NetworkID: 10, RootVolumeSize: 20, SecurityGroups: []string{"default"}}, Layout: "single", Workers: 1, PodCIDR: "10.244.0.0/16", ServiceCIDR: "10.96.0.0/12"}
	req, err := c.ContainerEngineOrder(t.Context(), in)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := c.prepareCatalogOrder(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	v := payload["order"].(map[string]any)["items"].([]any)[0].(map[string]any)["config"].(map[string]any)
	if v["plan"] != int64(25) || v["worker_plan"] != int64(28) || v["k8s_version"] != "1.35.3-1.1" || v["workerCount"] != int64(1) || v["enableAutoscaler"] != "off" || v["autoscalerMinNodes"] != nil || v["autoscalerMaxNodes"] != nil {
		t.Fatalf("unexpected managed order: %v", v)
	}
	in.ServiceCIDR = "192.168.0.0/16"
	if _, err = c.ContainerEngineOrder(t.Context(), in); err == nil {
		t.Fatal("accepted service range overlapping node subnet")
	}
}
