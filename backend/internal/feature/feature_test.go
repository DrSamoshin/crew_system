package feature

import "testing"

func TestSignInIsOffInProduction(t *testing.T) {
	if Production().SignIn {
		t.Fatal("Production().SignIn = true, want false until the sign_in release task")
	}
}
