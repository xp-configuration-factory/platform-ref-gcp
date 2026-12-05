package main

import (
	"context"
	"slices"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/crossplane/function-sdk-go/logging"
	fnv1 "github.com/crossplane/function-sdk-go/proto/v1"
	"github.com/crossplane/function-sdk-go/resource"
)

const xr = `{
  "apiVersion": "gcp.platformref.upbound.io/v1alpha1",
  "kind": "Cluster",
  "metadata": {"name": "c", "namespace": "ns"},
  "spec": {"parameters": {
    "id": "c", "region": "us-west2", "version": "latest", "providerConfigName": "default",
    "nodes": {"count": 3, "instanceType": "n1-standard-8"},
    "operators": {"flux": {"version": "2.10.6"}, "flux-sync": {"version": "1.7.2"}, "prometheus": {"version": "52.1.0"}},
    "gitops": {"git": {"url": "https://example.com/r", "path": "/p", "interval": "5m0s", "timeout": "60s", "ref": {"name": "refs/heads/main"}}}
  }}
}`

func run(t *testing.T, xr string, observed map[string]string) *fnv1.RunFunctionResponse {
	t.Helper()
	req := &fnv1.RunFunctionRequest{
		Observed: &fnv1.State{Composite: &fnv1.Resource{Resource: resource.MustStructJSON(xr)}},
	}
	if len(observed) > 0 {
		req.Observed.Resources = map[string]*fnv1.Resource{}
		for k, v := range observed {
			req.Observed.Resources[k] = &fnv1.Resource{Resource: resource.MustStructJSON(v)}
		}
	}
	rsp, err := (&Function{log: logging.NewNopLogger()}).RunFunction(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	return rsp
}

func fatals(rsp *fnv1.RunFunctionResponse) []string {
	var msgs []string
	for _, r := range rsp.GetResults() {
		if r.GetSeverity() == fnv1.Severity_SEVERITY_FATAL {
			msgs = append(msgs, r.GetMessage())
		}
	}
	return msgs
}

func names(rsp *fnv1.RunFunctionResponse) []string {
	var got []string
	for n := range rsp.GetDesired().GetResources() {
		got = append(got, n)
	}
	slices.Sort(got)
	return got
}

const gkeReady = `{"apiVersion":"gcp.platform.upbound.io/v1alpha1","kind":"GKE","status":{"conditions":[{"type":"Ready","status":"True"}]}}`
const gkeNotReady = `{"apiVersion":"gcp.platform.upbound.io/v1alpha1","kind":"GKE","status":{"conditions":[{"type":"Ready","status":"False"}]}}`

func TestRunFunctionResources(t *testing.T) {
	core := []string{"c-gke-by-labeled-release", "composite-cluster-gke", "composite-network-gcp", "usage-gke-by-flux", "usage-gke-by-oss"}
	cases := map[string]struct {
		observed map[string]string
		want     []string
	}{
		"NothingObserved": {want: core},
		"GKENotReady":     {observed: map[string]string{"composite-cluster-gke": gkeNotReady}, want: core},
		"GKEReady": {
			observed: map[string]string{"composite-cluster-gke": gkeReady},
			want:     append([]string{"composite-gitops-flux", "composite-observability-oss"}, core...),
		},
		"OssExists": {
			observed: map[string]string{"composite-observability-oss": `{"apiVersion":"observe.platform.upbound.io/v1alpha1","kind":"Oss"}`},
			want:     append([]string{"composite-observability-oss"}, core...),
		},
		"FluxExists": {
			observed: map[string]string{"composite-gitops-flux": `{"apiVersion":"gitops.platform.upbound.io/v1alpha1","kind":"Flux"}`},
			want:     append([]string{"composite-gitops-flux"}, core...),
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			rsp := run(t, xr, tc.observed)
			if f := fatals(rsp); len(f) != 0 {
				t.Fatalf("fatal results: %q", f)
			}
			want := slices.Clone(tc.want)
			slices.Sort(want)
			if got := names(rsp); !slices.Equal(got, want) {
				t.Errorf("desired resources: want %v, got %v", want, got)
			}
			if len(rsp.GetConditions()) != 0 {
				t.Errorf("conditions set: %v", rsp.GetConditions())
			}
		})
	}
}

