//go:build (standaloneVm || vm || ALL || functional) && !skipStandaloneVm

package vcd

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

func TestAccVcdVAppAndVmWithComputePolicies(t *testing.T) {
	preTestChecks(t)
	skipIfNotSysAdmin(t)

	var params = StringMap{
		"Name":                      t.Name(),
		"Org":                       testConfig.VCD.Org,
		"PvdcName":                  testConfig.VCD.NsxtProviderVdc.Name,
		"VmGroupName":               testConfig.VCD.NsxtProviderVdc.PlacementPolicyVmGroup,
		"Catalog":                   testConfig.VCD.Catalog.NsxtBackedCatalogName,
		"Media":                     testConfig.Media.NsxtBackedMediaName,
		"ProviderVdc":               testConfig.VCD.NsxtProviderVdc.Name,
		"NetworkPool":               testConfig.VCD.NsxtProviderVdc.NetworkPool,
		"ProviderVdcStorageProfile": testConfig.VCD.NsxtProviderVdc.StorageProfile,
	}
	testParamsNotEmpty(t, params)

	params["SizingPolicy"] = " "
	params["PlacementPolicy"] = " "
	params["PowerCycle"] = " "
	params["FuncName"] = t.Name() + "1-CreateWithDefault"
	createWithDefaultHcl := templateFill(testAccCheckVcdVappVmAndVmWithComputePolicies, params)

	params["SizingPolicy"] = "sizing_policy_id = vcd_vm_sizing_policy.sizing1.id"
	params["PlacementPolicy"] = "placement_policy_id = \"\""
	params["FuncName"] = t.Name() + "2-RemovePlacementAndAssignSizing"
	removePlacementAndAssignSizingHcl := templateFill(testAccCheckVcdVappVmAndVmWithComputePolicies, params)

	params["SizingPolicy"] = "sizing_policy_id = vcd_vm_sizing_policy.sizing1.id"
	params["PlacementPolicy"] = " "
	params["FuncName"] = t.Name() + "3-CreateWithPolicies"
	createWithSizingPolicy := templateFill(testAccCheckVcdVappVmAndVmWithComputePolicies, params)

	// Enable power_cycle_on_placement_policy_change in the same apply that changes the placement policy
	params["SizingPolicy"] = "sizing_policy_id = \"\""
	params["PlacementPolicy"] = "placement_policy_id = vcd_vm_placement_policy.placement1.id"
	params["PowerCycle"] = "power_cycle_on_placement_policy_change = true"
	params["FuncName"] = t.Name() + "4-ChangeToPlacementPolicy"
	changeToPlacementPolicyHcl := templateFill(testAccCheckVcdVappVmAndVmWithComputePolicies, params)

	params["SizingPolicy"] = "sizing_policy_id = vcd_vm_sizing_policy.sizing1.id"
	params["PlacementPolicy"] = "placement_policy_id = vcd_vm_placement_policy.placement1.id"
	params["FuncName"] = t.Name() + "5-BothPolicies"
	bothPoliciesHcl := templateFill(testAccCheckVcdVappVmAndVmWithComputePolicies, params)

	if vcdShortTest {
		t.Skip(acceptanceTestsSkipped)
		return
	}

	debugPrintf("#[DEBUG] CONFIGURATION 1: %s\n", createWithDefaultHcl)
	debugPrintf("#[DEBUG] CONFIGURATION 2: %s\n", removePlacementAndAssignSizingHcl)
	debugPrintf("#[DEBUG] CONFIGURATION 3: %s\n", createWithSizingPolicy)
	debugPrintf("#[DEBUG] CONFIGURATION 4: %s\n", changeToPlacementPolicyHcl)
	debugPrintf("#[DEBUG] CONFIGURATION 5: %s\n", bothPoliciesHcl)

	// Step 4 must power cycle both VMs, as it enables power_cycle_on_placement_policy_change while it changes the
	// placement policy. The VMs are powered on before and after, so count the tasks that stopped each VM.
	vmNames := []string{t.Name() + "_vm", t.Name() + "_vapp_vm"}
	stoppedBeforeStep4 := map[string]int{}
	var stoppedBeforeStep4Err error
	countStoppedBeforeStep4 := func() {
		for _, vmName := range vmNames {
			stoppedBeforeStep4[vmName], stoppedBeforeStep4Err = countVmStoppedTasks(t.Name(), vmName)
			if stoppedBeforeStep4Err != nil {
				return
			}
		}
	}
	checkStoppedInStep4 := func(s *terraform.State) error {
		if stoppedBeforeStep4Err != nil {
			return fmt.Errorf("error counting stop tasks before the placement policy change: %s", stoppedBeforeStep4Err)
		}
		for _, vmName := range vmNames {
			stopped, err := countVmStoppedTasks(t.Name(), vmName)
			if err != nil {
				return err
			}
			if stopped <= stoppedBeforeStep4[vmName] {
				return fmt.Errorf("VM %s was not powered off for the placement policy change", vmName)
			}
		}
		return nil
	}

	resource.Test(t, resource.TestCase{
		ProviderFactories: testAccProviders,
		CheckDestroy:      testAccCheckVcdStandaloneVmDestroyByVdc(t.Name()),
		Steps: []resource.TestStep{
			{
				Config: createWithDefaultHcl,
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCheckVcdStandaloneVmExistsByVdc(t.Name(), t.Name()+"_vm", "vcd_vm."+t.Name()),
					testAccCheckVcdStandaloneVmExistsByVdc(t.Name(), t.Name()+"_vapp_vm", "vcd_vapp_vm."+t.Name()),
					// Standalone VM
					resource.TestCheckResourceAttr("vcd_vm."+t.Name(), "name", t.Name()+"_vm"),
					resource.TestCheckResourceAttr("vcd_vm."+t.Name(), "sizing_policy_id", ""),
					resource.TestCheckResourceAttrPair("vcd_vm."+t.Name(), "placement_policy_id", "vcd_vm_placement_policy.placement1", "id"),
					// vApp VM
					resource.TestCheckResourceAttr("vcd_vapp_vm."+t.Name(), "name", t.Name()+"_vapp_vm"),
					resource.TestCheckResourceAttr("vcd_vapp_vm."+t.Name(), "sizing_policy_id", ""),
					resource.TestCheckResourceAttrPair("vcd_vapp_vm."+t.Name(), "placement_policy_id", "vcd_vm_placement_policy.placement1", "id"),
				),
			},
			{
				Config: removePlacementAndAssignSizingHcl,
				Check: resource.ComposeAggregateTestCheckFunc(
					// Standalone VM
					resource.TestCheckResourceAttrPair("vcd_vm."+t.Name(), "sizing_policy_id", "vcd_vm_sizing_policy.sizing1", "id"),
					resource.TestCheckResourceAttr("vcd_vm."+t.Name(), "placement_policy_id", ""),
					// vApp VM
					resource.TestCheckResourceAttrPair("vcd_vapp_vm."+t.Name(), "sizing_policy_id", "vcd_vm_sizing_policy.sizing1", "id"),
					resource.TestCheckResourceAttr("vcd_vapp_vm."+t.Name(), "placement_policy_id", ""),
				),
			},
			{
				Config: createWithSizingPolicy,
				Taint:  []string{"vcd_vm." + t.Name(), "vcd_vapp_vm." + t.Name()},
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCheckVcdStandaloneVmExistsByVdc(t.Name(), t.Name()+"_vm", "vcd_vm."+t.Name()),
					testAccCheckVcdStandaloneVmExistsByVdc(t.Name(), t.Name()+"_vapp_vm", "vcd_vapp_vm."+t.Name()),
					// Standalone VM
					resource.TestCheckResourceAttrPair("vcd_vm."+t.Name(), "sizing_policy_id", "vcd_vm_sizing_policy.sizing1", "id"),
					resource.TestCheckResourceAttr("vcd_vm."+t.Name(), "placement_policy_id", ""),
					// vApp VM
					resource.TestCheckResourceAttrPair("vcd_vapp_vm."+t.Name(), "sizing_policy_id", "vcd_vm_sizing_policy.sizing1", "id"),
					resource.TestCheckResourceAttr("vcd_vapp_vm."+t.Name(), "placement_policy_id", ""),
				),
			},
			{
				Config:    changeToPlacementPolicyHcl,
				PreConfig: countStoppedBeforeStep4,
				Check: resource.ComposeAggregateTestCheckFunc(
					checkStoppedInStep4,
					// Standalone VM
					resource.TestCheckResourceAttr("vcd_vm."+t.Name(), "sizing_policy_id", ""),
					resource.TestCheckResourceAttrPair("vcd_vm."+t.Name(), "placement_policy_id", "vcd_vm_placement_policy.placement1", "id"),
					resource.TestCheckResourceAttr("vcd_vm."+t.Name(), "power_cycle_on_placement_policy_change", "true"),
					resource.TestCheckResourceAttr("vcd_vm."+t.Name(), "status_text", "POWERED_ON"),
					// vApp VM
					resource.TestCheckResourceAttr("vcd_vapp_vm."+t.Name(), "sizing_policy_id", ""),
					resource.TestCheckResourceAttrPair("vcd_vapp_vm."+t.Name(), "placement_policy_id", "vcd_vm_placement_policy.placement1", "id"),
					resource.TestCheckResourceAttr("vcd_vapp_vm."+t.Name(), "power_cycle_on_placement_policy_change", "true"),
					resource.TestCheckResourceAttr("vcd_vapp_vm."+t.Name(), "status_text", "POWERED_ON"),
				),
			},
			{
				Config: bothPoliciesHcl,
				Check: resource.ComposeAggregateTestCheckFunc(
					// Standalone VM
					resource.TestCheckResourceAttrPair("vcd_vm."+t.Name(), "sizing_policy_id", "vcd_vm_sizing_policy.sizing1", "id"),
					resource.TestCheckResourceAttrPair("vcd_vm."+t.Name(), "placement_policy_id", "vcd_vm_placement_policy.placement1", "id"),
					// vApp VM
					resource.TestCheckResourceAttrPair("vcd_vapp_vm."+t.Name(), "sizing_policy_id", "vcd_vm_sizing_policy.sizing1", "id"),
					resource.TestCheckResourceAttrPair("vcd_vapp_vm."+t.Name(), "placement_policy_id", "vcd_vm_placement_policy.placement1", "id"),
				),
			},
		},
	})
	postTestChecks(t)
}

