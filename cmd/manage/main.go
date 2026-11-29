package main

import (
	"context"
	"flag"
	"log"
	"meeteam/internal/eventtext"
	"meeteam/internal/prototype"
	"meeteam/internal/sources"
	"os"
	"strings"
	"time"
)

func main() {
	flag.Parse()
	if flag.Arg(0) == "setup" {
		if e := prototype.Setup(); e != nil {
			log.Fatal(e)
		}
		log.Print("Created private .env. Admin credentials are in .env.")
		return
	}
	if e := prototype.LoadEnv(); e != nil {
		log.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	if flag.Arg(0) == "restore" {
		if e := prototype.Restore(ctx, flag.Arg(1), flag.Arg(2) == "--confirm"); e != nil {
			log.Fatal(e)
		}
		return
	}
	a, e := prototype.Open(ctx)
	if e != nil {
		log.Fatal(e)
	}
	defer a.DB.Close()
	if e = a.Migrate(ctx); e != nil {
		log.Fatal(e)
	}
	switch flag.Arg(0) {
	case "status":
		var summary []byte
		e = a.DB.QueryRow(ctx, `SELECT jsonb_build_object('events',(SELECT count(*) FROM events WHERE status='published'),'pending_duplicates',(SELECT count(*) FROM duplicate_reviews WHERE status='pending'),'latest_cycle',(SELECT to_jsonb(c) FROM import_cycles c WHERE requested_source<>'snapshot' ORDER BY created_at DESC LIMIT 1),'sources',(SELECT jsonb_agg(jsonb_build_object('id',id,'status',data->>'status')) FROM sources))`).Scan(&summary)
		if e == nil {
			log.Print(string(summary))
		}
	case "source-check":
		found := false
		for _, adapter := range sources.All() {
			if adapter.Source().ID == flag.Arg(1) {
				found = true
				result, err := adapter.Fetch(ctx)
				e = err
				log.Printf("source=%s fetched=%d valid=%d rejected=%d complete=%v warnings=%v", adapter.Source().ID, result.FetchedCount, result.ValidCount, len(result.Rejected), result.Complete, result.Warnings)
				missing := 0
				for _, event := range result.Events {
					if eventtext.Plain(event.Description) == "" {
						missing++
						if missing <= 5 {
							log.Printf("description_missing id=%s title=%q", event.ID, event.Title)
						}
					}
				}
				log.Printf("descriptions_present=%d descriptions_missing=%d", len(result.Events)-missing, missing)
				reasons := map[string]int{}
				for i, rejected := range result.Rejected {
					if i < 5 || strings.Contains(rejected.Reason, "not found") {
						log.Printf("rejected_event id=%s title=%q reason=%s", rejected.SourceEventID, rejected.Title, rejected.Reason)
					}
					reasons[rejected.Reason]++
				}
				for reason, count := range reasons {
					log.Printf("rejected=%d reason=%s", count, reason)
				}
				break
			}
		}
		if !found {
			log.Fatal("unknown source")
		}
	case "normalize-descriptions":
		var updated int
		updated, e = a.NormalizeDescriptions(ctx)
		log.Printf("description normalization updated=%d", updated)
	case "repair-descriptions":
		var updated, missing int
		updated, missing, e = a.RepairDescriptions(ctx, flag.Arg(1), nil)
		log.Printf("description repair source=%s updated=%d still_unavailable=%d", flag.Arg(1), updated, missing)
	case "migrate", "health":
	case "transfer":
		e = a.TransferSnapshot(ctx, flag.Arg(1))
	case "admin":
		e = a.CreateAdmin(ctx, os.Getenv("ADMIN_EMAIL"), os.Getenv("ADMIN_PASSWORD"))
	case "import":
		_, e = a.DB.Exec(ctx, "INSERT INTO import_cycles(id,requested_source) VALUES(md5(random()::text||clock_timestamp()::text),$1)", flag.Arg(1))
	case "seed":
		e = a.Seed(ctx)
	case "backup":
		var path string
		path, e = a.Backup(ctx)
		if e == nil {
			log.Print("Backup: ", path)
		}
	default:
		log.Fatal("usage: manage setup | migrate | health | source-check <source> | repair-descriptions <source> | normalize-descriptions | import <source> | transfer <state.json> | admin | seed | backup | restore <file> --confirm")
	}
	if e != nil {
		log.Fatal(e)
	}
}
