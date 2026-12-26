// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

package dcloud

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/cisco-open/dcloud-tb-go-client/tbclient"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func TestOrderReadDiagnostics(t *testing.T) {
	for name, resource := range map[string]*schema.Resource{
		"vm_start": resourceVmStartOrder(),
		"vm_stop":  resourceVmStopOrder(),
		"hw_start": resourceHwStartOrder(),
	} {
		for _, scenario := range []string{"delete_lookup_error", "refresh_error", "success"} {
			t.Run(name+"/"+scenario, func(t *testing.T) {
				var writes int32
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					if r.Method == http.MethodPut {
						atomic.AddInt32(&writes, 1)
					}
					if scenario == "delete_lookup_error" || (scenario == "refresh_error" && r.Method == http.MethodGet && atomic.LoadInt32(&writes) > 0) {
						w.WriteHeader(http.StatusServiceUnavailable)
						io.WriteString(w, "[]")
						return
					}
					io.WriteString(w, `{"uid":"order","topology":{"uid":"topology"},"ordered":true,"positions":[]}`)
				}))
				defer server.Close()
				client := &tbclient.Client{HostURL: server.URL}
				data := schema.TestResourceDataRaw(t, resource.Schema, map[string]interface{}{"topology_uid": "topology", "ordered": true})
				if scenario == "delete_lookup_error" {
					data.SetId("order")
					if diags := resource.DeleteContext(context.Background(), data, client); !diags.HasError() || atomic.LoadInt32(&writes) != 0 {
						t.Fatalf("expected lookup error without a write, got %v", diags)
					}
					return
				}
				diags := resource.CreateContext(context.Background(), data, client)
				if atomic.LoadInt32(&writes) != 1 || data.Id() != "order" || diags.HasError() != (scenario == "refresh_error") {
					t.Fatalf("writes=%d id=%q diagnostics=%v", atomic.LoadInt32(&writes), data.Id(), diags)
				}
			})
		}
	}
}
