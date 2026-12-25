package network

import "errors"

func errorsIsPermission(err error) bool {
	return errors.Is(err, errNetworkSetupPermission)
}
