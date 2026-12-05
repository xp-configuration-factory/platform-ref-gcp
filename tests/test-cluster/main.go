// Package main generates the composition test for the Cluster composition.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"k8s.io/utils/ptr"
	"sigs.k8s.io/yaml"

	protectionv1beta1 "dev.upbound.io/models/io/crossplane/protection/v1beta1"
	metav1 "dev.upbound.io/models/io/k8s/meta/v1"
	metav1alpha1 "dev.upbound.io/models/io/upbound/dev/meta/v1alpha1"
	gcpv1alpha1 "dev.upbound.io/models/io/upbound/platform/gcp/v1alpha1"
	gitopsv1alpha1 "dev.upbound.io/models/io/upbound/platform/gitops/v1alpha1"
	observev1alpha1 "dev.upbound.io/models/io/upbound/platform/observe/v1alpha1"
)

const (
	compositionPath = "apis/cluster/composition.yaml"
	xrPath          = "examples/cluster-xr.yaml"
	xrdPath         = "apis/cluster/definition.yaml"

	crnAnnotation = "crossplane.io/composition-resource-name"
	compositeKey  = "crossplane.io/composite"
	platformID    = "platform-ref-gcp"
)

func main() {
	// Network composite resource.
	network := gcpv1alpha1.Network{
		APIVersion: ptr.To(gcpv1alpha1.NetworkAPIVersiongcpPlatformUpboundIoV1Alpha1),
		Kind:       ptr.To(gcpv1alpha1.NetworkKindNetwork),
		Metadata: meta("composite-network-gcp", "composite-network-gcp",
			map[string]string{compositeKey: platformID}, nil),
		Spec: &gcpv1alpha1.NetworkSpec{
			Parameters: &gcpv1alpha1.NetworkSpecParameters{
				ID:                 ptr.To(platformID),
				Region:             ptr.To("us-west2"),
				ManagementPolicies: &[]gcpv1alpha1.NetworkSpecParametersManagementPoliciesItem{"*"},
				ProviderConfigName: ptr.To("default"),
			},
		},
	}

	// GKE composite resource.
	gke := gcpv1alpha1.GKE{
		APIVersion: ptr.To(gcpv1alpha1.GKEApiVersiongcpPlatformUpboundIoV1Alpha1),
		Kind:       ptr.To(gcpv1alpha1.GKEKindGKE),
		Metadata: meta("composite-cluster-gke", "composite-cluster-gke",
			map[string]string{
				compositeKey: platformID,
				"xgke.gcp.platform.upbound.io/cluster-id": platformID,
			},
			map[string]string{"crossplane.io/external-name": platformID}),
		Spec: &gcpv1alpha1.GKESpec{Parameters: gkeParameters()},
	}

	// Oss observability resource.
	oss := observev1alpha1.Oss{
		APIVersion: ptr.To(observev1alpha1.OssAPIVersionobservePlatformUpboundIoV1Alpha1),
		Kind:       ptr.To(observev1alpha1.OssKindOss),
		Metadata: meta("composite-observability-oss", "composite-observability-oss",
			map[string]string{compositeKey: platformID}, nil),
		Spec: &observev1alpha1.OssSpec{
			Parameters: &observev1alpha1.OssSpecParameters{
				ManagementPolicies: &[]observev1alpha1.OssSpecParametersManagementPoliciesItem{"*"},
				ID:                 ptr.To(platformID),
				Operators: &observev1alpha1.OssSpecParametersOperators{
					Prometheus: &observev1alpha1.OssSpecParametersOperatorsPrometheus{Version: ptr.To("52.1.0")},
				},
			},
		},
	}

	// Flux GitOps resource.
	flux := gitopsv1alpha1.Flux{
		APIVersion: ptr.To(gitopsv1alpha1.FluxAPIVersiongitopsPlatformUpboundIoV1Alpha1),
		Kind:       ptr.To(gitopsv1alpha1.FluxKindFlux),
		Metadata: meta("composite-gitops-flux", "composite-gitops-flux",
			map[string]string{compositeKey: platformID}, nil),
		Spec: &gitopsv1alpha1.FluxSpec{
			Parameters: &gitopsv1alpha1.FluxSpecParameters{
				ManagementPolicies: &[]gitopsv1alpha1.FluxSpecParametersManagementPoliciesItem{"*"},
				ProviderConfigName: ptr.To(platformID),
				Operators: &gitopsv1alpha1.FluxSpecParametersOperators{
					Flux:     &gitopsv1alpha1.FluxSpecParametersOperatorsFlux{Version: ptr.To("2.10.6")},
					FluxSync: &gitopsv1alpha1.FluxSpecParametersOperatorsFluxSync{Version: ptr.To("1.7.2")},
				},
				Source: &gitopsv1alpha1.FluxSpecParametersSource{
					Git: &gitopsv1alpha1.FluxSpecParametersSourceGit{
						URL:      ptr.To("https://github.com/upbound/platform-ref-gcp/"),
						Path:     ptr.To("/"),
						Interval: ptr.To("5m0s"),
						Timeout:  ptr.To("60s"),
						Ref:      &gitopsv1alpha1.FluxSpecParametersSourceGitRef{Name: ptr.To("refs/heads/main")},
					},
				},
			},
		},
	}

	// Usages for deletion ordering.
	usageByFlux := usage("platform-ref-gcp-gke-by-flux", "usage-gke-by-flux",
		byController("gitops.platform.upbound.io/v1alpha1", "Flux"))
	usageByOss := usage("platform-ref-gcp-gke-by-oss", "usage-gke-by-oss",
		byController("observe.platform.upbound.io/v1alpha1", "Oss"))
	usageByRelease := usage("platform-ref-gcp-gke-by-labeled-release", "platform-ref-gcp-gke-by-labeled-release",
		&protectionv1beta1.UsageSpecBy{
			APIVersion: ptr.To("helm.m.crossplane.io/v1beta1"),
			Kind:       ptr.To("Release"),
			ResourceSelector: &protectionv1beta1.UsageSpecByResourceSelector{
				MatchLabels: &map[string]string{"platform.upbound.io/deletion-ordering": "enabled"},
			},
		})

	// Observed GKE with Ready condition: triggers the Oss and Flux creation.
	observedGKE := gcpv1alpha1.GKE{
		APIVersion: ptr.To(gcpv1alpha1.GKEApiVersiongcpPlatformUpboundIoV1Alpha1),
		Kind:       ptr.To(gcpv1alpha1.GKEKindGKE),
		Metadata: &metav1.ObjectMeta{
			Name:        ptr.To("composite-cluster-gke"),
			Namespace:   ptr.To("default"),
			Annotations: &map[string]string{crnAnnotation: "composite-cluster-gke"},
		},
		Spec: &gcpv1alpha1.GKESpec{Parameters: gkeParameters()},
		Status: &gcpv1alpha1.GKEStatus{
			Conditions: &[]gcpv1alpha1.GKEStatusConditionsItem{{
				Type:               ptr.To("Ready"),
				Status:             ptr.To("True"),
				Reason:             ptr.To("Available"),
				LastTransitionTime: ptr.To(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)),
			}},
		},
	}

	assertResources := resourcesToItems[metav1alpha1.CompositionTestSpecAssertResourcesItem](
		network, gke, oss, flux, usageByFlux, usageByOss, usageByRelease,
	)
	observedResources := resourcesToItems[metav1alpha1.CompositionTestSpecObservedResourcesItem](observedGKE)

	test := metav1alpha1.CompositionTest{
		APIVersion: ptr.To(metav1alpha1.CompositionTestAPIVersionmetaDevUpboundIoV1Alpha1),
		Kind:       ptr.To(metav1alpha1.CompositionTestKindCompositionTest),
		Metadata:   &metav1.ObjectMeta{Name: ptr.To("test-cluster")},
		Spec: &metav1alpha1.CompositionTestSpec{
			AssertResources:   &assertResources,
			ObservedResources: &observedResources,
			CompositionPath:   ptr.To(compositionPath),
			XrPath:            ptr.To(xrPath),
			XrdPath:           ptr.To(xrdPath),
			TimeoutSeconds:    ptr.To(60),
			Validate:          ptr.To(false),
		},
	}

	out, err := yaml.Marshal(map[string]any{"items": []any{test}})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error encoding YAML: %v\n", err)
		os.Exit(1)
	}
	fmt.Print(string(out))
}

