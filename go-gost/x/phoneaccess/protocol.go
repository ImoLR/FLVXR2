package phoneaccess

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"time"
)

// Wire protocol FPA1 (plan 396), shared by this server, the Go reference
// client (phoneaccess/client) and the App (LocalPool.java):
//
//  1. TCP to the entry's phone-access port, TLS ≥ 1.2, ALPN "fpa1", no SNI;
//     the client pins the leaf certificate (SHA-256 of its DER, hex).
//  2. client → Magic | len(1) | token; server → AuthOK. A bad token is
//     closed without a byte (no banner). TLS + auth within HandshakeTimeout.
//  3. Idle: nothing on the wire. The client recycles a pooled conn at
//     ClientAgeMin…ClientAgeMax, the server drops an idle one after IdleS.
//  4. Stream: client → StreamOpen | forward id (uint32 BE), then at once the
//     client's bytes; server → StreamAck, then the forward's bytes. A refused
//     stream (not the user's forward / not running) is closed without the ack.
const (
	Magic      = "FPA1"
	ALPN       = "fpa1"
	AuthOK     = byte(0x01)
	StreamOpen = byte(0x02)
	StreamAck  = byte(0x00)

	MaxTokenLen      = 64
	HandshakeTimeout = 10 * time.Second
	DefaultIdleS     = 130
	ClientAgeMin     = 90 * time.Second
	ClientAgeMax     = 110 * time.Second

	// CapVersion is advertised in the agent handshake (`phoneAccess=1`).
	CapVersion = 1
)

// TokenHash is what the panel sends for a device token (hex SHA-256).
func TokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// CertPin is the client's pin of a certificate (hex SHA-256 of the DER).
func CertPin(der []byte) string {
	sum := sha256.Sum256(der)
	return hex.EncodeToString(sum[:])
}

// PinnedTLS is the client TLS config for one entry: no SNI, ALPN fpa1, the
// leaf must match pin (the chain is self-signed, never verified by CA).
func PinnedTLS(pin string) *tls.Config {
	return &tls.Config{
		MinVersion:         tls.VersionTLS12,
		NextProtos:         []string{ALPN},
		InsecureSkipVerify: true, // replaced by the pin check below
		VerifyPeerCertificate: func(raw [][]byte, _ [][]*x509.Certificate) error {
			if len(raw) == 0 || CertPin(raw[0]) != pin {
				return errors.New("phone access: certificate pin mismatch")
			}
			return nil
		},
	}
}