func TestRunFunctionContent(t *testing.T) {
	rsp := run(t, xr, map[string]string{"composite-cluster-gke": gkeReady})
	if f := fatals(rsp); len(f) != 0 {
		t.Fatalf("fatal results: %q", f)
	}
	usage := func(name string, by map[string]any) map[string]any {
		return map[string]any{
			"apiVersion": "protection.crossplane.io/v1beta1",
			"kind":       "Usage",
			"metadata":   map[string]any{"name": name, "namespace": "ns"},
			"spec": map[string]any{
				"replayDeletion": true,
				"by":             by,
				"of": map[string]any{
					"apiVersion":       "gcp.platform.upbound.io/v1alpha1",
					"kind":             "GKE",
					"resourceSelector": map[string]any{"matchControllerRef": true},
				},
			},
		}
	}
	byController := func(api, kind string) map[string]any {
		return map[string]any{"apiVersion": api, "kind": kind, "resourceSelector": map[string]any{"matchControllerRef": true}}
	}
	want := map[string]map[string]any{
		"composite-network-gcp": {
			"apiVersion": "gcp.platform.upbound.io/v1alpha1",
			"kind":       "Network",
			"metadata":   map[string]any{"name": "composite-network-gcp"},
			"spec": map[string]any{"parameters": map[string]any{
				"id": "c", "region": "us-west2", "managementPolicies": []any{"*"}, "providerConfigName": "default",
			}},
		},
		"composite-cluster-gke": {
			"apiVersion": "gcp.platform.upbound.io/v1alpha1",
			"kind":       "GKE",
			"metadata": map[string]any{
				"name":        "composite-cluster-gke",
				"labels":      map[string]any{"xgke.gcp.platform.upbound.io/cluster-id": "c"},
				"annotations": map[string]any{"crossplane.io/external-name": "c"},
			},
			"spec": map[string]any{"parameters": map[string]any{
				"id": "c", "region": "us-west2", "managementPolicies": []any{"*"}, "providerConfigName": "default",
				"version": "latest",
				"nodes":   map[string]any{"count": float64(3), "instanceType": "n1-standard-8", "diskSizeGb": float64(20)},
			}},
		},
		"composite-observability-oss": {
			"apiVersion": "observe.platform.upbound.io/v1alpha1",
			"kind":       "Oss",
			"metadata":   map[string]any{"name": "composite-observability-oss"},
			"spec": map[string]any{"parameters": map[string]any{
				"id": "c", "managementPolicies": []any{"*"},
				"operators": map[string]any{"prometheus": map[string]any{"version": "52.1.0"}},
			}},
		},
		"composite-gitops-flux": {
			"apiVersion": "gitops.platform.upbound.io/v1alpha1",
			"kind":       "Flux",
			"metadata":   map[string]any{"name": "composite-gitops-flux"},
			"spec": map[string]any{"parameters": map[string]any{
				"managementPolicies": []any{"*"},
				"providerConfigName": "c",
				"operators": map[string]any{
					"flux":     map[string]any{"version": "2.10.6"},
					"fluxSync": map[string]any{"version": "1.7.2"},
				},
				"source": map[string]any{"git": map[string]any{
					"url": "https://example.com/r", "path": "/p", "interval": "5m0s", "timeout": "60s",
					"ref": map[string]any{"name": "refs/heads/main"},
				}},
			}},
		},
		"usage-gke-by-flux": usage("c-gke-by-flux", byController("gitops.platform.upbound.io/v1alpha1", "Flux")),
		"usage-gke-by-oss":  usage("c-gke-by-oss", byController("observe.platform.upbound.io/v1alpha1", "Oss")),
		"c-gke-by-labeled-release": usage("c-gke-by-labeled-release", map[string]any{
			"apiVersion": "helm.m.crossplane.io/v1beta1", "kind": "Release",
			"resourceSelector": map[string]any{"matchLabels": map[string]any{"platform.upbound.io/deletion-ordering": "enabled"}},
		}),
	}
	for name, w := range want {
		r, ok := rsp.GetDesired().GetResources()[name]
		if !ok {
			t.Errorf("%s: not composed", name)
			continue
		}
		if diff := cmp.Diff(w, r.GetResource().AsMap()); diff != "" {
			t.Errorf("%s (-want +got):\n%s", name, diff)
		}
		wantReady := fnv1.Ready_READY_UNSPECIFIED
		if name == "c-gke-by-labeled-release" {
			wantReady = fnv1.Ready_READY_TRUE
		}
		if r.GetReady() != wantReady {
			t.Errorf("%s: ready: want %v, got %v", name, wantReady, r.GetReady())
		}
	}
	if len(rsp.GetDesired().GetComposite().GetResource().AsMap()) != 0 {
		t.Errorf("the XR got desired state: %v", rsp.GetDesired().GetComposite())
	}
}

