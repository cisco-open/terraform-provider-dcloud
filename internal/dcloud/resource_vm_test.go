// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

package dcloud

import (
	"context"
	"testing"

	"github.com/cisco-open/dcloud-tb-go-client/tbclient"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

func TestVmUpdatePreservesOptionalSettings(t *testing.T) {
	if err := Provider().InternalValidate(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		cpu  uint64
		uuid string
	}{
		{"omitted", 4, "original"},
		{"configured", 8, "replacement"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			r := resourceVm()
			current := r.Data(nil)
			current.SetId("vm")
			settings := tbclient.VmAdvancedSettings{
				NameInHypervisor: "server",
				BiosUuid:         "original",
				NotStarted:       true,
				EvcMode:          "Westmere",
			}
			config := map[string]interface{}{
				"inventory_vm_id": "inventory",
				"topology_uid":    "topology",
				"network_interfaces": []interface{}{map[string]interface{}{
					"name": "nic", "type": "VMXNET3", "network_uid": "network",
				}},
			}
			for k, v := range config {
				if err := current.Set(k, v); err != nil {
					t.Fatal(err)
				}
			}
			if err := current.Set("cpu_qty", 4); err != nil {
				t.Fatal(err)
			}
			vm := tbclient.Vm{AdvancedSettings: &settings}
			if err := current.Set("advanced_settings", convertAdvancedSettings(vm)); err != nil {
				t.Fatal(err)
			}
			state := current.State()

			config["description"] = "updated"
			if tc.name == "configured" {
				config["cpu_qty"] = 8
				config["advanced_settings"] = []interface{}{map[string]interface{}{
					"name_in_hypervisor":       "server",
					"bios_uuid":                "replacement",
					"not_started":              true,
					"all_disks_non_persistent": false,
					"evc_mode":                 "Westmere",
				}}
			}
			diff, err := r.Diff(ctx, state, terraform.NewResourceConfigRaw(config), nil)
			if err != nil {
				t.Fatal(err)
			}

			// Exercise the SDK update path without contacting the topology service.
			var got tbclient.Vm
			r.UpdateContext = func(ctx context.Context, d *schema.ResourceData, _ interface{}) diag.Diagnostics {
				got = extractVm(d, ctx)
				return nil
			}
			if _, diags := r.Apply(ctx, state, diff, nil); diags.HasError() {
				t.Fatal(diags)
			}
			if got.Description != "updated" || got.CpuQty != tc.cpu {
				t.Fatalf("description=%q CPU=%d, want updated and %d", got.Description, got.CpuQty, tc.cpu)
			}
			settings.BiosUuid = tc.uuid
			if got.AdvancedSettings == nil || *got.AdvancedSettings != settings {
				t.Fatalf("advanced settings=%+v, want %+v", got.AdvancedSettings, settings)
			}
		})
	}
}
