// Command aigw-sign is a minimal Ed25519 artifact signer for release signing
// (master plan §16 "Binary signing and update signing"). It generates keys and
// produces/verifies detached signatures over release files (e.g. SHA256SUMS),
// so the local runtime's update channel can verify authenticity (ADR-007 style).
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"flag"
	"fmt"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "keygen":
		keygen(os.Args[2:])
	case "sign":
		sign(os.Args[2:])
	case "verify":
		verify(os.Args[2:])
	default:
		usage()
		os.Exit(2)
	}
}

func keygen(args []string) {
	fs := flag.NewFlagSet("keygen", flag.ExitOnError)
	out := fs.String("out", "aigw-release", "output key basename")
	_ = fs.Parse(args)
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	check(err)
	check(os.WriteFile(*out+".key", []byte(base64.StdEncoding.EncodeToString(priv)), 0o600))
	check(os.WriteFile(*out+".pub", []byte(base64.StdEncoding.EncodeToString(pub)), 0o644))
	fmt.Printf("wrote %s.key (private) and %s.pub (public)\n", *out, *out)
}

func sign(args []string) {
	fs := flag.NewFlagSet("sign", flag.ExitOnError)
	key := fs.String("key", "", "private key file")
	in := fs.String("in", "", "file to sign")
	out := fs.String("out", "", "signature output (default <in>.sig)")
	_ = fs.Parse(args)
	if *key == "" || *in == "" {
		die("usage: aigw-sign sign -key k.key -in FILE [-out FILE.sig]")
	}
	priv := readKey(*key)
	data, err := os.ReadFile(*in)
	check(err)
	sig := ed25519.Sign(ed25519.PrivateKey(priv), data)
	o := *out
	if o == "" {
		o = *in + ".sig"
	}
	check(os.WriteFile(o, []byte(base64.StdEncoding.EncodeToString(sig)), 0o644))
	fmt.Printf("signed %s -> %s\n", *in, o)
}

func verify(args []string) {
	fs := flag.NewFlagSet("verify", flag.ExitOnError)
	pub := fs.String("pub", "", "public key file")
	in := fs.String("in", "", "signed file")
	sigf := fs.String("sig", "", "signature file (default <in>.sig)")
	_ = fs.Parse(args)
	if *pub == "" || *in == "" {
		die("usage: aigw-sign verify -pub k.pub -in FILE [-sig FILE.sig]")
	}
	pk := readKey(*pub)
	data, err := os.ReadFile(*in)
	check(err)
	sf := *sigf
	if sf == "" {
		sf = *in + ".sig"
	}
	sigB64, err := os.ReadFile(sf)
	check(err)
	sig, err := base64.StdEncoding.DecodeString(string(sigB64))
	check(err)
	if ed25519.Verify(ed25519.PublicKey(pk), data, sig) {
		fmt.Println("OK: signature valid")
		return
	}
	fmt.Fprintln(os.Stderr, "FAIL: signature invalid")
	os.Exit(1)
}

func readKey(path string) []byte {
	b, err := os.ReadFile(path)
	check(err)
	k, err := base64.StdEncoding.DecodeString(string(b))
	check(err)
	return k
}

func check(err error) {
	if err != nil {
		die(err.Error())
	}
}

func die(msg string) {
	fmt.Fprintln(os.Stderr, msg)
	os.Exit(1)
}

func usage() {
	fmt.Fprintln(os.Stderr, `aigw-sign — Ed25519 release signer
  aigw-sign keygen -out aigw-release
  aigw-sign sign   -key aigw-release.key -in SHA256SUMS
  aigw-sign verify -pub aigw-release.pub -in SHA256SUMS -sig SHA256SUMS.sig`)
}
