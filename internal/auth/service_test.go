package auth

import "testing"

func TestPasswordHashRoundTrip(t *testing.T) {
	hash, err := hashPassword("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if !verifyPassword("correct horse battery staple", hash) {
		t.Fatal("valid password rejected")
	}
	if verifyPassword("wrong", hash) {
		t.Fatal("invalid password accepted")
	}
}