func gkeParameters() *gcpv1alpha1.GKESpecParameters {
	return &gcpv1alpha1.GKESpecParameters{
		ID:                 ptr.To(platformID),
		Region:             ptr.To("us-west2"),
		ManagementPolicies: &[]gcpv1alpha1.GKESpecParametersManagementPoliciesItem{"*"},
		ProviderConfigName: ptr.To("default"),
		Version:            ptr.To(gcpv1alpha1.GKESpecParametersVersionlatest),
		Nodes: &gcpv1alpha1.GKESpecParametersNodes{
			Count:        ptr.To(1),
			InstanceType: ptr.To("n1-standard-4"),
			DiskSizeGb:   ptr.To(20),
		},
	}
}

func meta(name, resourceName string, labels, annotations map[string]string) *metav1.ObjectMeta {
	a := map[string]string{crnAnnotation: resourceName}
	for k, v := range annotations {
		a[k] = v
	}
	return &metav1.ObjectMeta{Name: ptr.To(name), Labels: &labels, Annotations: &a}
}

func usage(name, resourceName string, by *protectionv1beta1.UsageSpecBy) protectionv1beta1.Usage {
	return protectionv1beta1.Usage{
		APIVersion: ptr.To(protectionv1beta1.UsageAPIVersionprotectionCrossplaneIoV1Beta1),
		Kind:       ptr.To(protectionv1beta1.UsageKindUsage),
		Metadata:   meta(name, resourceName, map[string]string{compositeKey: platformID}, nil),
		Spec: &protectionv1beta1.UsageSpec{
			ReplayDeletion: ptr.To(true),
			By:             by,
			Of: &protectionv1beta1.UsageSpecOf{
				APIVersion:       ptr.To("gcp.platform.upbound.io/v1alpha1"),
				Kind:             ptr.To("GKE"),
				ResourceSelector: &protectionv1beta1.UsageSpecOfResourceSelector{MatchControllerRef: ptr.To(true)},
			},
		},
	}
}

func byController(apiVersion, kind string) *protectionv1beta1.UsageSpecBy {
	return &protectionv1beta1.UsageSpecBy{
		APIVersion:       ptr.To(apiVersion),
		Kind:             ptr.To(kind),
		ResourceSelector: &protectionv1beta1.UsageSpecByResourceSelector{MatchControllerRef: ptr.To(true)},
	}
}

func resourcesToItems[T any](resources ...any) []T {
	items := make([]T, 0, len(resources))
	for _, r := range resources {
		var item T
		bs, err := json.Marshal(r)
		if err == nil {
			err = json.Unmarshal(bs, &item)
		}
		if err != nil {
			panic(fmt.Sprintf("converting item: %v", err))
		}
		items = append(items, item)
	}
	return items
}
