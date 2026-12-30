package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"os"

	"waypay_dedicated/internal/extensions"
	"waypay_dedicated/internal/modules"
)

func main() {
	log.SetFlags(0)
	if err := run(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	switch args[0] {
	case "init", "keygen", "check", "build", "dev", "kit":
		return develop(args)
	case "help", "--help", "-h":
		fmt.Println(usage)
		return nil
	case "pack":
		flags := flag.NewFlagSet("pack", flag.ContinueOnError)
		source := flags.String("source", "", "directory containing manifest.json and migrations")
		binary := flags.String("binary", "", "compiled module binary")
		keyPath := flags.String("key", "", "Ed25519 private key PEM")
		output := flags.String("out", "", "output .wpmod file")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if *source == "" || *binary == "" || *keyPath == "" || *output == "" || flags.NArg() != 0 {
			return errors.New("usage: extension pack -source dir -binary file -key private.pem -out file.wpmod")
		}
		keyData, err := os.ReadFile(*keyPath)
		if err != nil {
			return err
		}
		key, err := extensions.PrivateKey(keyData)
		if err != nil {
			return err
		}
		root, err := os.OpenRoot(*source)
		if err != nil {
			return err
		}
		defer root.Close()
		archive, err := extensions.Pack(root, *binary, key)
		if err != nil {
			return err
		}
		return os.WriteFile(*output, archive, 0644)
	case "lock", "verify":
		flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
		directory := flags.String("dir", "", "state directory for the instance")
		keyPath := flags.String("key", "", "trusted Ed25519 public key PEM")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if *directory == "" || *keyPath == "" || (args[0] == "verify" && flags.NArg() != 0) {
			return errors.New("usage: extension lock|verify -dir instance-directory -key public.pem [file.wpmod ...]")
		}
		keyData, err := os.ReadFile(*keyPath)
		if err != nil {
			return err
		}
		key, err := extensions.PublicKey(keyData)
		if err != nil {
			return err
		}
		policy := extensions.HostPolicy(modules.Builtin())
		var lock extensions.Lock
		if args[0] == "lock" {
			lock, err = extensions.Store(*directory, flags.Args(), key, policy)
		} else {
			lock, err = extensions.Load(*directory, key, policy)
		}
		if err != nil {
			return err
		}
		fmt.Printf("Verified %d extensions for %s\n", len(lock.Extensions), lock.Platform)
		return nil
	default:
		return errors.New(usage)
	}
}
