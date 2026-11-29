package keyvault

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"strings"

	"golang.org/x/crypto/ssh"
)

type Key struct {
	Name        string `json:"name"`
	PrivateKey  string `json:"private_key"`
	PublicKey   string `json:"public_key"`
	Fingerprint string `json:"fingerprint"`
	KeyType     string `json:"key_type"`
}

func Generate(name string) (Key, error) {
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return Key{}, err
	}
	signer, err := ssh.NewSignerFromKey(private)
	if err != nil {
		return Key{}, err
	}
	block, err := ssh.MarshalPrivateKey(private, "")
	if err != nil {
		return Key{}, err
	}
	return describe(name, string(pem.EncodeToMemory(block)), signer), nil
}

func Import(privateKey, passphrase, name string) (Key, error) {
	data := []byte(strings.TrimSpace(privateKey))
	var signer ssh.Signer
	var err error
	if strings.TrimSpace(passphrase) != "" {
		signer, err = ssh.ParsePrivateKeyWithPassphrase(data, []byte(passphrase))
	} else {
		signer, err = ssh.ParsePrivateKey(data)
	}
	if err != nil {
		return Key{}, errors.New("private key is invalid or its passphrase is incorrect")
	}
	return describe(name, privateKey, signer), nil
}

func describe(name, privateKey string, signer ssh.Signer) Key {
	return Key{
		Name: strings.TrimSpace(name), PrivateKey: privateKey,
		PublicKey:   strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey()))),
		Fingerprint: ssh.FingerprintSHA256(signer.PublicKey()),
		KeyType:     signer.PublicKey().Type(),
	}
}
