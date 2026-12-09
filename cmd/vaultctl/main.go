package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/codercollo/vaultline/db"
	"github.com/codercollo/vaultline/replay"
	"github.com/codercollo/vaultline/util"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

func main() {
	log.Logger = log.Output(zerolog.ConsoleWriter{Out: os.Stderr})

	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}

	cfg, err := util.LoadConfig(".")
	if err != nil {
		log.Fatal().Err(err).Msg("cannot load config")
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, cfg.DBSource)
	if err != nil {
		log.Fatal().Err(err).Msg("cannot connect to postgres")
	}
	defer pool.Close()

	store := db.NewStore(pool)
	snapStore, err := replay.NewFileSnapshotStore("./snapshots", store)
	if err != nil {
		log.Fatal().Err(err).Msg("cannot init snapshot store")
	}
	engine := replay.NewEngine(store, snapStore)

	subcmd := os.Args[1]
	switch subcmd {
	case "replay":
		fs := flag.NewFlagSet("replay", flag.ExitOnError)
		untilSeq := fs.Int64("until-seq", -1, "replay events up to sequence number")
		untilTimeStr := fs.String("until-time", "", "replay events up to RFC3339 timestamp")
		compareLeft := fs.String("compare-left", "", "optional path to snapshot/state JSON A")
		compareRight := fs.String("compare-right", "", "optional path to snapshot/state JSON B")
		_ = fs.Parse(os.Args[2:])

		if *compareLeft != "" && *compareRight != "" {
			a, errA := os.ReadFile(*compareLeft)
			b, errB := os.ReadFile(*compareRight)
			if errA != nil || errB != nil {
				log.Fatal().Err(errA).Err(errB).Msg("cannot read compare artifacts")
			}
			equal := string(a) == string(b)
			printJSON(map[string]any{"identical": equal})
			if !equal {
				os.Exit(1)
			}
			return
		}

		if *untilTimeStr != "" {
			ts, err := time.Parse(time.RFC3339, *untilTimeStr)
			if err != nil {
				log.Fatal().Err(err).Msg("invalid --until-time")
			}
			st, seq, err := engine.ReplayUntilTime(ctx, ts)
			if err != nil {
				log.Fatal().Err(err).Msg("replay --until-time failed")
			}
			printJSON(map[string]any{"last_seq": seq, "state": st})
			return
		}

		if *untilSeq >= 0 {
			st, seq, err := engine.ReplayUntilSeq(ctx, *untilSeq)
			if err != nil {
				log.Fatal().Err(err).Msg("replay --until-seq failed")
			}
			printJSON(map[string]any{"last_seq": seq, "state": st})
			return
		}

		st, seq, err := engine.ReplayAll(ctx)
		if err != nil {
			log.Fatal().Err(err).Msg("replay all failed")
		}
		printJSON(map[string]any{"last_seq": seq, "state": st})

	case "verify":
		verifier := replay.NewVerifier(store, engine)
		report, err := verifier.Verify(ctx)
		if err != nil {
			log.Fatal().Err(err).Msg("verify failed")
		}
		printJSON(report)
		if !report.OK {
			os.Exit(1)
		}

	default:
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Println("Usage: vaultctl <replay|verify> [flags]")
	fmt.Println("  replay [--until-seq N | --until-time RFC3339 | --compare-left A --compare-right B]")
	fmt.Println("  verify")
}

func printJSON(v any) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}
