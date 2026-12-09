package db

import (
	"context"
	"os"
	"testing"

	"github.com/codercollo/vaultline/util"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog/log"
)

var testStore Store

func TestMain(m *testing.M) {
	cfg, err := util.LoadConfig("..")
	if err != nil {
		log.Fatal().Err(err).Msg("cannot load config")
	}

	ctx := context.Background()
	connPool, err := pgxpool.New(ctx, cfg.DBSource)
	if err != nil {
		log.Fatal().Err(err).Msg("cannot connect to db")
	}
	defer connPool.Close()

	testStore = NewStore(connPool)
	os.Exit(m.Run())
}
