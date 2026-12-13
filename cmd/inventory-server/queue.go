package main

import (
	"bufio"
	"context"
	"io"
	"log"
	"strconv"
	"strings"

	"github.com/jsaari97/hylla/internal/kobo/syncserver"
	"github.com/jsaari97/hylla/internal/library"
	"github.com/jsaari97/hylla/internal/storage"
)

func queueInput(lib *library.Library, pair string, in io.Reader) {
	ctx := context.Background()
	log.Print("Commands: books, send BOOK_ID, remove BOOK_ID, cancel REQUEST_ID, retry REQUEST_ID, list, results")
	scanner := bufio.NewScanner(in)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) == 1 && fields[0] == "books" {
			books, err := storage.ListBooks(ctx, lib.DB)
			if err != nil {
				log.Print("Cannot read books")
				continue
			}
			for _, b := range books {
				log.Printf("%s %q", b.ID, b.Title)
			}
			continue
		}
		if len(fields) == 1 && fields[0] == "results" {
			results, err := storage.RecentKoboResults(ctx, lib.DB, pair)
			if err != nil {
				log.Print("Cannot read results")
				continue
			}
			for _, r := range results {
				log.Printf("%d %s %s %s", r.RequestID, r.Action, r.BookID, r.Status)
			}
			continue
		}
		if len(fields) == 1 && fields[0] == "list" {
			requests, err := storage.KoboRequests(ctx, lib.DB, pair)
			if err != nil {
				log.Print("Cannot read requests")
				continue
			}
			for _, r := range requests {
				log.Printf("%d %s %s %s", r.ID, r.Action, r.BookID, r.State)
			}
			continue
		}
		if len(fields) != 2 {
			log.Print("Invalid command")
			continue
		}
		switch fields[0] {
		case "send", "remove":
			id, err := syncserver.Queue(ctx, lib, pair, fields[1], fields[0])
			if err != nil {
				log.Print("Cannot queue request")
				continue
			}
			log.Printf("Queued request %d", id)
		case "retry":
			if err := lib.CheckAvailable(); err != nil {
				log.Print(err)
				continue
			}
			failed, err := strconv.ParseInt(fields[1], 10, 64)
			if err != nil {
				log.Print("Invalid request ID")
				continue
			}
			id, err := storage.RetryKoboSend(ctx, lib.DB, pair, failed)
			if err != nil {
				log.Print("Retry requires a failed send and an absent book.")
				continue
			}
			log.Printf("Queued request %d", id)
		case "cancel":
			if err := lib.CheckAvailable(); err != nil {
				log.Print(err)
				continue
			}
			id, err := strconv.ParseInt(fields[1], 10, 64)
			if err != nil || storage.CancelKoboRequest(ctx, lib.DB, pair, id) != nil {
				log.Print("No matching pending request")
				continue
			}
			log.Printf("Cancelled request %d", id)
		default:
			log.Print("Invalid command")
		}
	}
}
