package report

import "github.com/giantswarm/microerror"

var invalidOwnersError = &microerror.Error{
	Kind: "invalidOwnersError",
}

// IsInvalidOwners asserts invalidOwnersError.
func IsInvalidOwners(err error) bool {
	return microerror.Cause(err) == invalidOwnersError
}
