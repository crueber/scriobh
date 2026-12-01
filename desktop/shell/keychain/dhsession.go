package keychain

// The Secret Service's "dh-ietf1024-sha256-aes128-cbc-pkcs7" session, as the secret-service 5.2 crate (under
// keyring's zbus store) opens it: a 1024-bit Diffie-Hellman exchange in the Second Oakley Group, the shared secret
// padded to 128 bytes, HKDF-SHA-256 with no salt and no info to 16 bytes, and each secret sent as AES-128-CBC with
// PKCS#7 padding under a fresh 16-byte IV. It is plain Go, built on every platform so that its tests run anywhere;
// only the Linux backend uses it.

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"math/big"
)

const dhAlgorithm = "dh-ietf1024-sha256-aes128-cbc-pkcs7"

// dhPrime is the 1024-bit MODP group of RFC 2409, section 6.2; the generator is 2.
var dhPrime, _ = new(big.Int).SetString(
	"FFFFFFFFFFFFFFFFC90FDAA22168C234C4C6628B80DC1CD129024E088A67CC74020BBEA63B139B22514A08798E3404DD"+
		"EF9519B3CD3A431B302B0A6DF25F14374FE1356D6D51C245E485B576625E7EC6F44C42E9A637ED6B0BFF5CB6F406B7ED"+
		"EE386BFB5A899FA5AE9F24117C4B1FE649286651ECE65381FFFFFFFFFFFFFFFF", 16)

type dhKeys struct {
	private *big.Int
	public  []byte
}

// newDHKeys is a key pair: 128 random bytes as the private exponent, as the crate makes it.
func newDHKeys() (dhKeys, error) {
	raw := make([]byte, 128)
	if _, err := rand.Read(raw); err != nil {
		return dhKeys{}, err
	}
	priv := new(big.Int).SetBytes(raw)
	pub := new(big.Int).Exp(big.NewInt(2), priv, dhPrime)
	return dhKeys{private: priv, public: pub.Bytes()}, nil
}

// aesKey is the session key from the service's public key.
func (k dhKeys) aesKey(serverPublic []byte) ([]byte, error) {
	sp := new(big.Int).SetBytes(serverPublic)
	if sp.Cmp(big.NewInt(1)) <= 0 || sp.Cmp(new(big.Int).Sub(dhPrime, big.NewInt(1))) >= 0 {
		return nil, errors.New("the service's public key is out of range")
	}
	shared := new(big.Int).Exp(sp, k.private, dhPrime).Bytes()
	padded := make([]byte, 128-len(shared), 128)
	padded = append(padded, shared...)
	return hkdf.Key(sha256.New, padded, nil, "", 16)
}

// sealSecret encrypts a secret for the session: the IV, then the ciphertext.
func sealSecret(key, plain []byte) (iv, sealed []byte, err error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, nil, err
	}
	iv = make([]byte, aes.BlockSize)
	if _, err := rand.Read(iv); err != nil {
		return nil, nil, err
	}
	pad := aes.BlockSize - len(plain)%aes.BlockSize
	buf := append(append([]byte{}, plain...), bytes.Repeat([]byte{byte(pad)}, pad)...)
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(buf, buf)
	return iv, buf, nil
}

// openSecret decrypts what the service sent, and checks its padding.
func openSecret(key, iv, sealed []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	if len(iv) != aes.BlockSize || len(sealed) == 0 || len(sealed)%aes.BlockSize != 0 {
		return nil, errors.New("not an AES-CBC secret")
	}
	buf := append([]byte{}, sealed...)
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(buf, buf)
	pad := int(buf[len(buf)-1])
	if pad == 0 || pad > aes.BlockSize || pad > len(buf) {
		return nil, errors.New("bad padding")
	}
	for _, b := range buf[len(buf)-pad:] {
		if int(b) != pad {
			return nil, errors.New("bad padding")
		}
	}
	return buf[:len(buf)-pad], nil
}
