package client

import (
	"encoding/json"
	"testing"
)

func TestAttachmentAdditionsRetainIdentities(t *testing.T) {
	var d attachmentDetails
	if err := json.Unmarshal([]byte(`{"id":1,"plan":{"id":2},"status":"running",
 "volumes":[{"id":7,"name":"root","rootVolume":true,"size":10,"storageType":11,"datastoreId":"auto"}],
 "containerDetails":[{"server":{"interfaces":[{"id":8,"network":{"id":9},"primaryInterface":true}]}}]}`), &d); err != nil {
		t.Fatal(err)
	}
	before := InstanceAttachments{Primary: 9}
	after := InstanceAttachments{Primary: 9, Networks: []int64{12}, Disks: []InstanceVolume{{Name: "logs", SizeGB: 1}}}
	body, err := d.additions(2, before, after)
	if err != nil {
		t.Fatal(err)
	}
	nics := body["networkInterfaces"].([]map[string]any)
	disks := body["volumes"].([]map[string]any)
	if len(nics) != 2 || len(disks) != 2 || nics[0]["id"] != int64(8) || disks[0]["id"] != int64(7) || nics[1]["id"] != nil || disks[1]["id"] != -1 {
		t.Fatalf("incorrect attachment identity: %v", body)
	}
	v := d.Volumes[0]
	v.ID, v.Name, v.RootVolume, v.Size = 21, "logs", false, 1
	d.Volumes = append(d.Volumes, v)
	before.Disks = []InstanceVolume{{Name: "logs", SizeGB: 1}}
	after.allowGrowth = true
	after.Disks[0].SizeGB = 2
	body, err = d.additions(2, before, after)
	if err != nil {
		t.Fatal(err)
	}
	disk := body["volumes"].([]map[string]any)[1]
	if disk["id"] != int64(21) || disk["size"] != int64(2) {
		t.Fatal("growth must keep disk ID")
	}
	cards := d.ContainerDetails[0].Server.Interfaces
	second := cards[0]
	second.PrimaryInterface = false
	second.Network.ID = 10
	before.Networks = []int64{10}
	after.Networks = []int64{10, 12}
	d.ContainerDetails[0].Server.Interfaces = append(cards, cards[0])
	d.ContainerDetails[0].Server.Interfaces[0] = second
	if _, err := d.additions(2, before, after); err == nil {
		t.Fatal("accepted duplicated interface ID")
	}
	d.ContainerDetails[0].Server.Interfaces[0].ID = 11
	body, err = d.additions(2, before, after)
	if err != nil || body["networkInterfaces"].([]map[string]any)[0]["id"] != int64(8) {
		t.Fatal("primary interface must remain first")
	}
	d.ContainerDetails[0].Server.Interfaces[0].ID = 0
	if _, err := d.additions(2, before, after); err == nil {
		t.Fatal("would replace unidentified primary interface")
	}
}

func TestResizeNullPrimaryFlags(t *testing.T) {
	var d InstanceDetail
	if err := json.Unmarshal([]byte(`{"interfaces":[{"network":{"id":9},"primaryInterface":null},{"network":{"id":10},"primaryInterface":null}],
 "containerDetails":[{"server":{"interfaces":[{"network":{"id":10},"primaryInterface":false},{"network":{"id":9},"primaryInterface":true}]}}]}`), &d); err != nil {
		t.Fatal(err)
	}
	vm := d.Normalize()
	if vm.NetworkID != 9 || len(vm.AdditionalNetworkIDs) != 1 || vm.AdditionalNetworkIDs[0] != 10 {
		t.Fatal("failed to recover primary interface from server details")
	}
}
