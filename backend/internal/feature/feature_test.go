package feature

import "testing"

func TestSignInIsOffInProduction(t *testing.T) {
	if Production().SignIn {
		t.Fatal("Production().SignIn = true, want false until the sign_in release task")
	}
}

func TestOrgsIsOffInProduction(t *testing.T) {
	if Production().Orgs {
		t.Fatal("Production().Orgs = true, want false until the orgs release task")
	}
}
