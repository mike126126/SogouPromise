package main

import (
	"crypto/x509"
	_ "embed"
	"sync"
)

// Mozilla public certificate roots shipped with the candidate. Do not include
// locally installed proxy certificates in this fallback. Keep the OS trust pool
// when available (e.g. user-managed NAS trust); embedded roots also work on E1
// firmware installations without a current OS CA store.
//
//go:embed public_roots.pem
var publicRootPEM []byte

var rootsOnce sync.Once
var trustedPublicRoots *x509.CertPool

func publicRootPool() *x509.CertPool {
	rootsOnce.Do(func() {
		roots, err := x509.SystemCertPool()
		if err != nil || roots == nil {
			roots = x509.NewCertPool()
		}
		roots.AppendCertsFromPEM(publicRootPEM)
		trustedPublicRoots = roots
	})
	return trustedPublicRoots
}
