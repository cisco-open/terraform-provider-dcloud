// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

package dcloud

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/cisco-open/dcloud-tb-go-client/tbclient"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

func TestVmReadKeepsInterfaceOrder(t *testing.T) {
	r := resourceVm()
	ctx := context.Background()
	config := map[string]interface{}{"inventory_vm_id": "inventory", "topology_uid": "topology"}
	var interfaces []interface{}
	for _, name := range []string{"wan", "lan"} {
		interfaces = append(interfaces, map[string]interface{}{"name": name, "type": "VMXNET3", "network_uid": name + "-net"})
	}
	config["network_interfaces"] = interfaces
	data := r.Data(nil)
	data.SetId("vm")
	for k, v := range config {
		if err := data.Set(k, v); err != nil {
			t.Fatal(err)
		}
	}
	vm := extractVm(data, ctx)
	vm.Uid = "vm"
	for i, nic := range vm.VmNetworkInterfaces {
		vm.VmNetworkInterfaces[i].Uid = nic.Name + "-id"
	}
	nics := vm.VmNetworkInterfaces
	nics[0], nics[1] = nics[1], nics[0]
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(vm); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	if diags := r.ReadContext(ctx, data, &tbclient.Client{HostURL: server.URL}); diags.HasError() {
		t.Fatal(diags)
	}
	diff, err := r.Diff(ctx, data.State(), terraform.NewResourceConfigRaw(config), nil)
	if err != nil {
		t.Fatal(err)
	}
	if diff != nil && !diff.Empty() {
		t.Errorf("unexpected diff after refresh: %v", diff.Attributes)
	}
	if got := data.Get("network_interfaces.0.uid"); got != "wan-id" {
		t.Fatalf("first interface UID = %q", got)
	}
}

// A remote rename should stay at the same index and remain visible to Terraform.
func TestKeepInterfaceOrderAfterRefresh(t *testing.T) {
	prior := []interface{}{
		map[string]interface{}{"uid": "first", "name": "wan"},
		map[string]interface{}{"uid": "removed", "name": "old"},
		map[string]interface{}{"uid": "last", "name": "lan"},
	}
	nics := []map[string]interface{}{
		{"uid": "new-a", "name": "added-a"},
		{"uid": "new-b", "name": "added-b"},
		{"uid": "last", "name": "lan"},
		{"uid": "first", "name": "renamed"},
	}
	keepInterfaceOrder(nics, prior)
	for i, want := range []string{"renamed", "lan", "added-a", "added-b"} {
		if nics[i]["name"] != want {
			t.Errorf("interface %d: got %v, want %s", i, nics[i], want)
		}
	}
}
