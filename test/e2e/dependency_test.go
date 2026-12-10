// Copyright 2026 BWI GmbH and Dependency Controller contributors
// SPDX-License-Identifier: Apache-2.0

package e2e

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Dependency Controller E2E", Ordered, func() {
	var subs map[string]string

	BeforeAll(func() {
		subs = map[string]string{
			"COMPUTE_PROVIDER_PATH": "root:" + wsComputeProvider,
			"NETWORK_PROVIDER_PATH": "root:" + wsNetworkProvider,
		}
	})

	It("should create DependencyRule and install webhook", func() {
		By("creating a VPC in consumer1")
		applyFixtureToWS(wsConsumer1, filepath.Join(fixturesDir, "vpc-my-vpc.yaml"), nil)

		By("creating a DependencyRule in the compute-provider workspace")
		applyFixtureToWS(wsComputeProvider, filepath.Join(fixturesDir, "dependencyrule-vm-dependencies.yaml"), subs)

		By("creating a VM referencing the VPC in consumer1")
		applyFixtureToWS(wsConsumer1, filepath.Join(fixturesDir, "vm-my-vm.yaml"), nil)

		By("waiting for the ValidatingWebhookConfiguration in network-provider")
		waitFor(time.Minute, "webhook installed in network-provider", func() error {
			_, err := kcpctlNoFail(wsNetworkProvider, "get", "validatingwebhookconfiguration", "dependency-controller")
			return err
		})
	})

	It("should block VPC deletion while a VM references it", func() {
		waitFor(time.Minute, "webhook blocks VPC deletion", func() error {
			out, err := kcpctlNoFail(wsConsumer1, "delete", "vpc", "my-vpc", "--namespace", "default")
			if err == nil {
				// Deletion succeeded — recreate and retry.
				applyFixtureToWS(wsConsumer1, filepath.Join(fixturesDir, "vpc-my-vpc.yaml"), nil)
				return fmt.Errorf("deletion was not blocked, recreated VPC")
			}
			if strings.Contains(out, "still referenced by") {
				return nil
			}

			return fmt.Errorf("unexpected output: %s", out)
		})
	})

	It("should block Subnet deletion while a VM lists it in subnetRefs", func() {
		By("creating the subnets in consumer1")
		applyFixtureToWS(wsConsumer1, filepath.Join(fixturesDir, "subnet-my-subnet-a.yaml"), nil)
		applyFixtureToWS(wsConsumer1, filepath.Join(fixturesDir, "subnet-my-subnet-b.yaml"), nil)
		applyFixtureToWS(wsConsumer1, filepath.Join(fixturesDir, "subnet-free-subnet.yaml"), nil)

		By("waiting for the webhook to block deletion of the second listed subnet")
		waitFor(time.Minute, "webhook blocks my-subnet-b deletion", func() error {
			out, err := kcpctlNoFail(wsConsumer1, "delete", "subnet", "my-subnet-b", "--namespace", "default")
			if err == nil {
				applyFixtureToWS(wsConsumer1, filepath.Join(fixturesDir, "subnet-my-subnet-b.yaml"), nil)
				return fmt.Errorf("deletion was not blocked, recreated subnet")
			}
			if strings.Contains(out, "still referenced by") && strings.Contains(out, "VirtualMachine/my-vm") {
				return nil
			}

			return fmt.Errorf("unexpected output: %s", out)
		})

		By("deleting a subnet no VM lists")
		waitFor(30*time.Second, "free-subnet deletion allowed", func() error {
			_, err := kcpctlNoFail(wsConsumer1, "delete", "subnet", "free-subnet", "--namespace", "default")
			return err
		})
	})

	It("should still block VPC deletion when one of multiple dependents is removed", func() {
		By("creating a second VM referencing the same VPC")
		applyFixtureToWS(wsConsumer1, filepath.Join(fixturesDir, "vm-second-vm.yaml"), nil)

		By("waiting for second VM to be indexed")
		waitFor(30*time.Second, "second VM indexed", func() error {
			out, err := kcpctlNoFail(wsConsumer1, "delete", "vpc", "my-vpc", "--namespace", "default")
			if err != nil && strings.Contains(out, "second-vm") {
				return nil
			}

			return fmt.Errorf("second-vm not yet in blockers: %s", out)
		})

		By("deleting the first VM")
		kcpctl(wsConsumer1, "delete", "virtualmachine", "my-vm", "--namespace", "default")

		By("verifying VPC deletion is still blocked by second-vm")
		waitFor(30*time.Second, "VPC still blocked by second-vm", func() error {
			out, err := kcpctlNoFail(wsConsumer1, "delete", "vpc", "my-vpc", "--namespace", "default")
			if err == nil {
				applyFixtureToWS(wsConsumer1, filepath.Join(fixturesDir, "vpc-my-vpc.yaml"), nil)
				return fmt.Errorf("deletion was not blocked, recreated VPC")
			}
			if strings.Contains(out, "still referenced by") {
				return nil
			}

			return fmt.Errorf("unexpected output: %s", out)
		})

		By("deleting the second VM")
		kcpctl(wsConsumer1, "delete", "virtualmachine", "second-vm", "--namespace", "default")

		By("verifying VPC deletion now succeeds")
		waitFor(time.Minute, "VPC deletion allowed after all VMs removed", func() error {
			_, err := kcpctlNoFail(wsConsumer1, "delete", "vpc", "my-vpc", "--namespace", "default")
			return err
		})
	})

	It("should not affect consumer2 where there are no VMs", func() {
		applyFixtureToWS(wsConsumer2, filepath.Join(fixturesDir, "vpc-isolated-vpc.yaml"), nil)

		waitFor(30*time.Second, "VPC deletion succeeds in consumer2", func() error {
			_, err := kcpctlNoFail(wsConsumer2, "delete", "vpc", "isolated-vpc", "--namespace", "default")
			return err
		})
	})

	It("should block VPC deletion in consumer2 (may be on a different shard)", func() {
		// consumer2 may be scheduled on a different shard than consumer1,
		// validating that webhook protection works regardless of shard placement.
		By("creating a VPC in consumer2")
		applyFixtureToWS(wsConsumer2, filepath.Join(fixturesDir, "vpc-shard-vpc.yaml"), nil)

		By("creating a VM referencing the VPC in consumer2")
		applyFixtureToWS(wsConsumer2, filepath.Join(fixturesDir, "vm-shard-vm.yaml"), nil)

		By("waiting for the webhook to block shard-vpc deletion")
		waitFor(time.Minute, "webhook blocks shard-vpc deletion", func() error {
			out, err := kcpctlNoFail(wsConsumer2, "delete", "vpc", "shard-vpc", "--namespace", "default")
			if err == nil {
				applyFixtureToWS(wsConsumer2, filepath.Join(fixturesDir, "vpc-shard-vpc.yaml"), nil)
				return fmt.Errorf("deletion was not blocked, recreated VPC")
			}
			if strings.Contains(out, "still referenced by") {
				return nil
			}

			return fmt.Errorf("unexpected output: %s", out)
		})

		By("deleting the VM to release the VPC")
		kcpctl(wsConsumer2, "delete", "virtualmachine", "shard-vm", "--namespace", "default")

		By("verifying VPC deletion now succeeds")
		waitFor(time.Minute, "shard-vpc deletion allowed after VM removed", func() error {
			_, err := kcpctlNoFail(wsConsumer2, "delete", "vpc", "shard-vpc", "--namespace", "default")
			return err
		})
	})

	It("should allow deletion when skip-protection annotation is set", func() {
		By("creating a VPC and VM in consumer1")
		applyFixtureToWS(wsConsumer1, filepath.Join(fixturesDir, "vpc-skip-vpc.yaml"), nil)
		applyFixtureToWS(wsConsumer1, filepath.Join(fixturesDir, "vm-skip-vm.yaml"), nil)

		By("waiting for webhook to block skip-vpc deletion")
		waitFor(time.Minute, "webhook blocks skip-vpc deletion", func() error {
			out, err := kcpctlNoFail(wsConsumer1, "delete", "vpc", "skip-vpc", "--namespace", "default")
			if err == nil {
				applyFixtureToWS(wsConsumer1, filepath.Join(fixturesDir, "vpc-skip-vpc.yaml"), nil)
				return fmt.Errorf("deletion was not blocked, recreated VPC")
			}
			if strings.Contains(out, "still referenced by") {
				return nil
			}

			return fmt.Errorf("unexpected output: %s", out)
		})

		By("annotating VPC with skip-protection")
		kcpctl(wsConsumer1, "annotate", "vpc", "skip-vpc", "--namespace", "default",
			"dependencies.opendefense.cloud/skip-protection=true")

		By("verifying VPC deletion succeeds despite active dependent")
		waitFor(30*time.Second, "skip-protection allows deletion", func() error {
			_, err := kcpctlNoFail(wsConsumer1, "delete", "vpc", "skip-vpc", "--namespace", "default")
			return err
		})

		By("cleaning up the orphaned VM")
		kcpctlNoFail(wsConsumer1, "delete", "virtualmachine", "skip-vm", "--namespace", "default") //nolint:errcheck
	})

	It("should remove webhook after DependencyRule is deleted", func() {
		By("creating VPC and VM for cleanup test")
		applyFixtureToWS(wsConsumer1, filepath.Join(fixturesDir, "vpc-cleanup-vpc.yaml"), nil)
		applyFixtureToWS(wsConsumer1, filepath.Join(fixturesDir, "vm-cleanup-vm.yaml"), nil)

		By("waiting for webhook to block cleanup-vpc deletion")
		waitFor(time.Minute, "webhook blocks cleanup-vpc deletion", func() error {
			out, err := kcpctlNoFail(wsConsumer1, "delete", "vpc", "cleanup-vpc", "--namespace", "default")
			if err == nil {
				applyFixtureToWS(wsConsumer1, filepath.Join(fixturesDir, "vpc-cleanup-vpc.yaml"), nil)
				return fmt.Errorf("deletion was not blocked, recreated VPC")
			}
			if strings.Contains(out, "still referenced by") {
				return nil
			}

			return fmt.Errorf("unexpected output: %s", out)
		})

		By("deleting the DependencyRule")
		kcpctl(wsComputeProvider, "delete", "dependencyrule", "vm-dependencies")

		By("waiting for webhook removal from network-provider")
		waitFor(time.Minute, "webhook removed from network-provider", func() error {
			_, err := kcpctlNoFail(wsNetworkProvider, "get", "validatingwebhookconfiguration", "dependency-controller")
			if err != nil {
				return nil // not found = removed
			}

			return fmt.Errorf("webhook still exists")
		})

		By("verifying VPC deletion now succeeds")
		Expect(func() error {
			_, err := kcpctlNoFail(wsConsumer1, "delete", "vpc", "cleanup-vpc", "--namespace", "default")
			return err
		}()).To(Succeed())

		// Clean up remaining resources.
		kcpctlNoFail(wsConsumer1, "delete", "virtualmachine", "cleanup-vm", "--namespace", "default") //nolint:errcheck
	})

	It("should restore protection after DependencyRule is recreated", func() {
		By("creating a VPC and VM in consumer1")
		applyFixtureToWS(wsConsumer1, filepath.Join(fixturesDir, "vpc-recreate-vpc.yaml"), nil)
		applyFixtureToWS(wsConsumer1, filepath.Join(fixturesDir, "vm-recreate-vm.yaml"), nil)

		By("recreating the DependencyRule")
		applyFixtureToWS(wsComputeProvider, filepath.Join(fixturesDir, "dependencyrule-vm-dependencies.yaml"), subs)

		By("waiting for webhook to be reinstalled in network-provider")
		waitFor(time.Minute, "webhook reinstalled in network-provider", func() error {
			_, err := kcpctlNoFail(wsNetworkProvider, "get", "validatingwebhookconfiguration", "dependency-controller")
			return err
		})

		By("waiting for webhook to block recreate-vpc deletion")
		waitFor(time.Minute, "webhook blocks recreate-vpc deletion after rule recreation", func() error {
			out, err := kcpctlNoFail(wsConsumer1, "delete", "vpc", "recreate-vpc", "--namespace", "default")
			if err == nil {
				applyFixtureToWS(wsConsumer1, filepath.Join(fixturesDir, "vpc-recreate-vpc.yaml"), nil)
				return fmt.Errorf("deletion was not blocked, recreated VPC")
			}
			if strings.Contains(out, "still referenced by") {
				return nil
			}

			return fmt.Errorf("unexpected output: %s", out)
		})

		By("cleaning up")
		kcpctlNoFail(wsConsumer1, "delete", "virtualmachine", "recreate-vm", "--namespace", "default") //nolint:errcheck
		waitFor(30*time.Second, "recreate-vpc deletion after cleanup", func() error {
			_, err := kcpctlNoFail(wsConsumer1, "delete", "vpc", "recreate-vpc", "--namespace", "default")
			return err
		})
		kcpctlNoFail(wsComputeProvider, "delete", "dependencyrule", "vm-dependencies") //nolint:errcheck
	})

	It("should propagate in-place DependencyRule updates to the webhook", func() {
		// Patching a live rule's fieldRef to point at a non-existent path
		// must cause the webhook's rule registry to re-evaluate dependents
		// — there are now zero matches, so deletion must be allowed without
		// the user touching VMs or recreating the rule.

		By("creating the DependencyRule and a VPC+VM that triggers protection")
		applyFixtureToWS(wsComputeProvider, filepath.Join(fixturesDir, "dependencyrule-vm-dependencies.yaml"), subs)
		applyFixtureToWS(wsConsumer1, filepath.Join(fixturesDir, "vpc-update-vpc.yaml"), nil)
		applyFixtureToWS(wsConsumer1, filepath.Join(fixturesDir, "vm-update-vm.yaml"), nil)

		By("waiting for the webhook to block update-vpc deletion under the original fieldPath")
		waitFor(time.Minute, "webhook blocks update-vpc deletion", func() error {
			out, err := kcpctlNoFail(wsConsumer1, "delete", "vpc", "update-vpc", "--namespace", "default")
			if err == nil {
				applyFixtureToWS(wsConsumer1, filepath.Join(fixturesDir, "vpc-update-vpc.yaml"), nil)
				return fmt.Errorf("deletion was not blocked, recreated VPC")
			}
			if strings.Contains(out, "still referenced by") {
				return nil
			}

			return fmt.Errorf("unexpected output: %s", out)
		})

		By("patching the rule's fieldRef.path to a non-existent field")
		kcpctl(wsComputeProvider, "patch", "dependencyrule", "vm-dependencies",
			"--type=json",
			"-p", `[{"op":"replace","path":"/spec/dependencies/0/fieldRef/path","value":".spec.notarealfield"}]`)

		By("verifying the webhook now allows deletion (rule update propagated, no recreate)")
		waitFor(time.Minute, "rule update propagated to webhook registry", func() error {
			_, err := kcpctlNoFail(wsConsumer1, "delete", "vpc", "update-vpc", "--namespace", "default")
			return err
		})

		By("cleaning up")
		kcpctlNoFail(wsConsumer1, "delete", "virtualmachine", "update-vm", "--namespace", "default") //nolint:errcheck
		kcpctlNoFail(wsComputeProvider, "delete", "dependencyrule", "vm-dependencies")               //nolint:errcheck
	})
})
