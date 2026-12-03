package auth

import (
	"strings"
	"testing"
)

func TestPasswordHashAndVerify(t *testing.T) {
	passwordHash, err := HashPassword("password123")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(passwordHash, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("PHC 参数不符: %s", passwordHash)
	}
	if !VerifyPassword("password123", passwordHash) {
		t.Fatal("正确密码应通过校验")
	}
	if VerifyPassword("wrong-password", passwordHash) {
		t.Fatal("错误密码不应通过校验")
	}
}

func TestVerifyPasswordRejectsMalformedHash(t *testing.T) {
	for _, malformed := range []string{
		"",
		"plain-text",
		"$argon2id$v=19$m=19456,t=2,p=1$onlysalt",
		"$argon2id$v=19$m=19456,t=2,p=1$!!!$!!!",
	} {
		if VerifyPassword("password123", malformed) {
			t.Fatalf("畸形哈希不应通过校验: %q", malformed)
		}
	}
}
