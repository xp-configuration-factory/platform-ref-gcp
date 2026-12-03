package main

import (
	"context"
	"encoding/json"

	"github.com/crossplane/function-sdk-go/errors"
	"github.com/crossplane/function-sdk-go/logging"
	fnv1 "github.com/crossplane/function-sdk-go/proto/v1"
	"github.com/crossplane/function-sdk-go/request"
	"github.com/crossplane/function-sdk-go/resource"
	"github.com/crossplane/function-sdk-go/resource/composed"
	"github.com/crossplane/function-sdk-go/response"

	clusterv1alpha1 "dev.upbound.io/models/io/upbound/platformref/gcp/v1alpha1"
)

// Function composes the platform cluster out of a Network, a GKE, an Oss, a
// Flux and the Usages that order their deletion.
type Function struct {
	fnv1.UnimplementedFunctionRunnerServiceServer

	log logging.Logger
}

// RunFunction composes the resources of a Cluster XR. The Oss and the Flux wait
// for the GKE to be ready, and stay once they exist so that they are never
// uninstalled.
func (f *Function) RunFunction(_ context.Context, req *fnv1.RunFunctionRequest) (*fnv1.RunFunctionResponse, error) {
	f.log.Info("Running function", "tag", req.GetMeta().GetTag())
	rsp := response.To(req, response.DefaultTTL)

	oxr, err := request.GetObservedCompositeResource(req)
	if err != nil {
		response.Fatal(rsp, errors.Wrap(err, "cannot get observed composite resource"))
		return rsp, nil
	}
	var xr clusterv1alpha1.Cluster
	if err := convertViaJSON(&xr, oxr.Resource); err != nil {
		response.Fatal(rsp, errors.Wrap(err, "cannot convert composite resource"))
		return rsp, nil
	}
	p, err := parseParameters(&xr)
	if err != nil {
		response.Fatal(rsp, err)
		return rsp, nil
	}
	namespace := oxr.Resource.GetNamespace()

	observed, err := request.GetObservedComposedResources(req)
	if err != nil {
		response.Fatal(rsp, errors.Wrap(err, "cannot get observed composed resources"))
		return rsp, nil
	}
	desired, err := request.GetDesiredComposedResources(req)
	if err != nil {
		response.Fatal(rsp, errors.Wrap(err, "cannot get desired composed resources"))
		return rsp, nil
	}

	// Connection details are propagated from the GKE, whose connection secret
	// holds the kubeconfig.
	add := func(name resource.Name, model any, ready resource.Ready) error {
		c := composed.New()
		if err := convertViaJSON(c, model); err != nil {
			return errors.Wrapf(err, "cannot convert %s", name)
		}
		desired[name] = &resource.DesiredComposed{Resource: c, Ready: ready}
		return nil
	}

	// The Oss and the Flux need the GKE to be ready.
	gkeReady := isReady(observed[keyGKE])
	_, ossExists := observed[keyOss]
	_, fluxExists := observed[keyFlux]

	items := []struct {
		name  resource.Name
		model any
		ready resource.Ready
		skip  bool
	}{
		{name: keyNetwork, model: p.network()},
		{name: keyGKE, model: p.gke()},
		{name: keyOss, model: p.oss(), skip: !gkeReady && !ossExists},
		{name: keyFlux, model: p.flux(), skip: !gkeReady && !fluxExists},
		{
			name:  keyUsageByFlux,
			model: p.usage(p.id+"-gke-by-flux", namespace, byController("gitops.platform.upbound.io/v1alpha1", "Flux")),
		},
		{
			name:  keyUsageByOss,
			model: p.usage(p.id+"-gke-by-oss", namespace, byController("observe.platform.upbound.io/v1alpha1", "Oss")),
		},
		{
			name:  resource.Name(p.keyUsageByLabeledRelease()),
			model: p.usage(p.id+"-gke-by-labeled-release", namespace, byLabeledRelease()),
			ready: resource.ReadyTrue,
		},
	}
	for _, i := range items {
		if i.skip {
			continue
		}
		if err := add(i.name, i.model, i.ready); err != nil {
			response.Fatal(rsp, err)
			return rsp, nil
		}
	}

	if err := response.SetDesiredComposedResources(rsp, desired); err != nil {
		response.Fatal(rsp, errors.Wrap(err, "cannot set desired composed resources"))
		return rsp, nil
	}
	return rsp, nil
}

// isReady reports whether an observed composed resource has a Ready condition
// that is True.
func isReady(o resource.ObservedComposed) bool {
	if o.Resource == nil {
		return false
	}
	v, err := o.Resource.GetValue("status.conditions")
	if err != nil {
		return false
	}
	conditions, _ := v.([]any)
	for _, c := range conditions {
		m, _ := c.(map[string]any)
		if m["type"] == "Ready" && m["status"] == "True" {
			return true
		}
	}
	return false
}

// convertViaJSON converts between the generated models, which are not
// runtime.Objects, and the SDK's resource types.
func convertViaJSON(to, from any) error {
	bs, err := json.Marshal(from)
	if err != nil {
		return err
	}
	return json.Unmarshal(bs, to)
}
