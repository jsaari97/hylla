// Command hylla-reader runs one sync session and exits.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/jsaari97/hylla/internal/kobo/wifi"
)

func main() {
	mount := flag.String("mount", "/mnt/onboard", "reader storage root")
	path := flag.String("pairing", "", "path to the test pairing file")
	receive := flag.Bool("receive-sample", false, "accept the phase 2.1 test book")
	syncSample := flag.Bool("sync-sample", false, "accept an explicit send or removal of the phase 2.1 test book")
	flag.Parse()
	data, err := os.ReadFile(*path)
	if err != nil {
		log.Fatal(err)
	}
	var p wifi.Pairing
	if json.Unmarshal(data, &p) != nil {
		log.Fatal("invalid pairing file")
	}
	// Leave time for NickelMenu to display the result before its 9-second timeout.
	ctx, cancel := context.WithTimeout(context.Background(), 7*time.Second)
	defer cancel()
	if *receive || *syncSample {
		run := p.ReceiveSample
		if *syncSample {
			run = p.SyncSample
		}
		result, err := run(ctx, *mount)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(result)
		return
	}
	if err := p.Report(ctx, *mount); err != nil {
		log.Fatal(err)
	}
	fmt.Println("Inventory accepted.")
}
