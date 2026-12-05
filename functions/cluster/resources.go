package main

import (
	"k8s.io/utils/ptr"

	protectionv1beta1 "dev.upbound.io/models/io/crossplane/protection/v1beta1"
	metav1 "dev.upbound.io/models/io/k8s/meta/v1"
	gcpv1alpha1 "dev.upbound.io/models/io/upbound/platform/gcp/v1alpha1"
	gitopsv1alpha1 "dev.upbound.io/models/io/upbound/platform/gitops/v1alpha1"
	observev1alpha1 "dev.upbound.io/models/io/upbound/platform/observe/v1alpha1"
)

// The composition resource names this function emits. Crossplane adds the
// crossplane.io/composition-resource-name annotation from them.
const (
	keyNetwork = "composite-network-gcp"
	keyGKE     = "composite-cluster-gke"
	keyOss     = "composite-observability-oss"
	keyFlux    = "composite-gitops-flux"

	keyUsageByFlux = "usage-gke-by-flux"
	keyUsageByOss  = "usage-gke-by-oss"
)

const (
	gkeIDLabel         = "xgke.gcp.platform.upbound.io/cluster-id"
	externalNameAnnKey = "crossplane.io/external-name"
)

// keyUsageByLabeledRelease is the composition resource name of the Usage that
// protects the GKE from Helm releases labeled for deletion ordering. Unlike
// the other Usages, it is keyed by its own metadata.name.
func (p *parameters) keyUsageByLabeledRelease() string { return p.id + "-gke-by-labeled-release" }

func named(name string) *metav1.ObjectMeta { return &metav1.ObjectMeta{Name: ptr.To(name)} }

func (p *parameters) network() *gcpv1alpha1.Network {
	policies := make([]gcpv1alpha1.NetworkSpecParametersManagementPoliciesItem, len(p.managementPolicies))
	for i, m := range p.managementPolicies {
		policies[i] = gcpv1alpha1.NetworkSpecParametersManagementPoliciesItem(m)
	}
	return &gcpv1alpha1.Network{
		APIVersion: ptr.To(gcpv1alpha1.NetworkAPIVersiongcpPlatformUpboundIoV1Alpha1),
		Kind:       ptr.To(gcpv1alpha1.NetworkKindNetwork),
		Metadata:   named(keyNetwork),
		Spec: &gcpv1alpha1.NetworkSpec{
			Parameters: &gcpv1alpha1.NetworkSpecParameters{
				ID:                 ptr.To(p.id),
				Region:             ptr.To(p.region),
				ManagementPolicies: &policies,
				ProviderConfigName: ptr.To(p.providerConfigName),
			},
		},
	}
}

func (p *parameters) gke() *gcpv1alpha1.GKE {
	policies := make([]gcpv1alpha1.GKESpecParametersManagementPoliciesItem, len(p.managementPolicies))
	for i, m := range p.managementPolicies {
		policies[i] = gcpv1alpha1.GKESpecParametersManagementPoliciesItem(m)
	}
	m := named(keyGKE)
	m.Labels = &map[string]string{gkeIDLabel: p.id}
	m.Annotations = &map[string]string{externalNameAnnKey: p.id}
	return &gcpv1alpha1.GKE{
		APIVersion: ptr.To(gcpv1alpha1.GKEApiVersiongcpPlatformUpboundIoV1Alpha1),
		Kind:       ptr.To(gcpv1alpha1.GKEKindGKE),
		Metadata:   m,
		Spec: &gcpv1alpha1.GKESpec{
			Parameters: &gcpv1alpha1.GKESpecParameters{
				ID:                 ptr.To(p.id),
				Region:             ptr.To(p.region),
				ManagementPolicies: &policies,
				ProviderConfigName: ptr.To(p.providerConfigName),
				Version:            ptr.To(gcpv1alpha1.GKESpecParametersVersion(p.version)),
				Nodes: &gcpv1alpha1.GKESpecParametersNodes{
					Count:        ptr.To(p.nodeCount),
					InstanceType: ptr.To(p.instanceType),
					DiskSizeGb:   ptr.To(defaultDiskSizeGb),
				},
			},
		},
	}
}

