package slack

import "github.com/giantswarm/microerror"

var invalidConfigError = &microerror.Error{
	Kind: "invalidConfigError",
}

var lookupFailedError = &microerror.Error{
	Kind: "lookupFailedError",
}
