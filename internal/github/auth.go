// Package github — autoryzacja GitHub App (JWT RS256). Czysty move z main.go (#5).
package github

import (
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"os"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// GenerateAppJWT buduje krótkotrwały token JWT aplikacji GitHub (iss=appID, RS256).
// Używany w trybie GitHub App Server (webhook) — patrz README/ROADMAP.
func GenerateAppJWT(appID string, privateKeyPath string) (string, error) {
	keyBytes, err := os.ReadFile(privateKeyPath)
	if err != nil {
		return "", err
	}
	block, _ := pem.Decode(keyBytes)
	if block == nil {
		return "", fmt.Errorf("błędny klucz PEM")
	}

	privKey, err := x509.ParsePKCS1PrivateKey(block.Bytes)
	if err != nil {
		privKeyInterface, err2 := x509.ParsePKCS8PrivateKey(block.Bytes)
		if err2 != nil {
			return "", fmt.Errorf("błąd parsowania klucza prywatnego: %v", err2)
		}
		var ok bool
		privKey, ok = privKeyInterface.(*rsa.PrivateKey)
		if !ok {
			return "", fmt.Errorf("klucz PKCS8 nie jest kluczem RSA")
		}
	}

	token := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"iat": time.Now().Add(-60 * time.Second).Unix(),
		"exp": time.Now().Add(10 * time.Minute).Unix(),
		"iss": appID,
	})

	return token.SignedString(privKey)
}
