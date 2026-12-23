package aws

import "github.com/castrowithcee/qatlas-connect/internal/provider"

func init() {
	registerGuard("iam-signin-session", checkIAMSigninSession)
}

// checkIAMSigninSession refuses to set and clear the sign-in session duration at once, as IAM does.
func checkIAMSigninSession(_ binding, _ string, args map[string]any) error {
	if _, set := args["max_signin_session_duration"]; set && args["reset_max_signin_session_duration"] == true {
		return &provider.InvalidRequestError{Message: "max_signin_session_duration cannot be set together with reset_max_signin_session_duration true"}
	}
	return nil
}