const testAccCheckVcdVappVmAndVmWithComputePolicies = `
data "vcd_provider_vdc" "pvdc" {
  name = "{{.PvdcName}}"
}

data "vcd_vm_group" "vmgroup" {
  name            = "{{.VmGroupName}}"
  provider_vdc_id = data.vcd_provider_vdc.pvdc.id
}

resource "vcd_vm_placement_policy" "placement1" {
  name            = "placement1"
  provider_vdc_id = data.vcd_provider_vdc.pvdc.id
  vm_group_ids    = [data.vcd_vm_group.vmgroup.id]
}

resource "vcd_vm_placement_policy" "placement2" {
  name            = "placement2"
  provider_vdc_id = data.vcd_provider_vdc.pvdc.id
  vm_group_ids    = [data.vcd_vm_group.vmgroup.id]
}

resource "vcd_vm_sizing_policy" "sizing1" {
  name        = "sizing1"
}

resource "vcd_vm_sizing_policy" "sizing2" {
  name        = "sizing2"
}

resource "vcd_org_vdc" "{{.Name}}" {
  name = "{{.Name}}"
  org  = "{{.Org}}"

  allocation_model  = "AllocationVApp"
  network_pool_name = "{{.NetworkPool}}"
  provider_vdc_name = data.vcd_provider_vdc.pvdc.name

  compute_capacity {
    cpu {
      allocated = "0"
      limit     = "0"
    }

    memory {
      allocated = "0"
      limit     = "0"
    }
  }

  storage_profile {
    name     = "{{.ProviderVdcStorageProfile}}"
    enabled  = true
    limit    = 20240
    default  = true
  }
  enabled                    = true
  enable_thin_provisioning   = true
  enable_fast_provisioning   = true
  delete_force               = true
  delete_recursive           = true

  default_compute_policy_id   = vcd_vm_placement_policy.placement1.id
  vm_sizing_policy_ids        = [vcd_vm_sizing_policy.sizing1.id, vcd_vm_sizing_policy.sizing2.id]
  vm_placement_policy_ids     = [vcd_vm_placement_policy.placement1.id, vcd_vm_placement_policy.placement2.id]
}

resource "vcd_vapp" "{{.Name}}" {
  org         = "{{.Org}}"
  vdc         = vcd_org_vdc.{{.Name}}.name
  name        = "{{.Name}}"
  description = "{{.Name}}"
}

resource "vcd_vapp_vm" "{{.Name}}" {
  vdc              = vcd_vapp.{{.Name}}.vdc
  vapp_name        = vcd_vapp.{{.Name}}.name
  name             = "{{.Name}}_vapp_vm"
  memory           = 512
  cpus             = 1
  cpu_cores        = 1
  os_type          = "sles11_64Guest"
  hardware_version = "vmx-14"
  computer_name    = "foo"
  catalog_name     = "{{.Catalog}}"
  boot_image       = "{{.Media}}"
  power_on         = "true"

  {{.SizingPolicy}}
  {{.PlacementPolicy}}
  {{.PowerCycle}}
}

resource "vcd_vm" "{{.Name}}" {
  name              = "{{.Name}}_vm"
  org               = "{{.Org}}"
  vdc               = vcd_org_vdc.{{.Name}}.name
  memory            = 512
  cpus              = 1
  cpu_cores         = 1
  os_type           = "sles11_64Guest"
  hardware_version  = "vmx-14"
  computer_name     = "foo"
  catalog_name      = "{{.Catalog}}"
  boot_image        = "{{.Media}}"
  power_on          = "true"

  {{.SizingPolicy}}
  {{.PlacementPolicy}}
  {{.PowerCycle}}
}
`

// countVmStoppedTasks returns the number of tasks that stopped the VM with the given name in the given VDC
func countVmStoppedTasks(vdcName, vmName string) (int, error) {
	conn := createTemporaryVCDConnection(false)
	_, vdc, err := conn.GetOrgAndVdc(testConfig.VCD.Org, vdcName)
	if err != nil {
		return 0, fmt.Errorf(errorRetrievingVdcFromOrg, vdcName, testConfig.VCD.Org, err)
	}
	vm, err := vdc.QueryVmByName(vmName)
	if err != nil {
		return 0, fmt.Errorf("error retrieving VM %s: %s", vmName, err)
	}
	// Query only the tasks of this VM, so that other tasks in the Org cannot push them out of the result
	tasks, err := conn.Client.QueryTaskList(map[string]string{"object": vm.VM.HREF})
	if err != nil {
		return 0, fmt.Errorf("error retrieving tasks of VM %s: %s", vmName, err)
	}
	stopped := 0
	for _, task := range tasks {
		if strings.Contains(task.OperationFull, "Stopped") {
			stopped++
		}
	}
	return stopped, nil
}