func (p *parameters) oss() *observev1alpha1.Oss {
	policies := make([]observev1alpha1.OssSpecParametersManagementPoliciesItem, len(p.managementPolicies))
	for i, m := range p.managementPolicies {
		policies[i] = observev1alpha1.OssSpecParametersManagementPoliciesItem(m)
	}
	ops := &observev1alpha1.OssSpecParametersOperators{}
	if o := p.operators.Prometheus; o != nil {
		ops.Prometheus = &observev1alpha1.OssSpecParametersOperatorsPrometheus{Version: o.Version}
	}
	return &observev1alpha1.Oss{
		APIVersion: ptr.To(observev1alpha1.OssAPIVersionobservePlatformUpboundIoV1Alpha1),
		Kind:       ptr.To(observev1alpha1.OssKindOss),
		Metadata:   named(keyOss),
		Spec: &observev1alpha1.OssSpec{
			Parameters: &observev1alpha1.OssSpecParameters{
				ID:                 ptr.To(p.id),
				ManagementPolicies: &policies,
				Operators:          ops,
			},
		},
	}
}

func (p *parameters) flux() *gitopsv1alpha1.Flux {
	policies := make([]gitopsv1alpha1.FluxSpecParametersManagementPoliciesItem, len(p.managementPolicies))
	for i, m := range p.managementPolicies {
		policies[i] = gitopsv1alpha1.FluxSpecParametersManagementPoliciesItem(m)
	}
	ops := &gitopsv1alpha1.FluxSpecParametersOperators{}
	if o := p.operators.Flux; o != nil {
		ops.Flux = &gitopsv1alpha1.FluxSpecParametersOperatorsFlux{Version: ptr.To(ptr.Deref(o.Version, defaultFluxVersion))}
	}
	if o := p.operators.FluxSync; o != nil {
		ops.FluxSync = &gitopsv1alpha1.FluxSpecParametersOperatorsFluxSync{Version: ptr.To(ptr.Deref(o.Version, defaultFluxSyncVersion))}
	}
	return &gitopsv1alpha1.Flux{
		APIVersion: ptr.To(gitopsv1alpha1.FluxAPIVersiongitopsPlatformUpboundIoV1Alpha1),
		Kind:       ptr.To(gitopsv1alpha1.FluxKindFlux),
		Metadata:   named(keyFlux),
		Spec: &gitopsv1alpha1.FluxSpec{
			Parameters: &gitopsv1alpha1.FluxSpecParameters{
				ManagementPolicies: &policies,
				ProviderConfigName: ptr.To(p.id),
				Operators:          ops,
				Source: &gitopsv1alpha1.FluxSpecParametersSource{
					Git: &gitopsv1alpha1.FluxSpecParametersSourceGit{
						URL:      ptr.To(p.gitURL),
						Path:     ptr.To(p.gitPath),
						Interval: ptr.To(p.gitInterval),
						Timeout:  ptr.To(p.gitTimeout),
						Ref:      &gitopsv1alpha1.FluxSpecParametersSourceGitRef{Name: p.gitRefName},
					},
				},
			},
		},
	}
}

// usage blocks the deletion of the GKE while the "by" resource exists.
func (p *parameters) usage(name, namespace string, by *protectionv1beta1.UsageSpecBy) *protectionv1beta1.Usage {
	meta := named(name)
	if namespace != "" {
		meta.Namespace = ptr.To(namespace)
	}
	return &protectionv1beta1.Usage{
		APIVersion: ptr.To(protectionv1beta1.UsageAPIVersionprotectionCrossplaneIoV1Beta1),
		Kind:       ptr.To(protectionv1beta1.UsageKindUsage),
		Metadata:   meta,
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

func byLabeledRelease() *protectionv1beta1.UsageSpecBy {
	return &protectionv1beta1.UsageSpecBy{
		APIVersion: ptr.To("helm.m.crossplane.io/v1beta1"),
		Kind:       ptr.To("Release"),
		ResourceSelector: &protectionv1beta1.UsageSpecByResourceSelector{
			MatchLabels: &map[string]string{"platform.upbound.io/deletion-ordering": "enabled"},
		},
	}
}
