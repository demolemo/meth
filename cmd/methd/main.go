package main

import (
	"flag"
	"log"
	"os"

	"github.com/demolemo/meth/config"
	"github.com/demolemo/meth/http"
	"github.com/demolemo/meth/sqlite"
)

func main() {
	dbFlag := flag.String("db", "", "sqlite file to use, overrides the config file")
	tokenFlag := flag.String("token", "", "token for server side things")
	flag.Parse()

	// loading config to create defaults for token filePath and db filepath
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}

	path := *dbFlag
	if path == "" {
		path = cfg.DB
	}

	// very choppy code, fix it after auth works
	token := *tokenFlag
	tokenBytes, err := os.ReadFile(cfg.Token)
	if !os.IsNotExist(err) && err != nil {
		log.Fatal(err)
	}
	// if token was not passed we use file contents instead
	if token == "" {
		token = string(tokenBytes)
	}

	if string(token) == "" {
		log.Fatalf("There is no token asshole, run the binary with --token first")
	} else {
		// write down the token to the default location
		err = os.WriteFile(cfg.Token, []byte(token), 0600)
		if err != nil {
			log.Fatal("Error while writing the token to the token file")
		}
	}

	db, err := sqlite.Open(path)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	log.Printf("db: %s", path)
	logger := log.New(os.Stderr, "[methd] ", 0)
	log.Fatal(http.NewServer(db, token, logger).Serve())
}
