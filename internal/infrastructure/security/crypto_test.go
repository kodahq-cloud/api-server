package security_test

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"testing"
	"time"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/config"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/security"
)

func TestAESEncryptionDecryption(t *testing.T) {
	key := "12345678901234567890123456789012"
	otp := "654321"

	encrypted, err := security.EncryptAES(otp, key)
	if err != nil {
		t.Fatalf("expected no error encrypting, got: %v", err)
	}

	if encrypted == otp {
		t.Error("encrypted text should not equal original text")
	}

	decrypted, err := security.DecryptAES(encrypted, key)
	if err != nil {
		t.Fatalf("expected no error decrypting, got: %v", err)
	}

	if decrypted != otp {
		t.Errorf("expected decrypted text '%s', got '%s'", otp, decrypted)
	}

	// Short key padding test
	shortKey := "short-key"
	encShort, err := security.EncryptAES(otp, shortKey)
	if err != nil {
		t.Fatalf("expected no error with short key: %v", err)
	}
	decShort, err := security.DecryptAES(encShort, shortKey)
	if err != nil || decShort != otp {
		t.Errorf("expected decrypted '%s', got '%s', err: %v", otp, decShort, err)
	}

	// Invalid base64 decryption
	_, err = security.DecryptAES("not-valid-base64-!@#$", key)
	if err == nil {
		t.Error("expected error for invalid base64")
	}

	// Short ciphertext (less than nonce size)
	_, err = security.DecryptAES("AAAA", key)
	if err == nil {
		t.Error("expected error for short ciphertext")
	}

	// Tampered ciphertext
	_, err = security.DecryptAES("AQIDBAUGBwgJCgsMDQ4PEBESExQVFhcYGRobHB0eHyA=", key)
	if err == nil {
		t.Error("expected error for tampered ciphertext authentication")
	}
}

func TestRSAEncryptionDecryption(t *testing.T) {
	pubPEM, privPEM, err := security.GenerateRSAKeyPair()
	if err != nil {
		t.Fatalf("failed to generate RSA key pair: %v", err)
	}

	rawDEK, err := security.GenerateRandomKey(32)
	if err != nil {
		t.Fatalf("failed to generate random key: %v", err)
	}

	encryptedDEK, err := security.EncryptWithPublicKey(rawDEK, pubPEM)
	if err != nil {
		t.Fatalf("failed to encrypt with public key: %v", err)
	}

	decryptedDEK, err := security.DecryptWithPrivateKey(encryptedDEK, privPEM)
	if err != nil {
		t.Fatalf("failed to decrypt with private key: %v", err)
	}

	if !bytes.Equal(rawDEK, decryptedDEK) {
		t.Errorf("expected decrypted bytes to match raw DEK bytes")
	}

	// PKCS8 private key decryption test
	rsaKey, _ := rsa.GenerateKey(rand.Reader, 2048)
	pkcs8Bytes, _ := x509.MarshalPKCS8PrivateKey(rsaKey)
	pkcs8PEM := pem.EncodeToMemory(&pem.Block{
		Type:  "PRIVATE KEY",
		Bytes: pkcs8Bytes,
	})
	pubBytes, _ := x509.MarshalPKIXPublicKey(&rsaKey.PublicKey)
	pubPKCS8PEM := pem.EncodeToMemory(&pem.Block{
		Type:  "PUBLIC KEY",
		Bytes: pubBytes,
	})
	encDEK2, _ := security.EncryptWithPublicKey(rawDEK, string(pubPKCS8PEM))
	decDEK2, err := security.DecryptWithPrivateKey(encDEK2, string(pkcs8PEM))
	if err != nil || !bytes.Equal(rawDEK, decDEK2) {
		t.Errorf("PKCS8 decryption failed: %v", err)
	}

	// Invalid PEM tests
	_, err = security.EncryptWithPublicKey(rawDEK, "invalid-pem")
	if err == nil {
		t.Error("expected error encrypting with invalid PEM")
	}

	_, err = security.DecryptWithPrivateKey(encryptedDEK, "invalid-pem")
	if err == nil {
		t.Error("expected error decrypting with invalid PEM")
	}

	// Invalid base64 ciphertext
	_, err = security.DecryptWithPrivateKey("invalid-base64!@#", privPEM)
	if err == nil {
		t.Error("expected error decrypting invalid base64")
	}
}

func TestPasetoMaker_Complete(t *testing.T) {
	cfg := &config.Config{
		TokenSymmetricKey: "12345678901234567890123456789012",
	}
	maker, err := security.NewPasetoMaker(cfg)
	if err != nil {
		t.Fatalf("failed to create paseto maker: %v", err)
	}

	// 1. Expired Token
	token, _, err := maker.CreateToken("usr-expired", -1*time.Minute)
	if err != nil {
		t.Fatalf("failed to create token: %v", err)
	}
	_, err = maker.VerifyToken(token)
	if err == nil {
		t.Error("expected error for expired token, got nil")
	}

	// 2. Corrupted Token
	_, err = maker.VerifyToken("v2.local.invalidtokenstring")
	if err != domain.ErrUnauthorized {
		t.Errorf("expected ErrUnauthorized, got %v", err)
	}
}

func TestPasswordHasher(t *testing.T) {
	hash, err := security.HashPassword("secret123")
	if err != nil {
		t.Fatalf("failed to hash password: %v", err)
	}

	if err := security.CheckPassword("secret123", hash); err != nil {
		t.Errorf("expected correct password to match hash: %v", err)
	}

	if err := security.CheckPassword("wrongpass", hash); err == nil {
		t.Error("expected wrong password to fail check")
	}
}
