package main

import (
	"regexp"

	"github.com/crossplane/function-sdk-go/errors"

	clusterv1alpha1 "dev.upbound.io/models/io/upbound/platformref/gcp/v1alpha1"
)

// Defaults of the composed XRs' schemas, applied when the Cluster leaves the
// value unset.
const (
	defaultProviderConfigName = "default"
	defaultGKEVersion         = "1.34"
	defaultInstanceType       = "n1-standard-4"
	defaultDiskSizeGb         = 20
	defaultGitInterval        = "5m0s"
	defaultGitTimeout         = "60s"
	defaultGitPath            = "/"
	defaultFluxVersion        = "2.10.6"
	defaultFluxSyncVersion    = "1.7.2"
)

// gkeVersions are the Kubernetes versions the GKE XR accepts.
var gkeVersions = map[string]bool{"latest": true, "1.35": true, "1.34": true, "1.33": true, "1.32": true}

// The Flux XR's checks on the git source.
var (
	intervalPattern = regexp.MustCompile(`^([0-9]+(\.[0-9]+)?(ms|s|m|h))+$`)
	timeoutPattern  = regexp.MustCompile(`^([0-9]+(\.[0-9]+)?(ms|s|m))+$`)
	urlPattern      = regexp.MustCompile(`^(http|https|ssh)://.*$`)
)

// parameters are the Cluster's spec.parameters, validated and defaulted.
type parameters struct {
	id                 string
	region             string
	providerConfigName string
	managementPolicies []string
	version            string
	nodeCount          int
	instanceType       string

	operators *clusterv1alpha1.ClusterSpecParametersOperators

	gitURL      string
	gitPath     string
	gitInterval string
	gitTimeout  string
	gitRefName  *string
}

func parseParameters(xr *clusterv1alpha1.Cluster) (*parameters, error) {
	if xr.Spec == nil || xr.Spec.Parameters == nil {
		return nil, errors.New("spec.parameters is required")
	}
	in := xr.Spec.Parameters

	p := &parameters{
		providerConfigName: defaultProviderConfigName,
		version:            defaultGKEVersion,
		instanceType:       defaultInstanceType,
		managementPolicies: []string{"*"},
	}
	if in.ID == nil {
		return nil, errors.New("spec.parameters.id is required")
	}
	p.id = *in.ID
	if in.Region == nil {
		return nil, errors.New("spec.parameters.region is required")
	}
	p.region = *in.Region
	if in.ProviderConfigName != nil {
		p.providerConfigName = *in.ProviderConfigName
	}
	if in.Version != nil {
		p.version = *in.Version
	}
	if !gkeVersions[p.version] {
		return nil, errors.Errorf("spec.parameters.version %q is not one of latest, 1.35, 1.34, 1.33, 1.32", p.version)
	}

	// deletionPolicy is kept for backward compatibility; it selects the
	// management policies of every composed XR.
	if in.DeletionPolicy != nil && *in.DeletionPolicy == clusterv1alpha1.ClusterSpecParametersDeletionPolicyOrphan {
		p.managementPolicies = []string{"Create", "Observe", "Update", "LateInitialize"}
	}

	if in.Nodes == nil || in.Nodes.Count == nil {
		return nil, errors.New("spec.parameters.nodes.count is required")
	}
	p.nodeCount = *in.Nodes.Count
	if in.Nodes.InstanceType != nil {
		p.instanceType = *in.Nodes.InstanceType
	}

	if in.Operators == nil {
		return nil, errors.New("spec.parameters.operators is required")
	}
	p.operators = in.Operators

	if in.Gitops == nil || in.Gitops.Git == nil {
		return nil, errors.New("spec.parameters.gitops.git is required")
	}
	g := in.Gitops.Git
	if g.URL == nil {
		return nil, errors.New("spec.parameters.gitops.git.url is required")
	}
	if g.Ref == nil {
		return nil, errors.New("spec.parameters.gitops.git.ref is required")
	}
	p.gitURL, p.gitPath, p.gitInterval, p.gitTimeout = *g.URL, defaultGitPath, defaultGitInterval, defaultGitTimeout
	p.gitRefName = g.Ref.Name
	if g.Path != nil {
		p.gitPath = *g.Path
	}
	if g.Interval != nil {
		p.gitInterval = *g.Interval
	}
	if g.Timeout != nil {
		p.gitTimeout = *g.Timeout
	}
	if !intervalPattern.MatchString(p.gitInterval) {
		return nil, errors.Errorf("spec.parameters.gitops.git.interval %q does not match %s", p.gitInterval, intervalPattern)
	}
	if !timeoutPattern.MatchString(p.gitTimeout) {
		return nil, errors.Errorf("spec.parameters.gitops.git.timeout %q does not match %s", p.gitTimeout, timeoutPattern)
	}
	if !urlPattern.MatchString(p.gitURL) {
		return nil, errors.Errorf("spec.parameters.gitops.git.url %q does not match %s", p.gitURL, urlPattern)
	}
	return p, nil
}
