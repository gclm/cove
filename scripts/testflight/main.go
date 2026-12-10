// testflight distributes an uploaded iOS build to external TestFlight groups:
// it waits for App Store Connect processing, sets "What to Test", submits the
// build for Beta App Review, and links it to the external groups so testers
// receive it automatically once approved.
//
// Usage (credentials come from the same secrets as scripts/package-ios.sh):
//
//	APPLE_API_KEY_P8=... APPLE_API_KEY_ID=... APPLE_API_ISSUER_ID=... \
//	  go run ./scripts/testflight -version 0.1.1 -build 101 \
//	    -whats-new-file notes.txt [-groups "Public Beta,Friends"]
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

func main() {
	bundleID := flag.String("bundle-id", "dev.cove.mobile", "App bundle identifier")
	version := flag.String("version", "", "Marketing version (CFBundleShortVersionString)")
	build := flag.String("build", "", "Build number (CFBundleVersion)")
	groups := flag.String("groups", os.Getenv("TESTFLIGHT_GROUPS"), "Comma-separated external group names (default: all external groups)")
	notesFile := flag.String("whats-new-file", "", "File with What to Test notes")
	timeout := flag.Duration("timeout", 45*time.Minute, "Max wait for build processing")
	flag.Parse()

	if *version == "" || *build == "" {
		log.Fatal("-version and -build are required")
	}
	signer, err := NewTokenSigner(os.Getenv("APPLE_API_KEY_P8"), os.Getenv("APPLE_API_KEY_ID"), os.Getenv("APPLE_API_ISSUER_ID"))
	if err != nil {
		log.Fatal(err)
	}
	notes := ""
	if *notesFile != "" {
		b, err := os.ReadFile(*notesFile)
		if err != nil {
			log.Fatalf("read notes: %v", err)
		}
		notes = string(b)
	}
	var names []string
	for _, g := range strings.Split(*groups, ",") {
		if g = strings.TrimSpace(g); g != "" {
			names = append(names, g)
		}
	}

	client := &Client{
		BaseURL: "https://api.appstoreconnect.apple.com",
		HTTP:    &http.Client{Timeout: 60 * time.Second},
		Signer:  signer,
	}
	res, err := Distribute(context.Background(), client, Options{
		BundleID: *bundleID,
		Version:  *version,
		Build:    *build,
		WhatsNew: notes,
		Groups:   names,
		Timeout:  *timeout,
		Logf:     func(f string, a ...any) { log.Printf(f, a...) },
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("TestFlight build %s (%s) -> external groups: %s (review submitted: %v)\n",
		*version, *build, strings.Join(res.Groups, ", "), res.SubmittedForReview)
}