func TestRunFunctionOrphan(t *testing.T) {
	orphan := `{"apiVersion":"gcp.platformref.upbound.io/v1alpha1","kind":"Cluster","metadata":{"name":"c"},"spec":{"parameters":{
	  "id":"c","region":"r","deletionPolicy":"Orphan","nodes":{"count":1},
	  "operators":{},"gitops":{"git":{"url":"https://example.com/r","ref":{}}}}}}`
	rsp := run(t, orphan, nil)
	if f := fatals(rsp); len(f) != 0 {
		t.Fatalf("fatal results: %q", f)
	}
	want := []any{"Create", "Observe", "Update", "LateInitialize"}
	for _, n := range []string{"composite-network-gcp", "composite-cluster-gke"} {
		p := rsp.GetDesired().GetResources()[n].GetResource().AsMap()["spec"].(map[string]any)["parameters"].(map[string]any)
		if diff := cmp.Diff(want, p["managementPolicies"]); diff != "" {
			t.Errorf("%s managementPolicies (-want +got):\n%s", n, diff)
		}
		// Unset values take the composed XRs' schema defaults.
		if p["providerConfigName"] != "default" {
			t.Errorf("%s providerConfigName: got %v", n, p["providerConfigName"])
		}
	}
	gke := rsp.GetDesired().GetResources()["composite-cluster-gke"].GetResource().AsMap()["spec"].(map[string]any)["parameters"].(map[string]any)
	if gke["version"] != "1.34" || gke["nodes"].(map[string]any)["instanceType"] != "n1-standard-4" {
		t.Errorf("gke defaults: got %v", gke)
	}
	// No namespace on the XR, none on the Usages.
	if md := rsp.GetDesired().GetResources()["usage-gke-by-oss"].GetResource().AsMap()["metadata"].(map[string]any); md["namespace"] != nil {
		t.Errorf("usage namespace: got %v", md["namespace"])
	}
}

func TestRunFunctionFatal(t *testing.T) {
	cases := map[string]struct {
		xr   string
		want string
	}{
		"NoParameters": {
			xr:   `{"apiVersion":"gcp.platformref.upbound.io/v1alpha1","kind":"Cluster","metadata":{"name":"c"},"spec":{}}`,
			want: "spec.parameters is required",
		},
		"NoID": {
			xr:   `{"apiVersion":"gcp.platformref.upbound.io/v1alpha1","kind":"Cluster","metadata":{"name":"c"},"spec":{"parameters":{"region":"r"}}}`,
			want: "spec.parameters.id is required",
		},
		"NoNodes": {
			xr:   `{"apiVersion":"gcp.platformref.upbound.io/v1alpha1","kind":"Cluster","metadata":{"name":"c"},"spec":{"parameters":{"id":"c","region":"r"}}}`,
			want: "spec.parameters.nodes.count is required",
		},
		"BadVersion": {
			xr:   `{"apiVersion":"gcp.platformref.upbound.io/v1alpha1","kind":"Cluster","metadata":{"name":"c"},"spec":{"parameters":{"id":"c","region":"r","version":"1.20","nodes":{"count":1}}}}`,
			want: `spec.parameters.version "1.20" is not one of latest, 1.35, 1.34, 1.33, 1.32`,
		},
		"BadInterval": {
			xr: `{"apiVersion":"gcp.platformref.upbound.io/v1alpha1","kind":"Cluster","metadata":{"name":"c"},"spec":{"parameters":{"id":"c","region":"r","nodes":{"count":1},"operators":{},
			  "gitops":{"git":{"url":"https://example.com/r","interval":"soon","ref":{}}}}}}`,
			want: `spec.parameters.gitops.git.interval "soon" does not match ^([0-9]+(\.[0-9]+)?(ms|s|m|h))+$`,
		},
		"BadURL": {
			xr: `{"apiVersion":"gcp.platformref.upbound.io/v1alpha1","kind":"Cluster","metadata":{"name":"c"},"spec":{"parameters":{"id":"c","region":"r","nodes":{"count":1},"operators":{},
			  "gitops":{"git":{"url":"ftp://example.com/r","ref":{}}}}}}`,
			want: `spec.parameters.gitops.git.url "ftp://example.com/r" does not match ^(http|https|ssh)://.*$`,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			rsp := run(t, tc.xr, nil)
			if got := fatals(rsp); len(got) != 1 || got[0] != tc.want {
				t.Errorf("fatal results: want [%s], got %q", tc.want, got)
			}
			if n := len(rsp.GetDesired().GetResources()); n != 0 {
				t.Errorf("desired resources: want none, got %d", n)
			}
		})
	}
}
