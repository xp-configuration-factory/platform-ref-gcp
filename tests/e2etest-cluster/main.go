// Package main generates the E2ETest for the Cluster platform: apply a Cluster,
// a SQLInstance and an App, wait for Ready, delete everything.
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"k8s.io/utils/ptr"
	"sigs.k8s.io/yaml"

	metacorev1 "dev.upbound.io/models/io/k8s/core/meta/v1"
	corev1 "dev.upbound.io/models/io/k8s/core/v1"
	metav1 "dev.upbound.io/models/io/k8s/meta/v1"
	metav1alpha1 "dev.upbound.io/models/io/upbound/dev/meta/v1alpha1"
	gcpmv1beta1 "dev.upbound.io/models/io/upbound/m/gcp/v1beta1"
	platformgcpv1alpha1 "dev.upbound.io/models/io/upbound/platform/gcp/v1alpha1"
	platformv1alpha1 "dev.upbound.io/models/io/upbound/platform/v1alpha1"
	platformrefgcpv1alpha1 "dev.upbound.io/models/io/upbound/platformref/gcp/v1alpha1"
)

func main() {
	// Cluster XR.
	cluster := platformrefgcpv1alpha1.Cluster{
		APIVersion: ptr.To(platformrefgcpv1alpha1.ClusterAPIVersiongcpPlatformrefUpboundIoV1Alpha1),
		Kind:       ptr.To(platformrefgcpv1alpha1.ClusterKindCluster),
		Metadata: &metav1.ObjectMeta{
			Name:      ptr.To("platform-ref-gcp-cluster"),
			Namespace: ptr.To("default"),
		},
		Spec: &platformrefgcpv1alpha1.ClusterSpec{
			Parameters: &platformrefgcpv1alpha1.ClusterSpecParameters{
				ID:                 ptr.To("e2e-platform-ref-gcp"),
				Region:             ptr.To("us-west2"),
				Version:            ptr.To("latest"),
				DeletionPolicy:     ptr.To(platformrefgcpv1alpha1.ClusterSpecParametersDeletionPolicyDelete),
				ProviderConfigName: ptr.To("default"),
				Nodes: &platformrefgcpv1alpha1.ClusterSpecParametersNodes{
					Count:        ptr.To(1),
					InstanceType: ptr.To("n1-standard-4"),
				},
				Operators: &platformrefgcpv1alpha1.ClusterSpecParametersOperators{
					Flux:       &platformrefgcpv1alpha1.ClusterSpecParametersOperatorsFlux{Version: ptr.To("2.10.6")},
					FluxSync:   &platformrefgcpv1alpha1.ClusterSpecParametersOperatorsFluxSync{Version: ptr.To("1.7.2")},
					Prometheus: &platformrefgcpv1alpha1.ClusterSpecParametersOperatorsPrometheus{Version: ptr.To("52.1.0")},
				},
				Gitops: &platformrefgcpv1alpha1.ClusterSpecParametersGitops{
					// Sync a small public kustomization that sets its own namespace
					// (every object renders in "dev", the overlay includes the
					// Namespace). Syncing this repository's root never got a status
					// from Flux in the test: the Kustomization stayed at observed
					// generation -1 and the Flux release never became Ready.
					Git: &platformrefgcpv1alpha1.ClusterSpecParametersGitopsGit{
						URL:      ptr.To("https://github.com/stefanprodan/podinfo"),
						Path:     ptr.To("./deploy/overlays/dev"),
						Interval: ptr.To("5m0s"),
						Timeout:  ptr.To("60s"),
						Ref:      &platformrefgcpv1alpha1.ClusterSpecParametersGitopsGitRef{Name: ptr.To("refs/tags/6.7.1")},
					},
				},
			},
		},
	}

	// SQLInstance (MySQL).
	sqlInstance := platformgcpv1alpha1.SQLInstance{
		APIVersion: ptr.To(platformgcpv1alpha1.SQLInstanceAPIVersiongcpPlatformUpboundIoV1Alpha1),
		Kind:       ptr.To(platformgcpv1alpha1.SQLInstanceKindSQLInstance),
		Metadata: &metav1.ObjectMeta{
			Name:      ptr.To("platform-ref-gcp-database-mysql-test"),
			Namespace: ptr.To("default"),
		},
		Spec: &platformgcpv1alpha1.SQLInstanceSpec{
			Parameters: &platformgcpv1alpha1.SQLInstanceSpecParameters{
				Engine:        ptr.To(platformgcpv1alpha1.SQLInstanceSpecParametersEnginemysql),
				EngineVersion: ptr.To("8_0"),
				Region:        ptr.To("us-west2"),
				StorageGB:     ptr.To(10),
				PasswordSecretRef: &platformgcpv1alpha1.SQLInstanceSpecParametersPasswordSecretRef{
					Name: ptr.To("mysqlsecret"),
					Key:  ptr.To("password"),
				},
				NetworkRef:         &platformgcpv1alpha1.SQLInstanceSpecParametersNetworkRef{ID: ptr.To("e2e-platform-ref-gcp")},
				ManagementPolicies: &[]platformgcpv1alpha1.SQLInstanceSpecParametersManagementPoliciesItem{"*"},
				ProviderConfigName: ptr.To("default"),
			},
		},
	}

	// App (Ghost).
	app := platformv1alpha1.App{
		APIVersion: ptr.To(platformv1alpha1.AppAPIVersionplatformUpboundIoV1Alpha1),
		Kind:       ptr.To(platformv1alpha1.AppKindApp),
		Metadata: &metav1.ObjectMeta{
			Name:      ptr.To("platform-ref-gcp-ghost"),
			Namespace: ptr.To("default"),
			Labels:    &map[string]string{"platform.upbound.io/deletion-ordering": "enabled"},
		},
		Spec: &platformv1alpha1.AppSpec{
			Parameters: &platformv1alpha1.AppSpecParameters{
				ProviderConfigName: ptr.To("e2e-platform-ref-gcp"),
				Helm: &platformv1alpha1.AppSpecParametersHelm{
					Chart: &platformv1alpha1.AppSpecParametersHelmChart{
						Name:    ptr.To("ghost"),
						Repo:    ptr.To("oci://registry-1.docker.io/bitnamicharts"),
						Version: ptr.To("25.0.4"),
					},
					Wait: ptr.To(false),
				},
				PasswordSecretRef: &platformv1alpha1.AppSpecParametersPasswordSecretRef{
					Namespace: ptr.To("default"),
					Name:      ptr.To("platform-ref-gcp-database-mysql-test-connection"),
				},
			},
		},
	}

	// GCP ProviderConfig (v2 provider family group), authenticated by Upbound
	// workload identity federation: no credential is stored in the test.
	providerConfig := gcpmv1beta1.ProviderConfig{
		APIVersion: ptr.To(gcpmv1beta1.ProviderConfigAPIVersiongcpMUpboundIoV1Beta1),
		Kind:       ptr.To(gcpmv1beta1.ProviderConfigKindProviderConfig),
		Metadata: &metav1.ObjectMeta{
			Name:      ptr.To("default"),
			Namespace: ptr.To("default"),
		},
		Spec: &gcpmv1beta1.ProviderConfigSpec{
			ProjectID: ptr.To("crossplane-playground"),
			Credentials: &gcpmv1beta1.ProviderConfigSpecCredentials{
				Source: ptr.To(gcpmv1beta1.ProviderConfigSpecCredentialsSourceUpbound),
				Upbound: &gcpmv1beta1.ProviderConfigSpecCredentialsUpbound{
					Federation: &gcpmv1beta1.ProviderConfigSpecCredentialsUpboundFederation{
						ProviderID:     ptr.To("projects/283222062215/locations/global/workloadIdentityPools/solutions-upbound-oidc-pool/providers/solutions-u5d-oidc-pool"),
						ServiceAccount: ptr.To("solutions-u5d-service-account@crossplane-playground.iam.gserviceaccount.com"),
					},
				},
			},
		},
	}

	// MySQL password secret.
	secret := corev1.Secret{
		APIVersion: ptr.To(corev1.SecretAPIVersionV1),
		Kind:       ptr.To(corev1.SecretKindSecret),
		Metadata: &metacorev1.ObjectMeta{
			Name:      ptr.To("mysqlsecret"),
			Namespace: ptr.To("default"),
		},
		Type: ptr.To("Opaque"),
		Data: &map[string][]byte{"password": []byte("upb0undr0ck5!31337")},
	}

	manifests := resourcesToItems[metav1alpha1.E2ETestSpecManifestsItem](cluster, sqlInstance, app)
	extraResources := resourcesToItems[metav1alpha1.E2ETestSpecExtraResourcesItem](providerConfig, secret)

	test := metav1alpha1.E2ETest{
		APIVersion: ptr.To(metav1alpha1.E2ETestAPIVersionmetaDevUpboundIoV1Alpha1),
		Kind:       ptr.To(metav1alpha1.E2ETestKindE2ETest),
		Metadata:   &metav1.ObjectMeta{Name: ptr.To("platform-ref-gcp-cluster")},
		Spec: &metav1alpha1.E2ETestSpec{
			Crossplane: &metav1alpha1.E2ETestSpecCrossplane{
				Version: ptr.To("2.1.3-up.2"),
				State:   ptr.To(metav1alpha1.E2ETestSpecCrossplaneStateRunning),
				AutoUpgrade: &metav1alpha1.E2ETestSpecCrossplaneAutoUpgrade{
					Channel: ptr.To(metav1alpha1.E2ETestSpecCrossplaneAutoUpgradeChannelRapid),
				},
			},
			DefaultConditions:     &[]string{"Ready"},
			Manifests:             &manifests,
			ExtraResources:        &extraResources,
			SkipDelete:            ptr.To(false),
			TimeoutSeconds:        ptr.To(4500),
			SetupTimeoutSeconds:   ptr.To(600),
			CleanupTimeoutSeconds: ptr.To(600),
		},
	}

	out, err := yaml.Marshal(map[string]any{"items": []any{test}})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error encoding YAML: %v\n", err)
		os.Exit(1)
	}
	fmt.Print(string(out))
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
